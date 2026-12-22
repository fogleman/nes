import AppKit
import SwiftUI

@main
struct NESApp: App {
    @NSApplicationDelegateAdaptor private var appDelegate: AppDelegate

    var body: some Scene {
        // Game windows are made by WindowManager, so they exist however the
        // app is launched (SwiftUI skips its own window when launched to
        // open a file). This scene is the Settings window and carries the
        // menu commands.
        Settings {
            SettingsView()
        }
        .commands {
            CommandGroup(replacing: .newItem) {
                Button("Open…") { appDelegate.windows.showOpenPanel() }
                    .keyboardShortcut("o")
                Button("Library") { appDelegate.showLibrary() }
                    .keyboardShortcut("l")
            }
            CommandGroup(after: .windowArrangement) {
                Button("Tile Game Windows") { appDelegate.windows.tileWindows() }
                    .keyboardShortcut("t", modifiers: [.command, .option])
            }
            CommandMenu("Console") {
                ConsoleCommands(windows: appDelegate.windows)
            }
        }
    }
}

/// The Console menu; it acts on the active window's game.
private struct ConsoleCommands: View {
    let windows: WindowManager

    private var session: Session? {
        windows.activeSession?.isPlaying == true ? windows.activeSession : nil
    }

    var body: some View {
        Button(session?.isPaused == true ? "Resume" : "Pause") { session?.isPaused.toggle() }
            .keyboardShortcut("p")
            .disabled(session == nil)
        Button("Reset") { session?.reset() }
            .keyboardShortcut("r")
            .disabled(session == nil)
        Button("Take Screenshot") { session?.takeScreenshot() }
            .keyboardShortcut("s")
            .disabled(session == nil)
        Divider()
        Menu("Save State") {
            ForEach(0..<10) { slot in
                Button("Slot \(slot)") { session?.saveState(slot: slot) }
            }
        }
        .disabled(session == nil)
        Menu("Load State") {
            ForEach(0..<10) { slot in
                Button("Slot \(slot)") { session?.loadState(slot: slot) }
            }
        }
        .disabled(session == nil)
    }
}

@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate {
    let windows = WindowManager()
    private var gamepads: GamepadManager?
    private var library: LibraryWindowController?
    private var openedFiles = false

    func applicationDidFinishLaunching(_ notification: Notification) {
        let gamepads = GamepadManager(windows: windows)
        windows.onActiveSessionChange = { [weak gamepads] in gamepads?.activeSessionChanged() }
        self.gamepads = gamepads
        applySettings()
        // `NES path/to/game.nes ...` from the command line
        let args = CommandLine.arguments.dropFirst().filter { !$0.hasPrefix("-") }
        for path in args {
            windows.open(URL(fileURLWithPath: path))
        }
        if args.isEmpty && !openedFiles {
            showLibrary()
        }
    }

    /// Finder: Open With, or ROMs dropped on the Dock icon.
    func application(_ application: NSApplication, open urls: [URL]) {
        openedFiles = true
        for url in urls {
            windows.open(url)
        }
    }

    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows: Bool) -> Bool {
        if !hasVisibleWindows {
            showLibrary()
        }
        return true
    }

    func showLibrary() {
        if library == nil {
            library = LibraryWindowController(windows: windows)
        }
        library?.showWindow(nil)
    }

    /// Applies display and volume settings now and whenever they change.
    private func applySettings() {
        let settings = AppSettings.shared
        withObservationTracking {
            windows.apply(settings.display)
            AudioMixer.shared.volume = Float(settings.volume)
        } onChange: { [weak self] in
            Task { @MainActor in self?.applySettings() }
        }
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
        true
    }

    func applicationWillTerminate(_ notification: Notification) {
        windows.closeAll() // saves every game to resume next time
    }
}
