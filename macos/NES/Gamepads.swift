import AppKit
import GameController

/// Feeds connected game controllers to the active window's game: the
/// first pad is player 1, the second player 2. Buttons follow
/// AppSettings.padBindings.
///
/// Buttons are read by name from the physical input profile, so pads
/// without a full gamepad layout (a single Joy-Con held sideways) work
/// too. They are mapped by position, like on a NES pad: the right face
/// button is A, the bottom one B, the top and left ones turbo A and B.
/// Remapping in System Settings › Game Controllers applies.
///
/// Pads are polled: the input profile's change handler never fires for a
/// Joy-Con, while its state does update.
@MainActor
final class GamepadManager {
    private weak var windows: WindowManager?
    private var pads: [GCController] = []
    private weak var target: EmulationLoop?
    private var pauseComboHeld = false
    private var lastBits: UInt32 = 0
    private var timer: Timer?

    /// NES_PADS=1 logs pads and button changes to stderr.
    private static let debug = ProcessInfo.processInfo.environment["NES_PADS"] != nil
    private static func log(_ message: @autoclosure () -> String) {
        if debug { FileHandle.standardError.write((message() + "\n").data(using: .utf8)!) }
    }

    /// The app's manager, for the Settings window.
    static weak var shared: GamepadManager?

    /// Whether any controller is connected.
    var hasPads: Bool { !pads.isEmpty }

    init(windows: WindowManager) {
        self.windows = windows
        GamepadManager.shared = self
        let center = NotificationCenter.default
        center.addObserver(forName: .GCControllerDidConnect, object: nil, queue: .main) { [weak self] note in
            nonisolated(unsafe) let controller = note.object as? GCController
            MainActor.assumeIsolated { if let controller { self?.connect(controller) } }
        }
        center.addObserver(forName: .GCControllerDidDisconnect, object: nil, queue: .main) { [weak self] note in
            nonisolated(unsafe) let controller = note.object as? GCController
            MainActor.assumeIsolated { if let controller { self?.disconnect(controller) } }
        }
        for controller in GCController.controllers() {
            connect(controller)
        }
        Self.log("pads: started, \(pads.count) connected")
    }

    /// The active window changed: its game gets the pads from now on.
    func activeSessionChanged() {
        target?.padInput.store(0, ordering: .relaxed)
        target = windows?.activeSession?.loop
        Self.log("pads: active game \(windows?.activeSession?.title ?? "none"), loop \(target == nil ? "nil" : "set")")
        update()
    }

    private func connect(_ controller: GCController) {
        guard !pads.contains(where: { $0 === controller }) else { return }
        pads.append(controller)
        // Home is Select on a lone right Joy-Con; keep the system from
        // taking it for itself
        controller.physicalInputProfile.buttons[GCInputButtonHome]?.preferredSystemGestureState = .disabled
        assignPlayers()
        startPolling()
        Self.log("pads: connected \(controller.vendorName ?? "?") as player \(pads.count)")
    }

    private func disconnect(_ controller: GCController) {
        pads.removeAll { $0 === controller }
        assignPlayers()
        update()
        if pads.isEmpty {
            timer?.invalidate()
            timer = nil
        }
    }

    /// Reads the pads 240 times a second while any is connected: a press
    /// reaches the game within about 4 ms, well inside a frame.
    private func startPolling() {
        guard timer == nil else { return }
        let timer = Timer(timeInterval: 1.0 / 240, repeats: true) { [weak self] _ in
            MainActor.assumeIsolated { self?.update() }
        }
        timer.tolerance = 0.001
        RunLoop.main.add(timer, forMode: .common)
        self.timer = timer
    }

    private func assignPlayers() {
        for (i, pad) in pads.enumerated() {
            pad.playerIndex = i == 0 ? .index1 : i == 1 ? .index2 : .indexUnset
        }
    }

    /// Recomputes the held buttons after any pad changes.
    private func update() {
        if target == nil {
            target = windows?.activeSession?.loop
        }
        if recorder != nil {
            // the Settings window is waiting for a button: the game gets none
            target?.padInput.store(0, ordering: .relaxed)
            recordNewPress()
            return
        }
        let bindings = AppSettings.shared.padBindings
        var bits: UInt32 = 0
        var pauseHeld = false
        // in the background a pad's last state would stay held
        for (player, pad) in pads.prefix(2).enumerated() where NSApp.isActive {
            let state = Self.read(pad.physicalInputProfile, bindings)
            bits |= state.buttons << (8 * player) | state.turbo << (16 + 2 * player)
            pauseHeld = pauseHeld || state.pause
        }
        target?.padInput.store(bits, ordering: .relaxed)
        if bits != lastBits {
            Self.log("pads: buttons \(String(bits, radix: 2)) -> \(target == nil ? "no game" : "game")")
            lastBits = bits
        }
        if pauseHeld && !pauseComboHeld, let session = windows?.activeSession, session.isPlaying {
            session.isPaused.toggle()
        }
        pauseComboHeld = pauseHeld
    }

    // MARK: Recording a button for Settings

    private var recorder: ((PadButton) -> Void)?
    private var pressedWhenRecordingStarted = Set<String>()

    /// Calls `done` with the next button pressed on any controller. Buttons
    /// already held when this is called don't count.
    func recordButton(_ done: @escaping (PadButton) -> Void) {
        pressedWhenRecordingStarted = Set(pads.flatMap(Self.pressedButtons))
        recorder = done
    }

    func cancelRecording() {
        recorder = nil
    }

    private func recordNewPress() {
        let pressed = pads.flatMap(Self.pressedButtons)
        // a button let go may be pressed again to choose it
        pressedWhenRecordingStarted.formIntersection(pressed)
        guard let name = pressed.first(where: { !pressedWhenRecordingStarted.contains($0) }),
              let recorder else { return }
        let element = pads.lazy.compactMap { $0.physicalInputProfile.buttons[name] }.first
        self.recorder = nil
        // the press that chose it shouldn't reach the game
        pauseComboHeld = true
        recorder(PadButton(name: name, label: element?.localizedName ?? name))
    }

    private static func pressedButtons(_ pad: GCController) -> [String] {
        pad.physicalInputProfile.buttons.compactMap { name, button in
            // directions are not bindable
            button.isPressed && !name.hasPrefix("Direction Pad") && !name.contains("Thumbstick (") ? name : nil
        }
    }

    private static func read(_ profile: GCPhysicalInputProfile, _ bindings: PadBindings)
        -> (buttons: UInt32, turbo: UInt32, pause: Bool) {
        func pressed(_ name: String) -> Bool {
            profile.buttons[name]?.isPressed ?? false
        }
        func held(_ action: PadAction) -> Bool {
            guard let button = bindings[action] else { return false }
            // a lone right Joy-Con has no Options (−) button: Home stands in
            if button.name == GCInputButtonOptions && profile.buttons[GCInputButtonOptions] == nil {
                return pressed(GCInputButtonHome)
            }
            return pressed(button.name)
        }
        func direction(_ check: (GCControllerDirectionPad) -> Bool) -> Bool {
            [GCInputDirectionPad, GCInputLeftThumbstick].contains { name in
                profile.dpads[name].map(check) ?? false
            }
        }
        var buttons: Console.Buttons = []
        if held(.a) { buttons.insert(.a) }
        if held(.b) { buttons.insert(.b) }
        if held(.select) { buttons.insert(.select) }
        if held(.start) { buttons.insert(.start) }
        if direction({ $0.up.isPressed }) { buttons.insert(.up) }
        if direction({ $0.down.isPressed }) { buttons.insert(.down) }
        if direction({ $0.left.isPressed }) { buttons.insert(.left) }
        if direction({ $0.right.isPressed }) { buttons.insert(.right) }
        let turbo: UInt32 = (held(.turboA) ? 1 : 0) | (held(.turboB) ? 2 : 0)
        // Pause: its button, or by default both shoulder buttons together
        let pause = bindings[.pause] == nil
            ? pressed(GCInputLeftShoulder) && pressed(GCInputRightShoulder)
            : held(.pause)
        return (UInt32(buttons.rawValue), turbo, pause)
    }
}
