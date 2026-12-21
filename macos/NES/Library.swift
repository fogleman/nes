import AppKit
import Observation
import SwiftUI

/// A ROM in the library.
struct LibraryGame: Identifiable, Hashable {
    let url: URL
    var id: URL { url }
    var title: String { url.deletingPathExtension().lastPathComponent }
}

/// The games in the library folder (and its subfolders). The folder is
/// remembered; until one is chosen, it is the folder of the last ROM opened.
@MainActor
@Observable
final class Library {
    static let shared = Library()

    private(set) var folder: URL?
    private(set) var games: [LibraryGame] = []
    private(set) var isScanning = false

    private init() {
        if let path = UserDefaults.standard.string(forKey: "libraryFolder") {
            folder = URL(fileURLWithPath: path, isDirectory: true)
        }
    }

    func choose(_ folder: URL) {
        self.folder = folder
        UserDefaults.standard.set(folder.path, forKey: "libraryFolder")
        ThumbnailStore.shared.reset()
        scan()
    }

    func showFolderPanel() {
        let panel = NSOpenPanel()
        panel.canChooseDirectories = true
        panel.canChooseFiles = false
        panel.prompt = "Choose"
        panel.message = "Choose the folder with your NES ROMs."
        panel.directoryURL = folder
        if panel.runModal() == .OK, let url = panel.url {
            choose(url)
        }
    }

    /// A game was opened: without a library folder yet, use its folder.
    func noteOpened(_ rom: URL) {
        if folder == nil {
            choose(rom.deletingLastPathComponent())
        }
    }

    /// Finds the folder's ROMs again, off the main thread.
    func scan() {
        guard let folder else { return }
        isScanning = true
        Task.detached(priority: .userInitiated) {
            let found = Self.findROMs(in: folder)
            await MainActor.run {
                self.games = found
                self.isScanning = false
            }
        }
    }

    private nonisolated static func findROMs(in folder: URL) -> [LibraryGame] {
        guard let files = FileManager.default.enumerator(
            at: folder, includingPropertiesForKeys: [.isRegularFileKey],
            options: [.skipsHiddenFiles, .skipsPackageDescendants]) else { return [] }
        var games: [LibraryGame] = []
        for case let url as URL in files where url.pathExtension.lowercased() == "nes" {
            games.append(LibraryGame(url: url))
        }
        return games.sorted { $0.title.localizedStandardCompare($1.title) == .orderedAscending }
    }
}

/// The library window: a grid of the games, with their title screens.
@MainActor
final class LibraryWindowController: NSWindowController, NSWindowDelegate {
    init(windows: WindowManager) {
        let window = NSWindow(
            contentRect: NSRect(x: 0, y: 0, width: 900, height: 640),
            styleMask: [.titled, .closable, .miniaturizable, .resizable],
            backing: .buffered, defer: false)
        window.title = "Library"
        window.contentMinSize = NSSize(width: 420, height: 320)
        window.isReleasedWhenClosed = false
        window.tabbingMode = .disallowed
        window.toolbarStyle = .unified
        super.init(window: window)
        window.delegate = self
        window.contentView = NSHostingView(rootView: LibraryView(windows: windows))
        window.setFrameAutosaveName("LibraryWindow")
        if !window.setFrameUsingName("LibraryWindow") {
            window.center()
        }
    }

    required init?(coder: NSCoder) { fatalError("not used") }

    override func showWindow(_ sender: Any?) {
        super.showWindow(sender)
        window?.makeKeyAndOrderFront(sender)
        NSApp.activate()
    }

    func windowDidBecomeKey(_ notification: Notification) {
        // pick up ROMs added since
        Library.shared.scan()
    }
}

struct LibraryView: View {
    let windows: WindowManager
    private let library = Library.shared
    @State private var query = ""
    @State private var selection: URL?

    private var shown: [LibraryGame] {
        query.isEmpty ? library.games : library.games.filter { $0.title.localizedStandardContains(query) }
    }

    var body: some View {
        Group {
            if library.folder == nil {
                ContentUnavailableView {
                    Label("No Library Folder", systemImage: "folder")
                } description: {
                    Text("Choose the folder with your NES ROMs. Its subfolders are included.")
                } actions: {
                    Button("Choose Folder…") { library.showFolderPanel() }
                        .buttonStyle(.glassProminent)
                }
            } else if library.games.isEmpty && !library.isScanning {
                ContentUnavailableView {
                    Label("No Games", systemImage: "gamecontroller")
                } description: {
                    Text("There are no .nes files in \(library.folder?.lastPathComponent ?? "this folder").")
                } actions: {
                    Button("Choose Folder…") { library.showFolderPanel() }
                }
            } else if shown.isEmpty {
                ContentUnavailableView.search(text: query)
            } else {
                grid
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .searchable(text: $query, placement: .toolbar, prompt: "Search Games")
        .toolbar {
            ToolbarItem(placement: .navigation) {
                Button {
                    library.showFolderPanel()
                } label: {
                    Label(library.folder?.lastPathComponent ?? "Choose Folder…", systemImage: "folder")
                        .labelStyle(.titleAndIcon)
                }
                .help("Choose the library folder")
            }
        }
        .task { library.scan() }
    }

    private var grid: some View {
        ScrollView {
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 190, maximum: 260), spacing: 20)], spacing: 24) {
                ForEach(shown) { game in
                    GameTile(game: game, isSelected: selection == game.url)
                        .onTapGesture(count: 2) { windows.open(game.url) }
                        .onTapGesture { selection = game.url }
                }
            }
            .padding(20)
        }
        .focusable()
        .focusEffectDisabled()
        .onKeyPress(.return) {
            guard let selection else { return .ignored }
            windows.open(selection)
            return .handled
        }
    }
}

private struct GameTile: View {
    let game: LibraryGame
    let isSelected: Bool
    private let thumbnails = ThumbnailStore.shared

    var body: some View {
        VStack(spacing: 8) {
            ZStack {
                if let image = thumbnails.image(for: game.url) {
                    Image(nsImage: image)
                        .resizable()
                        .interpolation(.none)
                } else {
                    Rectangle().fill(.black)
                    ProgressView().controlSize(.small)
                }
            }
            .aspectRatio(256.0 / 240.0, contentMode: .fit)
            .clipShape(RoundedRectangle(cornerRadius: 8))
            .overlay {
                RoundedRectangle(cornerRadius: 8)
                    .strokeBorder(isSelected ? Color.accentColor : .clear, lineWidth: 3)
            }
            .shadow(radius: 3, y: 1)
            Text(game.title)
                .font(.callout)
                .lineLimit(2)
                .multilineTextAlignment(.center)
                .foregroundStyle(isSelected ? .primary : .secondary)
        }
        .frame(maxHeight: .infinity, alignment: .top)
        .contentShape(Rectangle())
        .help(game.url.path)
    }
}
