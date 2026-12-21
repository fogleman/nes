import AppKit
import SwiftUI

/// The Settings window (⌘,).
struct SettingsView: View {
    var body: some View {
        TabView {
            Tab("Display", systemImage: "display") {
                DisplaySettings()
            }
            Tab("Sound", systemImage: "speaker.wave.2") {
                SoundSettings()
            }
            Tab("Controls", systemImage: "gamecontroller") {
                ControlsSettings()
            }
        }
        .frame(width: 520)
    }
}

private struct DisplaySettings: View {
    @Bindable private var settings = AppSettings.shared

    var body: some View {
        Form {
            Picker("Upscaling", selection: $settings.display.upscaler) {
                ForEach(Upscaler.allCases, id: \.self) { Text($0.name) }
            }
            .pickerStyle(.segmented)
            Picker("Effect", selection: $settings.display.effect) {
                ForEach(ScreenEffect.allCases, id: \.self) { Text($0.name) }
            }
            Toggle(isOn: $settings.display.colorize) {
                Text("Colorize")
                Text("Blends similar neighbouring colours into in-between shades, keeping edges sharp.")
            }
            Toggle(isOn: $settings.display.cropOverscan) {
                Text("Crop overscan")
                Text("Hides the top and bottom 8 rows, which a TV cut off.")
            }
        }
        .formStyle(.grouped)
    }
}

private struct SoundSettings: View {
    @Bindable private var settings = AppSettings.shared

    var body: some View {
        Form {
            LabeledContent("Volume") {
                HStack {
                    Image(systemName: "speaker.fill").foregroundStyle(.secondary)
                    Slider(value: $settings.volume, in: 0...1)
                    Image(systemName: "speaker.wave.3.fill").foregroundStyle(.secondary)
                }
            }
            Text("Only the active window's game is heard.")
                .foregroundStyle(.secondary)
        }
        .formStyle(.grouped)
    }
}

private struct ControlsSettings: View {
    @State private var player = 0
    private let settings = AppSettings.shared

    var body: some View {
        Form {
            Section {
                Picker("Keyboard", selection: $player) {
                    Text("Player 1").tag(0)
                    Text("Player 2").tag(1)
                }
                .pickerStyle(.segmented)
                ForEach(Action.allCases, id: \.self) { action in
                    LabeledContent(action.name) {
                        KeyField(player: player, action: action, key: settings.bindings[player][action])
                            .frame(width: 130, height: 24)
                    }
                }
            } footer: {
                HStack {
                    Text("Click a key, then press the new one. Delete clears it, Esc cancels. 0–9 are kept for save states.")
                        .foregroundStyle(.secondary)
                    Spacer()
                    Button("Restore Defaults") { AppSettings.shared.resetKeys(player: player) }
                }
            }
            Section("Game controllers") {
                Grid(alignment: .leading, horizontalSpacing: 16, verticalSpacing: 4) {
                    row("D-pad", "D-pad or left stick")
                    row("A / B", "Right / bottom face button")
                    row("Turbo A / B", "Top / left face button")
                    row("Start / Select", "Menu (+) / Options (−, Back, Share)")
                    row("Pause", "Hold both shoulder buttons")
                }
                Text("The first controller is player 1, the second player 2. Remap buttons in System Settings › Game Controllers.")
                    .foregroundStyle(.secondary)
            }
        }
        .formStyle(.grouped)
    }

    private func row(_ nes: String, _ pad: String) -> some View {
        GridRow {
            Text(nes)
            Text(pad).foregroundStyle(.secondary)
        }
    }
}

/// Shows a player's key for an action; click it and press a key to rebind.
private struct KeyField: NSViewRepresentable {
    let player: Int
    let action: Action
    let key: Key?

    func makeNSView(context: Context) -> KeyRecorderView {
        KeyRecorderView()
    }

    func updateNSView(_ view: KeyRecorderView, context: Context) {
        view.player = player
        view.action = action
        view.key = key
        view.refresh()
    }
}

/// A clickable key field that records the next key pressed.
final class KeyRecorderView: NSView {
    var player = 0
    var action = Action.up
    var key: Key?
    private var recording = false {
        didSet { refresh() }
    }
    private let label = NSTextField(labelWithString: "")

    init() {
        super.init(frame: .zero)
        wantsLayer = true
        layer?.cornerRadius = 6
        layer?.borderWidth = 1
        label.alignment = .center
        label.translatesAutoresizingMaskIntoConstraints = false
        addSubview(label)
        NSLayoutConstraint.activate([
            label.centerXAnchor.constraint(equalTo: centerXAnchor),
            label.centerYAnchor.constraint(equalTo: centerYAnchor),
            label.leadingAnchor.constraint(greaterThanOrEqualTo: leadingAnchor, constant: 4),
        ])
        refresh()
    }

    required init?(coder: NSCoder) { fatalError("not used") }

    override var acceptsFirstResponder: Bool { true }

    override func mouseDown(with event: NSEvent) {
        recording = true
        window?.makeFirstResponder(self)
    }

    override func resignFirstResponder() -> Bool {
        recording = false
        return super.resignFirstResponder()
    }

    func refresh() {
        if recording {
            label.stringValue = "Press a key…"
            label.textColor = .controlAccentColor
            layer?.borderColor = NSColor.controlAccentColor.cgColor
        } else {
            label.stringValue = key?.label ?? "—"
            label.textColor = key == nil ? .secondaryLabelColor : .labelColor
            layer?.borderColor = NSColor.separatorColor.cgColor
        }
        layer?.backgroundColor = NSColor.controlBackgroundColor.cgColor
    }

    override func keyDown(with event: NSEvent) {
        guard recording else { return super.keyDown(with: event) }
        switch event.keyCode {
        case 53: // Esc: cancel
            break
        case 51, 117: // Delete, forward Delete: clear
            AppSettings.shared.bind(nil, player: player, action: action)
        default:
            if event.modifierFlags.contains(.command) || AppSettings.isReserved(event.keyCode) {
                NSSound.beep()
                return
            }
            AppSettings.shared.bind(Key(code: event.keyCode, label: Self.label(for: event)),
                                    player: player, action: action)
        }
        stopRecording()
    }

    override func flagsChanged(with event: NSEvent) {
        // a modifier key on its own, e.g. right Shift
        guard recording, let mask = modifierKeyMasks[event.keyCode],
              event.modifierFlags.rawValue & mask != 0 else { return }
        AppSettings.shared.bind(Key(code: event.keyCode, label: Self.label(for: event)),
                                player: player, action: action)
        stopRecording()
    }

    private func stopRecording() {
        recording = false
        window?.makeFirstResponder(nil)
    }

    private static let specialLabels: [UInt16: String] = [
        126: "↑", 125: "↓", 123: "←", 124: "→",
        36: "Return", 76: "Enter", 48: "Tab", 49: "Space",
        56: "Left ⇧", 60: "Right ⇧", 59: "Left ⌃", 62: "Right ⌃", 58: "Left ⌥", 61: "Right ⌥",
        115: "Home", 119: "End", 116: "Page Up", 121: "Page Down",
        122: "F1", 120: "F2", 99: "F3", 118: "F4", 96: "F5", 97: "F6",
        98: "F7", 100: "F8", 101: "F9", 109: "F10", 103: "F11", 111: "F12",
    ]

    /// The label shown for a key: its name, or the character it types.
    private static func label(for event: NSEvent) -> String {
        if let special = specialLabels[event.keyCode] {
            return special
        }
        let typed = event.charactersIgnoringModifiers?.uppercased() ?? ""
        if typed.isEmpty || typed.unicodeScalars.contains(where: { CharacterSet.controlCharacters.contains($0) }) {
            return "Key \(event.keyCode)"
        }
        // keypad keys type the same characters as the main ones
        let keypad: Set<UInt16> = [65, 67, 69, 75, 78, 81, 82, 83, 84, 85, 86, 87, 88, 89, 91, 92]
        return keypad.contains(event.keyCode) ? "Keypad \(typed)" : typed
    }
}
