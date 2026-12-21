import Foundation

// Frame pacing, ported from ui/pacing.go.

/// The NTSC NES's frame rate: 341 x 262 PPU dots per frame, less the dot
/// skipped on every other frame, at 3 dots per CPU cycle.
let nesFrameRate = 1_789_773.0 * 3 / (341 * 262 - 0.5)

/// How close (relative) the display's refresh rate, or a whole fraction of
/// it, must be to the NES frame rate for emulation to follow the display.
private let lockTolerance = 0.01

/// Bounds the catch-up after a stall; beyond it the schedule restarts.
private let maxFramesPerUpdate = 4

/// Returns the time between NES frames on a display with the given refresh
/// rate, and the resulting emulation speed relative to a real NES. Near a
/// multiple of the NES rate (60, 120 Hz) the emulation runs one frame per
/// that many refreshes so frames don't drift against the display.
func frameTime(forRefresh refresh: Double) -> (frameTime: Double, speed: Double) {
    if refresh > 0 {
        for k in 1...4 {
            if abs(refresh / Double(k) - nesFrameRate) / nesFrameRate < lockTolerance {
                let frameTime = Double(k) / refresh
                return (frameTime, (1 / nesFrameRate) / frameTime)
            }
        }
    }
    return (1 / nesFrameRate, 1)
}

/// Schedules NES frames on a fixed timeline: frame i is due at
/// start + i * frameTime, so timer jitter does not accumulate.
struct FramePacer {
    private var started = false
    private var start = 0.0
    private var frameTime = 0.0
    private var count = 0

    /// Returns how many frames are due at time t (seconds).
    mutating func frames(at t: Double, frameTime: Double) -> Int {
        if !started || frameTime != self.frameTime || t < start {
            restart(at: t, frameTime: frameTime)
        }
        let due = Int((t - start) / frameTime) + 1
        var n = max(due - count, 0)
        if n > maxFramesPerUpdate {
            // fell behind (or resumed after a pause): start a new timeline
            restart(at: t, frameTime: frameTime)
            n = 1
        }
        count += n
        if n == 1 {
            // Keep ticks in the middle of their frame's slot: a tick close
            // to a slot boundary runs 0 or 2 frames on the slightest jitter,
            // which shows as stutter. Drift between the display and the
            // timeline moves ticks slowly, so a gentle nudge suffices.
            let position = (t - start) / frameTime - Double(count - 1) // 0..1 in the slot
            start += (position - 0.5) * frameTime * 0.05
        }
        return n
    }

    /// Starts a timeline whose first slot is centered on t.
    mutating func restart(at t: Double, frameTime: Double) {
        (started, start, self.frameTime, count) = (true, t - frameTime / 2, frameTime, 0)
    }
}

/// Finds the display's refresh rate from the times frames are presented
/// at. Those fall exactly on refreshes, so the shortest interval between
/// them, over the last couple of seconds, is one refresh: missed refreshes
/// only make intervals longer. The rate changes only when it clearly does,
/// so the frame time it gives the pacer stays fixed.
struct RefreshEstimator {
    private var intervals = [Double](repeating: .infinity, count: 128)
    private var next = 0
    private var last = 0.0
    private(set) var rate = 60.0

    mutating func update(presentationTime t: Double) -> Double {
        let dt = t - last
        last = t
        guard dt > 0.002 && dt < 0.1 else { return rate } // first call, stalls
        intervals[next] = dt
        next = (next + 1) % intervals.count
        let shortest = intervals.min() ?? dt
        let measured = 1 / shortest
        if abs(measured - rate) / rate > 0.01 {
            rate = measured
        }
        return rate
    }
}
