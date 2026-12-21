import AppKit
import Metal
import QuartzCore
import SwiftUI

/// Default keyboard layout, matching the GLFW version's defaults.
/// Key codes are physical (ANSI layout) positions.
private struct KeyMap {
    var buttons: [UInt16: Console.Buttons]
    var turboA: UInt16
    var turboB: UInt16

    static let player1 = KeyMap(
        buttons: [126: .up, 125: .down, 123: .left, 124: .right,
                  36: .start, 76: .start, 60: .select, // Return, keypad Enter, right Shift
                  6: .a, 7: .b],                       // Z, X
        turboA: 0, turboB: 1)                          // A, S
    static let player2 = KeyMap(
        buttons: [34: .up, 40: .down, 38: .left, 37: .right, // I K J L
                  35: .start, 31: .select,                   // P, O
                  4: .a, 5: .b],                             // H, G
        turboA: 32, turboB: 16)                              // U, Y

    /// The held buttons, and the held turbo buttons (bit 0 A, bit 1 B).
    func state(held: Set<UInt16>) -> (buttons: UInt32, turbo: UInt32) {
        var result: Console.Buttons = []
        for (key, button) in buttons where held.contains(key) {
            result.insert(button)
        }
        let turbo: UInt32 = (held.contains(turboA) ? 1 : 0) | (held.contains(turboB) ? 2 : 0)
        return (UInt32(result.rawValue), turbo)
    }
}

/// Key codes of the digit keys 0-9, for save state slots.
private let digitKeys: [UInt16: Int] = [29: 0, 18: 1, 19: 2, 20: 3, 21: 4, 23: 5, 22: 6, 26: 7, 28: 8, 25: 9]
private let rightShiftKey: UInt16 = 60

/// Shows the game, which the EmulationLoop draws into this view's
/// CAMetalLayer from its own thread, and feeds it the keyboard.
final class GameLayerView: NSView {
    var session: Session?
    private var held = Set<UInt16>() { didSet { publishInput() } }
    private var attached = false

    init() {
        super.init(frame: .zero)
        wantsLayer = true
        layerContentsRedrawPolicy = .never
    }

    required init?(coder: NSCoder) { fatalError("not used") }

    override func makeBackingLayer() -> CALayer {
        let layer = CAMetalLayer()
        layer.device = MTLCreateSystemDefaultDevice()
        layer.pixelFormat = Renderer.pixelFormat
        layer.framebufferOnly = true
        layer.backgroundColor = NSColor.black.cgColor
        return layer
    }

    private var metalLayer: CAMetalLayer? { layer as? CAMetalLayer }

    override var acceptsFirstResponder: Bool { true }

    override func viewDidMoveToWindow() {
        super.viewDidMoveToWindow()
        NotificationCenter.default.removeObserver(self)
        guard let window else { return }
        window.makeFirstResponder(self)
        // key-ups go elsewhere while the window is in the background
        NotificationCenter.default.addObserver(
            self, selector: #selector(windowDidResignKey),
            name: NSWindow.didResignKeyNotification, object: window)
        updateDrawableSize()
        if !attached, let metalLayer, let loop = session?.loop {
            attached = true
            loop.attach(metalLayer)
        }
    }

    @objc private func windowDidResignKey() {
        held.removeAll()
    }

    override func layout() {
        super.layout()
        updateDrawableSize()
    }

    override func viewDidChangeBackingProperties() {
        super.viewDidChangeBackingProperties()
        updateDrawableSize()
    }

    private func updateDrawableSize() {
        guard let metalLayer else { return }
        let scale = window?.backingScaleFactor ?? 2
        metalLayer.contentsScale = scale
        let size = CGSize(width: bounds.width * scale, height: bounds.height * scale)
        if size.width > 0, size.height > 0 {
            metalLayer.drawableSize = size
        }
    }

    // MARK: Keyboard

    private func publishInput() {
        let p1 = KeyMap.player1.state(held: held)
        let p2 = KeyMap.player2.state(held: held)
        let bits = p1.buttons | p2.buttons << 8 | p1.turbo << 16 | p2.turbo << 18
        session?.loop?.input.store(bits, ordering: .relaxed)
    }

    override func keyDown(with event: NSEvent) {
        // menu shortcuts arrive via performKeyEquivalent, before this
        guard !event.modifierFlags.contains(.command) else { return super.keyDown(with: event) }
        if let slot = digitKeys[event.keyCode] {
            if !event.isARepeat, session?.isPlaying == true {
                if event.modifierFlags.contains(.shift) {
                    session?.saveState(slot: slot)
                } else {
                    session?.loadState(slot: slot)
                }
            }
            return
        }
        held.insert(event.keyCode)
    }

    override func keyUp(with event: NSEvent) {
        held.remove(event.keyCode)
    }

    override func flagsChanged(with event: NSEvent) {
        // right Shift is Select; it only reports modifier changes
        if event.keyCode == rightShiftKey {
            if event.modifierFlags.contains(.shift) {
                held.insert(rightShiftKey)
            } else {
                held.remove(rightShiftKey)
            }
        }
    }

    override func resignFirstResponder() -> Bool {
        held.removeAll()
        return super.resignFirstResponder()
    }
}

/// The game view, for SwiftUI.
struct GameView: NSViewRepresentable {
    let session: Session

    func makeNSView(context: Context) -> GameLayerView {
        let view = GameLayerView()
        view.session = session
        return view
    }

    func updateNSView(_ view: GameLayerView, context: Context) {
        view.session = session
    }
}
