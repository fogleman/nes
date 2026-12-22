import AppKit
import Observation

/// How the picture is scaled up.
enum Upscaler: Int, CaseIterable, Sendable {
    case sharp, smooth

    var name: String { self == .sharp ? "Sharp" : "Smooth" }
}

/// A look applied over the picture, as in the GLFW version.
enum ScreenEffect: Int, CaseIterable, Sendable {
    case none, scanlines, crt, lcd

    var name: String { ["None", "Scanlines", "CRT", "LCD"][rawValue] }
}

/// The settings each emulation thread needs: how to draw the picture,
/// and how to run the console.
struct DisplayOptions: Sendable, Equatable {
    var upscaler = Upscaler.sharp
    var effect = ScreenEffect.none
    var colorize = false
    var cropOverscan = true
    /// Draw every sprite on a line, not only 8 as the NES can.
    var noSpriteLimit = true
    /// Show the picture a frame ahead, hiding the game's reaction delay.
    var runAhead = false
}

/// What a key can do: a controller button, or turbo A/B.
enum Action: Int, CaseIterable, Sendable {
    case up, down, left, right, a, b, turboA, turboB, select, start

    var name: String {
        ["Up", "Down", "Left", "Right", "A", "B", "Turbo A", "Turbo B", "Select", "Start"][rawValue]
    }
}

/// A key on the keyboard: its physical key code and the label shown for it.
struct Key: Codable, Equatable, Sendable {
    var code: UInt16
    var label: String
}

/// One player's keys, by Action; nil when an action has no key.
struct KeyBindings: Codable, Equatable, Sendable {
    var keys: [Key?]

    subscript(action: Action) -> Key? {
        get { keys[action.rawValue] }
        set { keys[action.rawValue] = newValue }
    }

    /// The GLFW version's defaults. Key codes are ANSI-layout positions.
    static let defaults: [KeyBindings] = [
        KeyBindings(keys: [
            Key(code: 126, label: "↑"), Key(code: 125, label: "↓"),
            Key(code: 123, label: "←"), Key(code: 124, label: "→"),
            Key(code: 6, label: "Z"), Key(code: 7, label: "X"),
            Key(code: 0, label: "A"), Key(code: 1, label: "S"),
            Key(code: 60, label: "Right ⇧"), Key(code: 36, label: "Return"),
        ]),
        KeyBindings(keys: [
            Key(code: 34, label: "I"), Key(code: 40, label: "K"),
            Key(code: 38, label: "J"), Key(code: 37, label: "L"),
            Key(code: 4, label: "H"), Key(code: 5, label: "G"),
            Key(code: 32, label: "U"), Key(code: 16, label: "Y"),
            Key(code: 31, label: "O"), Key(code: 35, label: "P"),
        ]),
    ]
}

/// What a game controller button can do. Directions always come from the
/// D-pad and left stick.
enum PadAction: Int, CaseIterable, Sendable {
    case a, b, turboA, turboB, select, start, pause

    var name: String {
        ["A", "B", "Turbo A", "Turbo B", "Select", "Start", "Pause"][rawValue]
    }
}

/// A controller button: its input name (e.g. GCInputButtonA, "Button A")
/// and the label shown for it.
struct PadButton: Codable, Equatable, Sendable {
    var name: String
    var label: String
}

/// Controller buttons, by PadAction; shared by every controller. A nil
/// Pause means holding both shoulder buttons.
struct PadBindings: Codable, Equatable, Sendable {
    var buttons: [PadButton?]

    subscript(action: PadAction) -> PadButton? {
        get { buttons[action.rawValue] }
        set { buttons[action.rawValue] = newValue }
    }

    /// By position, like on a NES pad: right face button A, bottom B, top
    /// and left turbo A and B. Apple names the bottom face button A.
    static let defaults = PadBindings(buttons: [
        PadButton(name: "Button B", label: "Right face (B)"),
        PadButton(name: "Button A", label: "Bottom face (A)"),
        PadButton(name: "Button Y", label: "Top face (Y)"),
        PadButton(name: "Button X", label: "Left face (X)"),
        PadButton(name: "Button Options", label: "Options (−)"),
        PadButton(name: "Button Menu", label: "Menu (+)"),
        nil,
    ])
}

/// The user's settings, kept between launches in the app's defaults.
/// Changes apply at once to every window.
@MainActor
@Observable
final class AppSettings {
    static let shared = AppSettings()

    var display: DisplayOptions { didSet { save() } }
    /// Output volume, 0 (silent) to 1.
    var volume: Double { didSet { save() } }
    /// Keys of players 1 and 2.
    private(set) var bindings: [KeyBindings] { didSet { save() } }
    /// Game controller buttons, for every controller.
    private(set) var padBindings: PadBindings { didSet { save() } }

    @ObservationIgnored private let defaults = UserDefaults.standard

    private init() {
        let d = UserDefaults.standard
        var display = DisplayOptions()
        display.upscaler = Upscaler(rawValue: d.integer(forKey: "upscaler")) ?? .sharp
        display.effect = ScreenEffect(rawValue: d.integer(forKey: "effect")) ?? .none
        display.colorize = d.bool(forKey: "colorize")
        display.cropOverscan = d.object(forKey: "cropOverscan") as? Bool ?? true
        display.noSpriteLimit = d.object(forKey: "noSpriteLimit") as? Bool ?? true
        display.runAhead = d.bool(forKey: "runAhead")
        self.display = display
        volume = min(max(d.object(forKey: "volume") as? Double ?? 1, 0), 1)
        if let data = d.data(forKey: "keys"),
           let saved = try? JSONDecoder().decode([KeyBindings].self, from: data),
           saved.count == 2, saved.allSatisfy({ $0.keys.count == Action.allCases.count }) {
            bindings = saved
        } else {
            bindings = KeyBindings.defaults
        }
        if let data = d.data(forKey: "padButtons"),
           let saved = try? JSONDecoder().decode(PadBindings.self, from: data),
           saved.buttons.count == PadAction.allCases.count {
            padBindings = saved
        } else {
            padBindings = PadBindings.defaults
        }
    }

    private func save() {
        defaults.set(display.upscaler.rawValue, forKey: "upscaler")
        defaults.set(display.effect.rawValue, forKey: "effect")
        defaults.set(display.colorize, forKey: "colorize")
        defaults.set(display.cropOverscan, forKey: "cropOverscan")
        defaults.set(display.noSpriteLimit, forKey: "noSpriteLimit")
        defaults.set(display.runAhead, forKey: "runAhead")
        defaults.set(volume, forKey: "volume")
        if let data = try? JSONEncoder().encode(bindings) {
            defaults.set(data, forKey: "keys")
        }
        if let data = try? JSONEncoder().encode(padBindings) {
            defaults.set(data, forKey: "padButtons")
        }
    }

    /// Binds a controller button to an action; an action that had it gets
    /// this action's old button, so the two swap.
    func bind(_ button: PadButton?, to action: PadAction) {
        var pad = padBindings
        let previous = pad[action]
        if let button {
            for other in PadAction.allCases where other != action && pad[other]?.name == button.name {
                pad[other] = previous
            }
        }
        pad[action] = button
        padBindings = pad
    }

    func resetPadButtons() {
        padBindings = PadBindings.defaults
    }

    /// Binds `key` to a player's action. If another action (of either
    /// player) had that key, it gets the key this one had, so the two swap.
    func bind(_ key: Key?, player: Int, action: Action) {
        var bindings = self.bindings
        let previous = bindings[player][action]
        if let key {
            for p in bindings.indices {
                for a in Action.allCases where (p, a) != (player, action) && bindings[p][a]?.code == key.code {
                    bindings[p][a] = previous
                }
            }
        }
        bindings[player][action] = key
        self.bindings = bindings
    }

    func resetKeys(player: Int) {
        var bindings = self.bindings
        bindings[player] = KeyBindings.defaults[player]
        // keys the other player had taken from these defaults are freed
        let other = 1 - player
        for a in Action.allCases where bindings[player].keys.contains(where: { $0?.code == bindings[other][a]?.code }) {
            bindings[other][a] = nil
        }
        self.bindings = bindings
    }

    /// Keys that keep a fixed meaning in the game view: the save slots.
    static func isReserved(_ code: UInt16) -> Bool {
        digitKeys[code] != nil
    }
}

/// Key codes of the digit keys 0-9, for save state slots.
let digitKeys: [UInt16: Int] = [29: 0, 18: 1, 19: 2, 20: 3, 21: 4, 23: 5, 22: 6, 26: 7, 28: 8, 25: 9]

/// Modifier keys a player can bind, with the device-dependent bit that
/// tells left from right in NSEvent.modifierFlags.
let modifierKeyMasks: [UInt16: UInt] = [
    56: 0x02, 60: 0x04,     // left, right Shift
    59: 0x01, 62: 0x2000,   // left, right Control
    58: 0x20, 61: 0x40,     // left, right Option
]
