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
            CommandGroup(replacing: .appInfo) {
                Button("About Go-NES") { showAboutPanel() }
            }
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

/// The standard About panel, with credits for this app and the emulator
/// it is built on.
@MainActor
private func showAboutPanel() {
    let body = NSFont.systemFont(ofSize: NSFont.smallSystemFontSize)
    let center = NSMutableParagraphStyle()
    center.alignment = .center
    center.paragraphSpacing = 6
    let credits = NSMutableAttributedString()
    func add(_ text: String, link: String? = nil, bold: Bool = false) {
        var attributes: [NSAttributedString.Key: Any] = [
            .font: bold ? NSFont.boldSystemFont(ofSize: body.pointSize) : body,
            .foregroundColor: NSColor.labelColor,
            .paragraphStyle: center,
        ]
        if let link { attributes[.link] = URL(string: link) }
        credits.append(NSAttributedString(string: text, attributes: attributes))
    }
    add("go-nes", link: "https://github.com/emmanuelay/go-nes", bold: true)
    add(" by Emmanuel Ay:\nthe macOS app, and accuracy and mapper work on the core.\n")
    add("Based on ")
    add("nes", link: "https://github.com/fogleman/nes", bold: true)
    add(" by Michael Fogleman,\nwho wrote the original emulator core and GLFW front end.")
    NSApp.orderFrontStandardAboutPanel(options: [.credits: credits])
    NSApp.activate()
}
