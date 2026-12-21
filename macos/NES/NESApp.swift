import AppKit
import SwiftUI

@main
struct NESApp: App {
    @NSApplicationDelegateAdaptor private var appDelegate: AppDelegate

    var body: some Scene {
        // The game window is created by AppDelegate, so it exists however the
        // app is launched (SwiftUI skips its own window when launched to open
        // a file). This scene only carries the menu commands.
        Settings {
            EmptyView()
        }
        .commands {
            CommandGroup(replacing: .newItem) {
                Button("Open…") { appDelegate.session.showOpenPanel() }
                    .keyboardShortcut("o")
            }
            CommandMenu("Console") {
                ConsoleCommands(session: appDelegate.session)
            }
        }
    }
}

private struct ConsoleCommands: View {
    let session: Session

    var body: some View {
        Button(session.isPaused ? "Resume" : "Pause") { session.isPaused.toggle() }
            .keyboardShortcut("p")
            .disabled(!session.isPlaying)
        Button("Reset") { session.reset() }
            .keyboardShortcut("r")
            .disabled(!session.isPlaying)
        Divider()
        Menu("Save State") {
            ForEach(0..<10) { slot in
                Button("Slot \(slot)") { session.saveState(slot: slot) }
            }
        }
        .disabled(!session.isPlaying)
        Menu("Load State") {
            ForEach(0..<10) { slot in
                Button("Slot \(slot)") { session.loadState(slot: slot) }
            }
        }
        .disabled(!session.isPlaying)
        Divider()
        Button("Close Game") { session.close() }
            .keyboardShortcut("w", modifiers: [.command, .shift])
            .disabled(!session.isPlaying)
    }
}

@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate {
    let session = Session()

    private var window: NSWindow?

    func applicationDidFinishLaunching(_ notification: Notification) {
        showWindow()
        // `NES path/to/game.nes` from the command line (Xcode: scheme arguments)
        let args = CommandLine.arguments.dropFirst().filter { !$0.hasPrefix("-") }
        if !session.isPlaying, let path = args.first {
            session.open(URL(fileURLWithPath: path))
        }
    }

    /// Finder: Open With, or a ROM dropped on the Dock icon.
    func application(_ application: NSApplication, open urls: [URL]) {
        if let url = urls.first {
            session.open(url)
        }
        showWindow()
    }

    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows: Bool) -> Bool {
        showWindow()
        return true
    }

    /// Keeps the window title on the game's name.
    private func trackTitle() {
        withObservationTracking {
            window?.title = session.title
        } onChange: {
            Task { @MainActor in self.trackTitle() }
        }
    }

    private func showWindow() {
        if window == nil {
            let window = NSWindow(
                contentRect: NSRect(x: 0, y: 0, width: 256 * 3, height: 224 * 3),
                styleMask: [.titled, .closable, .miniaturizable, .resizable],
                backing: .buffered, defer: false)
            window.contentView = NSHostingView(rootView: ContentView(session: session))
            window.contentMinSize = NSSize(width: 256, height: 224)
            window.isReleasedWhenClosed = false
            window.collectionBehavior.insert(.fullScreenPrimary)
            window.setFrameAutosaveName("GameWindow")
            if !window.setFrameUsingName("GameWindow") {
                window.center()
            }
            self.window = window
            trackTitle()
        }
        window?.makeKeyAndOrderFront(nil)
        NSApp.activate()
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
        true
    }

    func applicationWillTerminate(_ notification: Notification) {
        session.close() // saves the game to resume next time
    }
}

struct ContentView: View {
    @Bindable var session: Session

    var body: some View {
        ZStack {
            GameView(session: session)
            if !session.isPlaying {
                VStack(spacing: 12) {
                    Text("Open a ROM to play")
                        .font(.title2)
                    Text("Choose File › Open (⌘O), or drop a .nes file here.")
                        .foregroundStyle(.secondary)
                    Button("Open…") { session.showOpenPanel() }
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
            guard let url = urls.first(where: { $0.pathExtension.lowercased() == "nes" }) else { return false }
            session.open(url)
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
