import Foundation

/// A running game: a thin wrapper around the Go core's C API (libnes).
///
/// Opening a ROM resumes it where it was last left; closing it saves its
/// state. Saves live in ~/.nes, shared with the GLFW version.
///
/// Not thread-safe: once handed to the EmulationLoop, it is used only on
/// the emulation thread.
final class Console: @unchecked Sendable {
    static let width = 256
    static let height = 240

    struct Buttons: OptionSet, Sendable {
        let rawValue: UInt8
        static let a = Buttons(rawValue: 1 << 0)
        static let b = Buttons(rawValue: 1 << 1)
        static let select = Buttons(rawValue: 1 << 2)
        static let start = Buttons(rawValue: 1 << 3)
        static let up = Buttons(rawValue: 1 << 4)
        static let down = Buttons(rawValue: 1 << 5)
        static let left = Buttons(rawValue: 1 << 6)
        static let right = Buttons(rawValue: 1 << 7)
    }

    struct OpenError: LocalizedError {
        let message: String
        var errorDescription: String? { message }
    }

    let url: URL
    private var handle: UInt

    init(url: URL) throws {
        var errbuf = [CChar](repeating: 0, count: 512)
        let h = url.path.withCString { path in
            nes_open(UnsafeMutablePointer(mutating: path), &errbuf, Int32(errbuf.count))
        }
        guard h != 0 else {
            let message = errbuf.withUnsafeBufferPointer { String(cString: $0.baseAddress!) }
            throw OpenError(message: message)
        }
        self.url = url
        self.handle = h
    }

    /// Saves the game's state, to resume it next time, and frees it.
    func close() {
        guard handle != 0 else { return }
        nes_close(handle)
        handle = 0
    }

    func reset() { nes_reset(handle) }

    func stepFrame() { nes_step_frame(handle) }

    /// Shows the picture this many frames ahead of the game (0: none).
    func setRunAhead(_ frames: Int) { nes_set_run_ahead(handle, Int32(frames)) }

    /// Whether at most 8 sprites are drawn on a scanline, as on the NES.
    func setSpriteLimit(_ on: Bool) { nes_set_sprite_limit(handle, on) }

    var frameCount: UInt64 { nes_frame_count(handle) }

    /// Copies the last finished frame, 256x240 RGBA, to `pixels`.
    func copyFrame(to pixels: UnsafeMutablePointer<UInt8>) {
        nes_copy_frame(handle, pixels)
    }

    func setButtons(_ buttons: Buttons, player: Int) {
        nes_set_buttons(handle, Int32(player), buttons.rawValue)
    }

    /// Sets the audio sample rate and resets the audio filters.
    func setSampleRate(_ rate: Double) { nes_set_sample_rate(handle, rate) }

    /// Nudges the sample rate without resetting the filters.
    func adjustSampleRate(_ rate: Double) { nes_adjust_sample_rate(handle, rate) }

    /// Moves samples produced so far into `buffer`; returns how many.
    func readAudio(into buffer: UnsafeMutableBufferPointer<Float>) -> Int {
        Int(nes_read_audio(handle, buffer.baseAddress, Int32(buffer.count)))
    }

    @discardableResult
    func save(slot: Int) -> Bool { nes_save_slot(handle, Int32(slot)) == 0 }

    @discardableResult
    func load(slot: Int) -> Bool { nes_load_slot(handle, Int32(slot)) == 0 }
}
