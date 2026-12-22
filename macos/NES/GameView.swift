import AppKit
import Metal
import QuartzCore
import SwiftUI

/// A player's held buttons, and held turbo buttons (bit 0 A, bit 1 B),
/// under their key bindings.
@MainActor
private func playerState(_ keys: KeyBindings, held: Set<UInt16>) -> (buttons: UInt32, turbo: UInt32) {
    func down(_ action: Action) -> Bool {
        keys[action].map { held.contains($0.code) } ?? false
    }
    var buttons: Console.Buttons = []
    let map: [(Action, Console.Buttons)] = [
        (.up, .up), (.down, .down), (.left, .left), (.right, .right),
        (.a, .a), (.b, .b), (.select, .select), (.start, .start),
    ]
    for (action, button) in map where down(action) {
        buttons.insert(button)
    }
    let turbo: UInt32 = (down(.turboA) ? 1 : 0) | (down(.turboB) ? 2 : 0)
    return (UInt32(buttons.rawValue), turbo)
}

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
        let bindings = AppSettings.shared.bindings
        let p1 = playerState(bindings[0], held: held)
        let p2 = playerState(bindings[1], held: held)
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
        // modifier keys (e.g. right Shift for Select) only report changes;
        // the device-dependent flag bits tell left from right
        if let mask = modifierKeyMasks[event.keyCode] {
            if event.modifierFlags.rawValue & mask != 0 {
                held.insert(event.keyCode)
            } else {
                held.remove(event.keyCode)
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
