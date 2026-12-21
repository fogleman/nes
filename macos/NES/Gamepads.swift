import AppKit
import GameController

/// Feeds connected game controllers to the active window's game: the
/// first pad is player 1, the second player 2.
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

    init(windows: WindowManager) {
        self.windows = windows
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
        var bits: UInt32 = 0
        var comboHeld = false
        // in the background a pad's last state would stay held
        for (player, pad) in pads.prefix(2).enumerated() where NSApp.isActive {
            let state = Self.read(pad.physicalInputProfile)
            bits |= state.buttons << (8 * player) | state.turbo << (16 + 2 * player)
            comboHeld = comboHeld || state.pauseCombo
        }
        target?.padInput.store(bits, ordering: .relaxed)
        if bits != lastBits {
            Self.log("pads: buttons \(String(bits, radix: 2)) -> \(target == nil ? "no game" : "game")")
            lastBits = bits
        }
        // holding both shoulder buttons toggles pause
        if comboHeld && !pauseComboHeld, let session = windows?.activeSession, session.isPlaying {
            session.isPaused.toggle()
        }
        pauseComboHeld = comboHeld
    }

    private static func read(_ profile: GCPhysicalInputProfile) -> (buttons: UInt32, turbo: UInt32, pauseCombo: Bool) {
        func pressed(_ name: String) -> Bool {
            profile.buttons[name]?.isPressed ?? false
        }
        func direction(_ check: (GCControllerDirectionPad) -> Bool) -> Bool {
            [GCInputDirectionPad, GCInputLeftThumbstick].contains { name in
                profile.dpads[name].map(check) ?? false
            }
        }
        var buttons: Console.Buttons = []
        if pressed(GCInputButtonB) { buttons.insert(.a) } // right
        if pressed(GCInputButtonA) { buttons.insert(.b) } // bottom
        if pressed(GCInputButtonMenu) { buttons.insert(.start) }
        let hasSelect = profile.buttons[GCInputButtonOptions] != nil
        if pressed(hasSelect ? GCInputButtonOptions : GCInputButtonHome) { buttons.insert(.select) }
        if direction({ $0.up.isPressed }) { buttons.insert(.up) }
        if direction({ $0.down.isPressed }) { buttons.insert(.down) }
        if direction({ $0.left.isPressed }) { buttons.insert(.left) }
        if direction({ $0.right.isPressed }) { buttons.insert(.right) }
        let turbo: UInt32 = (pressed(GCInputButtonY) ? 1 : 0) | (pressed(GCInputButtonX) ? 2 : 0) // top, left
        let combo = pressed(GCInputLeftShoulder) && pressed(GCInputRightShoulder)
        return (UInt32(buttons.rawValue), turbo, combo)
    }
}
