import AppKit
import Observation
import SwiftUI
import UniformTypeIdentifiers

/// The game windows: one per game, each with its own Session.
@MainActor
@Observable
final class WindowManager {
    /// The session of the window most recently made active; the Console
    /// menu acts on it, and only its game is heard.
    private(set) var activeSession: Session?

    @ObservationIgnored private var controllers: [GameWindowController] = []
    /// Called when the active window changes.
    @ObservationIgnored var onActiveSessionChange: (() -> Void)?

    static let romType = UTType(filenameExtension: "nes") ?? .data

    /// Opens a game: brings its window to the front if it is already open
    /// (two windows of one game would overwrite each other's saves), else
    /// plays it in `session`'s window, an empty window, or a new one.
    func open(_ url: URL, in session: Session? = nil) {
        let url = url.standardizedFileURL
        if let existing = controllers.first(where: { $0.session.gameURL?.standardizedFileURL == url }) {
            existing.showWindow(nil)
            return
        }
        let controller = controllers.first(where: { $0.session === session })
            ?? controllers.first(where: { !$0.session.isPlaying })
            ?? makeWindow()
        controller.session.open(url)
        if controller.session.isPlaying {
            Library.shared.noteOpened(url)
            controller.showWindow(nil)
        } else if !controller.session.isPlaying && controller.window?.isVisible != true {
            // couldn't open it: say so in a window that would otherwise stay empty
            controller.showWindow(nil)
        }
    }

    /// Asks for a ROM; it opens in `session`'s window, or a new one.
    func showOpenPanel(in session: Session? = nil) {
        let panel = NSOpenPanel()
        panel.allowedContentTypes = [Self.romType]
        panel.allowsMultipleSelection = true
        guard panel.runModal() == .OK else { return }
        for (i, url) in panel.urls.enumerated() {
            open(url, in: i == 0 ? session : nil)
        }
    }

    /// Shows a window, creating an empty one if there is none.
    func showAnyWindow() {
        (controllers.last ?? makeWindow()).showWindow(nil)
    }

    /// Applies changed display settings to every window.
    func apply(_ display: DisplayOptions) {
        for controller in controllers {
            controller.session.apply(display)
        }
    }

    /// The windows with a game in them, on screen.
    private var gameWindows: [NSWindow] {
        controllers.compactMap { controller in
            guard controller.session.isPlaying, let window = controller.window,
                  window.isVisible, !window.isMiniaturized,
                  !window.styleMask.contains(.fullScreen) else { return nil }
            return window
        }
    }

    /// Arranges the game windows in a grid filling the screen of the key
    /// window, in reading order of where they are now, with as many
    /// columns as make the games largest.
    func tileWindows() {
        let windows = gameWindows.sorted {
            // top to bottom (in rows of 100 points), then left to right
            let a = (-Int($0.frame.maxY) / 100, Int($0.frame.minX))
            let b = (-Int($1.frame.maxY) / 100, Int($1.frame.minX))
            return a < b
        }
        guard !windows.isEmpty,
              let screen = (NSApp.keyWindow?.screen ?? windows[0].screen ?? NSScreen.main)?.visibleFrame
        else { return }
        let titleBar = windows[0].frame.height - windows[0].contentLayoutRect.height
        let gap: CGFloat = 8
        let picture = CGSize(width: 256, height: AppSettings.shared.display.cropOverscan ? 224 : 240)
        // how much the picture is scaled up in a grid with this many columns
        func scale(columns: Int) -> CGFloat {
            let rows = (windows.count + columns - 1) / columns
            let width = (screen.width - gap * CGFloat(columns + 1)) / CGFloat(columns)
            let height = (screen.height - gap * CGFloat(rows + 1)) / CGFloat(rows) - titleBar
            return min(width / picture.width, height / picture.height)
        }
        let columns = (1...windows.count).max { scale(columns: $0) < scale(columns: $1) } ?? 1
        let rows = (windows.count + columns - 1) / columns
        // windows just big enough for the picture, the grid centred
        let size = scale(columns: columns)
        let width = (picture.width * size).rounded(.down)
        let height = (picture.height * size).rounded(.down) + titleBar
        let gridWidth = CGFloat(columns) * width + CGFloat(columns - 1) * gap
        let gridHeight = CGFloat(rows) * height + CGFloat(rows - 1) * gap
        let left = screen.midX - gridWidth / 2, top = screen.midY + gridHeight / 2
        for (i, window) in windows.enumerated() {
            let column = i % columns, row = i / columns
            // a last row that isn't full is centred too
            let inRow = row == rows - 1 ? windows.count - row * columns : columns
            let indent = CGFloat(columns - inRow) * (width + gap) / 2
            let frame = NSRect(
                x: left + indent + CGFloat(column) * (width + gap),
                y: top - CGFloat(row + 1) * height - CGFloat(row) * gap,
                width: width, height: height)
            window.setFrame(frame.integral, display: true, animate: true)
        }
    }

    /// Saves every game; for quitting.
    func closeAll() {
        for controller in controllers {
            controller.session.shutdown()
        }
    }

    private func makeWindow() -> GameWindowController {
        let controller = GameWindowController(manager: self, cascadeFrom: controllers.last?.window)
        controllers.append(controller)
        return controller
    }

    fileprivate func windowBecameActive(_ controller: GameWindowController) {
        activeSession = controller.session
        for other in controllers {
            other.session.isAudible = other === controller
        }
        onActiveSessionChange?()
    }

    fileprivate func windowClosed(_ controller: GameWindowController) {
        controller.session.shutdown()
        controllers.removeAll { $0 === controller }
        if activeSession === controller.session {
            activeSession = nil
            onActiveSessionChange?()
        }
    }
}

/// A window playing one game.
@MainActor
final class GameWindowController: NSWindowController, NSWindowDelegate {
    let session = Session()
    private weak var manager: WindowManager?

    init(manager: WindowManager, cascadeFrom previous: NSWindow?) {
        self.manager = manager
        let window = NSWindow(
            contentRect: NSRect(x: 0, y: 0, width: 256 * 3, height: 224 * 3),
            styleMask: [.titled, .closable, .miniaturizable, .resizable],
            backing: .buffered, defer: false)
        window.contentMinSize = NSSize(width: 256, height: 224)
        window.isReleasedWhenClosed = false
        window.collectionBehavior.insert(.fullScreenPrimary)
        window.tabbingMode = .disallowed
        super.init(window: window)
        window.delegate = self
        window.contentView = NSHostingView(rootView: ContentView(session: session, manager: manager))
        if let previous {
            // place it below and right of the last window
            window.setFrame(previous.frame, display: false)
            window.setFrameTopLeftPoint(window.cascadeTopLeft(from: NSPoint(x: previous.frame.minX, y: previous.frame.maxY)))
        } else {
            // the first window remembers where it was
            window.setFrameAutosaveName("GameWindow")
            if !window.setFrameUsingName("GameWindow") {
                window.center()
            }
        }
        trackTitle()
    }

    required init?(coder: NSCoder) { fatalError("not used") }

    override func showWindow(_ sender: Any?) {
        super.showWindow(sender)
        window?.makeKeyAndOrderFront(sender)
        NSApp.activate()
    }

    /// Keeps the window title on the game's name.
    private func trackTitle() {
        withObservationTracking {
            window?.title = session.title
        } onChange: { [weak self] in
            Task { @MainActor in self?.trackTitle() }
        }
    }

    func windowDidBecomeKey(_ notification: Notification) {
        manager?.windowBecameActive(self)
    }

    func windowWillClose(_ notification: Notification) {
        manager?.windowClosed(self)
    }
}

struct ContentView: View {
    @Bindable var session: Session
    let manager: WindowManager

    var body: some View {
        ZStack {
            GameView(session: session)
            if !session.isPlaying {
                VStack(spacing: 12) {
                    Text("Open a ROM to play")
                        .font(.title2)
                    Text("Choose File › Open (⌘O), or drop a .nes file here.")
                        .foregroundStyle(.secondary)
                    Button("Open…") { manager.showOpenPanel(in: session) }
                        .buttonStyle(.glassProminent)
                }
                .foregroundStyle(.white)
            }
            if let status = session.status {
                Text(status)
                    .padding(.horizontal, 14)
                    .padding(.vertical, 8)
                    .glassEffect()
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
                    .padding(.top, 12)
                    .transition(.opacity)
            }
            if session.isPaused {
                Text("Paused")
                    .font(.title2)
                    .padding(.horizontal, 18)
                    .padding(.vertical, 10)
                    .glassEffect()
            }
        }
        .animation(.default, value: session.status)
        .background(.black)
        .frame(minWidth: 256, minHeight: 224)
        .dropDestination(for: URL.self) { urls, _ in
            let roms = urls.filter { $0.pathExtension.lowercased() == "nes" }
            guard !roms.isEmpty else { return false }
            // the first replaces this window's game; any others get their own
            for (i, url) in roms.enumerated() {
                manager.open(url, in: i == 0 ? session : nil)
            }
            return true
        }
        .alert("Couldn't open the game", isPresented: Binding(
            get: { session.errorMessage != nil },
            set: { if !$0 { session.errorMessage = nil } }
        )) {
            Button("OK") {}
        } message: {
            Text(session.errorMessage ?? "")
        }
    }
}
