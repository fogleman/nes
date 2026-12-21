import AppKit
import Observation
import UniformTypeIdentifiers

/// The app's state: the game being played, if any, and the audio output.
/// The game itself runs on the EmulationLoop's thread; this sends it
/// commands.
@MainActor
@Observable
final class Session {
    /// The URL of the game being played.
    private(set) var gameURL: URL?
    var isPaused = false {
        didSet {
            let paused = isPaused
            loop?.perform { $0.onSetPaused(paused) }
        }
    }
    /// A short message shown over the game, e.g. "Saved to slot 3".
    private(set) var status: String?
    var errorMessage: String?

    @ObservationIgnored let loop = EmulationLoop(renderer: Renderer())
    @ObservationIgnored private let audio = AudioOutput()
    @ObservationIgnored private var statusTask: Task<Void, Never>?

    static let romType = UTType(filenameExtension: "nes") ?? .data

    var isPlaying: Bool { gameURL != nil }

    var title: String {
        gameURL?.deletingPathExtension().lastPathComponent ?? "NES"
    }

    /// Opens a ROM, saving and closing the current game first.
    func open(_ url: URL) {
        guard let loop else {
            errorMessage = "Metal isn't available on this Mac."
            return
        }
        do {
            let next = try Console(url: url)
            if !isPlaying {
                audio.start()
                let ring = audio.ring, rate = audio.sampleRate
                loop.perform { $0.onSetAudio(ring: ring, sampleRate: rate) }
            }
            loop.perform { $0.onReplaceConsole(next) }
            gameURL = url
            isPaused = false
            NSDocumentController.shared.noteNewRecentDocumentURL(url)
        } catch {
            errorMessage = "\(url.lastPathComponent): \(error.localizedDescription)"
        }
    }

    func showOpenPanel() {
        let panel = NSOpenPanel()
        panel.allowedContentTypes = [Self.romType]
        panel.allowsMultipleSelection = false
        if panel.runModal() == .OK, let url = panel.url {
            open(url)
        }
    }

    /// Saves the game's state, to resume it next time, and closes it.
    /// Waits for the save, so it is safe to call when quitting.
    func close() {
        guard isPlaying else { return }
        loop?.performAndWait { $0.onReplaceConsole(nil) }
        gameURL = nil
        audio.stop()
    }

    func reset() {
        loop?.perform { $0.onConsole { $0.reset() } }
    }

    func saveState(slot: Int) {
        loop?.perform { loop in
            let saved = loop.onConsole { $0.save(slot: slot) } ?? false
            Task { @MainActor in
                self.showStatus(saved ? "Saved to slot \(slot)" : "Couldn't save to slot \(slot)")
            }
        }
    }

    func loadState(slot: Int) {
        loop?.perform { loop in
            let loaded = loop.onConsole { $0.load(slot: slot) } ?? false
            Task { @MainActor in
                self.showStatus(loaded ? "Loaded slot \(slot)" : "Slot \(slot) is empty")
            }
        }
    }

    private func showStatus(_ message: String) {
        status = message
        statusTask?.cancel()
        statusTask = Task {
            try? await Task.sleep(for: .seconds(1.5))
            if !Task.isCancelled { status = nil }
        }
    }
}
