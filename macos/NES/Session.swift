import AppKit
import Observation

/// One window's game: the game being played there, if any, its emulation
/// thread and its sound. The game itself runs on the EmulationLoop's
/// thread; this sends it commands.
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
    @ObservationIgnored private var audio: AudioChannel?
    @ObservationIgnored private var statusTask: Task<Void, Never>?

    init() {
        let display = AppSettings.shared.display
        loop?.perform { $0.onSetDisplay(display) }
    }

    /// Applies changed display settings to this window.
    func apply(_ display: DisplayOptions) {
        loop?.perform { $0.onSetDisplay(display) }
    }

    var isPlaying: Bool { gameURL != nil }

    var title: String {
        gameURL?.deletingPathExtension().lastPathComponent ?? "NES"
    }

    /// Whether this game is heard: only the active window's is.
    var isAudible = false {
        didSet { audio?.isAudible = isAudible }
    }

    /// Plays a ROM here, saving and closing the current game first.
    func open(_ url: URL) {
        guard let loop else {
            errorMessage = "Metal isn't available on this Mac."
            return
        }
        do {
            let next = try Console(url: url)
            if audio == nil, let channel = AudioMixer.shared.makeChannel() {
                channel.isAudible = isAudible
                audio = channel
                let ring = channel.ring, rate = channel.sampleRate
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

    /// Saves the game's state, to resume it next time, and closes it.
    /// Waits for the save, so it is safe to call when quitting.
    func close() {
        guard isPlaying else { return }
        loop?.performAndWait { $0.onReplaceConsole(nil) }
        gameURL = nil
    }

    /// Closes the game and releases the thread and sound; for a window
    /// that is going away.
    func shutdown() {
        loop?.shutdown()
        gameURL = nil
        if let audio {
            AudioMixer.shared.remove(audio)
            self.audio = nil
        }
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
