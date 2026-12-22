import AppKit
import CryptoKit
import Observation

/// Thumbnails for the library, one per ROM, kept in ~/.nes/thumbnail as
/// <md5 of the ROM>.png, the cache the GLFW version uses too. A missing one
/// is downloaded from the GLFW version's thumbnail site; if that has none,
/// the ROM is run without sound until its title screen shows, and that
/// frame is saved instead. To get a new one, delete the file.
@MainActor
@Observable
final class ThumbnailStore {
    static let shared = ThumbnailStore()

    /// Loaded thumbnails by ROM URL; nil while loading or when none could
    /// be made.
    private(set) var images: [URL: NSImage] = [:]

    @ObservationIgnored private var requested = Set<URL>()
    @ObservationIgnored private let queue: OperationQueue = {
        let queue = OperationQueue()
        queue.maxConcurrentOperationCount = 4
        queue.qualityOfService = .utility
        return queue
    }()

    /// The thumbnail for a ROM, starting to load it if needed.
    func image(for rom: URL) -> NSImage? {
        if let image = images[rom] {
            return image
        }
        if requested.insert(rom).inserted {
            queue.addOperation {
                let image = Self.load(rom)
                Task { @MainActor in
                    if let image { self.images[rom] = image }
                }
            }
        }
        return nil
    }

    /// Forgets loaded thumbnails, so a rescan picks up new ones.
    func reset() {
        images.removeAll()
        requested.removeAll()
    }

    // MARK: Loading, on background threads

    private nonisolated static let cacheDirectory = FileManager.default.homeDirectoryForCurrentUser
        .appending(path: ".nes/thumbnail", directoryHint: .isDirectory)

    private nonisolated static func load(_ rom: URL) -> NSImage? {
        guard let data = try? Data(contentsOf: rom) else { return nil }
        let hash = Insecure.MD5.hash(data: data).map { String(format: "%02x", $0) }.joined()
        let cached = cacheDirectory.appending(path: "\(hash).png")
        // the GLFW version saved the site's error pages here too: only
        // real PNGs count
        if let png = try? Data(contentsOf: cached), isPNG(png), let image = NSImage(data: png) {
            return image
        }
        if let png = download(hash) ?? renderTitle(rom), let image = NSImage(data: png) {
            try? FileManager.default.createDirectory(at: cacheDirectory, withIntermediateDirectories: true)
            try? png.write(to: cached, options: .atomic)
            return image
        }
        return nil
    }

    private nonisolated static func isPNG(_ data: Data) -> Bool {
        data.starts(with: [0x89, 0x50, 0x4E, 0x47])
    }

    /// Fetches the GLFW version's thumbnail for a ROM, if the site has one.
    private nonisolated static func download(_ hash: String) -> Data? {
        guard let url = URL(string: "https://www.michaelfogleman.com/static/nes/\(hash).png") else { return nil }
        var request = URLRequest(url: url, timeoutInterval: 10)
        request.setValue("Go-NES for macOS", forHTTPHeaderField: "User-Agent")
        let done = DispatchSemaphore(value: 0)
        nonisolated(unsafe) var result: Data?
        URLSession.shared.dataTask(with: request) { data, response, _ in
            if let data, (response as? HTTPURLResponse)?.statusCode == 200, isPNG(data) {
                result = data
            }
            done.signal()
        }.resume()
        done.wait()
        return result
    }

    /// Runs the ROM until its title screen shows and returns that frame
    /// as a PNG.
    private nonisolated static func renderTitle(_ rom: URL) -> Data? {
        let count = Console.width * Console.height * 4
        var pixels = [UInt8](repeating: 0, count: count)
        let ok = rom.path.withCString { path in
            // from 2 s in, the first still picture; at most 20 s
            nes_render_title(UnsafeMutablePointer(mutating: path), 120, 1200, &pixels) == 0
        }
        guard ok,
              let provider = CGDataProvider(data: Data(pixels) as CFData),
              let image = CGImage(
                width: Console.width, height: Console.height, bitsPerComponent: 8, bitsPerPixel: 32,
                bytesPerRow: Console.width * 4, space: CGColorSpaceCreateDeviceRGB(),
                bitmapInfo: CGBitmapInfo(rawValue: CGImageAlphaInfo.noneSkipLast.rawValue),
                provider: provider, decode: nil, shouldInterpolate: false, intent: .defaultIntent)
        else { return nil }
        return NSBitmapImageRep(cgImage: image).representation(using: .png, properties: [:])
    }
}
