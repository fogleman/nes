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
        gameURL?.deletingPathExtension().lastPathComponent ?? "Go-NES"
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

    /// Saves the picture as a PNG, 4x and with sharp pixels, where macOS
    /// saves screenshots, named after the game and the time.
    func takeScreenshot() {
        guard let game = gameURL?.deletingPathExtension().lastPathComponent else { return }
        let crop = AppSettings.shared.display.cropOverscan
        loop?.perform { loop in
            let pixels = loop.onConsole { console in
                var pixels = Data(count: Console.width * Console.height * 4)
                pixels.withUnsafeMutableBytes { console.copyFrame(to: $0.baseAddress!.assumingMemoryBound(to: UInt8.self)) }
                return pixels
            }
            guard let pixels else { return }
            Task.detached(priority: .userInitiated) {
                let url = Self.screenshotURL(game: game)
                let saved = Self.png(pixels, crop: crop).map { (try? $0.write(to: url, options: .withoutOverwriting)) != nil } ?? false
                await MainActor.run {
                    self.showStatus(saved ? "Screenshot saved" : "Couldn't save the screenshot")
                }
            }
        }
    }

    /// Where macOS saves screenshots (the Desktop unless changed), with a
    /// name like "Super Mario Bros. 2026-12-22 at 01.02.03.png".
    private nonisolated static func screenshotURL(game: String) -> URL {
        let fm = FileManager.default
        var folder = fm.urls(for: .desktopDirectory, in: .userDomainMask)[0]
        if let path = UserDefaults(suiteName: "com.apple.screencapture")?.string(forKey: "location") {
            let custom = URL(fileURLWithPath: (path as NSString).expandingTildeInPath, isDirectory: true)
            var isDirectory: ObjCBool = false
            if fm.fileExists(atPath: custom.path, isDirectory: &isDirectory), isDirectory.boolValue {
                folder = custom
            }
        }
        let format = DateFormatter()
        format.dateFormat = "yyyy-MM-dd 'at' HH.mm.ss"
        let base = "\(game) \(format.string(from: Date()))"
        var url = folder.appending(path: base + ".png")
        var n = 2
        while fm.fileExists(atPath: url.path) {
            url = folder.appending(path: "\(base) (\(n)).png")
            n += 1
        }
        return url
    }

    /// The 256x240 RGBA frame as a PNG, scaled up 4x without smoothing.
    private nonisolated static func png(_ pixels: Data, crop: Bool) -> Data? {
        let width = Console.width, height = Console.height
        let rows = crop ? 8..<(height - 8) : 0..<height
        let scale = 4
        guard let provider = CGDataProvider(data: pixels as CFData),
              let frame = CGImage(
                width: width, height: height, bitsPerComponent: 8, bitsPerPixel: 32,
                bytesPerRow: width * 4, space: CGColorSpaceCreateDeviceRGB(),
                bitmapInfo: CGBitmapInfo(rawValue: CGImageAlphaInfo.noneSkipLast.rawValue),
                provider: provider, decode: nil, shouldInterpolate: false, intent: .defaultIntent),
              let picture = frame.cropping(to: CGRect(x: 0, y: rows.lowerBound, width: width, height: rows.count)),
              let context = CGContext(
                data: nil, width: width * scale, height: rows.count * scale, bitsPerComponent: 8,
                bytesPerRow: 0, space: CGColorSpace(name: CGColorSpace.sRGB)!,
                bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue)
        else { return nil }
        context.interpolationQuality = .none
        context.draw(picture, in: CGRect(x: 0, y: 0, width: width * scale, height: rows.count * scale))
        guard let image = context.makeImage() else { return nil }
        return NSBitmapImageRep(cgImage: image).representation(using: .png, properties: [:])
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
