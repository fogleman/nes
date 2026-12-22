import Foundation
import QuartzCore
import Synchronization

/// Runs the console on its own high-priority thread, one step per display
/// refresh, driven by a CAMetalDisplayLink that also hands over the
/// drawable to show the frame in. The main thread only handles input and
/// menus, so its work never delays a frame.
///
/// Everything named `on…` or reached through `perform` runs on the
/// emulation thread; that is the only thread that touches the console and
/// renderer.
final class EmulationLoop: NSObject, CAMetalDisplayLinkDelegate, @unchecked Sendable {
    /// Buttons held, as set by the main thread: bits 0-7 player 1, 8-15
    /// player 2 (Console.Buttons), 16-17 player 1 turbo A/B, 18-19 player 2.
    let input = Atomic<UInt32>(0)
    /// Buttons held on game controllers, in the same layout; combined
    /// with the keyboard's.
    let padInput = Atomic<UInt32>(0)
    /// Set by shutdown; the thread is gone, and requests are ignored.
    private let isShutDown = Atomic<Bool>(false)

    private var runLoop: CFRunLoop!
    private let thread: Thread
    private let state = ThreadState()
    private let renderer: Renderer

    // emulation thread state
    private var link: CAMetalDisplayLink?
    private var console: Console?
    private var paused = false
    private var pacer = FramePacer()
    private var refresh = RefreshEstimator()
    private var audioRing: SampleRing?
    private var audioRate = 48000.0
    private let audioScratch = UnsafeMutableBufferPointer<Float>.allocate(capacity: 4096)
    private var stats = TickStats()

    init?(renderer: Renderer?) {
        guard let renderer else { return nil }
        self.renderer = renderer
        let started = DispatchSemaphore(value: 0)
        let state = self.state
        thread = Thread {
            state.runLoop = CFRunLoopGetCurrent()
            started.signal()
            // a port keeps the run loop running while there is nothing else
            RunLoop.current.add(Port(), forMode: .default)
            while !state.stopped {
                RunLoop.current.run(mode: .default, before: .distantFuture)
            }
        }
        thread.name = "NES emulation"
        thread.qualityOfService = .userInteractive
        thread.start()
        started.wait()
        runLoop = state.runLoop
        super.init()
    }

    deinit {
        audioScratch.deallocate()
    }

    /// Set up by, then only used on, the emulation thread.
    private final class ThreadState: @unchecked Sendable {
        var runLoop: CFRunLoop?
        var stopped = false
    }

    /// Saves and closes the game and ends the thread; the loop can't be
    /// used afterwards. Waits until done; calling it again does nothing.
    func shutdown() {
        let done = DispatchSemaphore(value: 0)
        guard !isShutDown.exchange(true, ordering: .acquiringAndReleasing) else { return }
        CFRunLoopPerformBlock(runLoop, CFRunLoopMode.defaultMode.rawValue) { [self] in
            let loop = self
            loop.link?.invalidate()
            loop.link = nil
            loop.onReplaceConsole(nil)
            loop.state.stopped = true
            CFRunLoopStop(CFRunLoopGetCurrent())
            done.signal()
        }
        CFRunLoopWakeUp(runLoop)
        done.wait()
    }

    // MARK: Commands from the main thread

    /// Runs `work` on the emulation thread, between frames; ignored once
    /// the loop is shut down.
    func perform(_ work: @escaping @Sendable (EmulationLoop) -> Void) {
        guard !isShutDown.load(ordering: .acquiring) else { return }
        CFRunLoopPerformBlock(runLoop, CFRunLoopMode.defaultMode.rawValue) { [self] in work(self) }
        CFRunLoopWakeUp(runLoop)
    }

    /// Runs `work` on the emulation thread and waits for it.
    func performAndWait(_ work: @escaping @Sendable (EmulationLoop) -> Void) {
        guard !isShutDown.load(ordering: .acquiring) else { return }
        let done = DispatchSemaphore(value: 0)
        perform { loop in
            work(loop)
            done.signal()
        }
        done.wait()
    }

    /// Starts showing frames in `layer` (called once its view is on screen).
    func attach(_ layer: CAMetalLayer) {
        nonisolated(unsafe) let layer = layer
        perform { loop in
            loop.link?.invalidate()
            let link = CAMetalDisplayLink(metalLayer: layer)
            // the NES makes ~60 frames a second: one per refresh at 60 Hz
            link.preferredFrameRateRange = CAFrameRateRange(minimum: 60, maximum: 60, preferred: 60)
            // Draw each frame one refresh before it is shown, not the default
            // three: that saved 33 ms between a button press and the screen.
            // A frame takes ~5 ms of the 16.7 available, so there's room.
            link.preferredFrameLatency = 1
            link.delegate = loop
            link.add(to: RunLoop.current, forMode: .default)
            loop.link = link
        }
    }

    // MARK: Emulation thread

    /// Swaps in a new game (nil: none), saving and closing the old one.
    func onReplaceConsole(_ next: Console?) {
        console?.close()
        console = next
        next?.setSampleRate(audioRate)
        next?.setRunAhead(renderer.options.runAhead ? 1 : 0)
        next?.setSpriteLimit(!renderer.options.noSpriteLimit)
        paused = false
        audioRing?.removeAll()
    }

    func onSetPaused(_ paused: Bool) { self.paused = paused }

    func onSetDisplay(_ options: DisplayOptions) {
        renderer.options = options
        console?.setRunAhead(options.runAhead ? 1 : 0)
        console?.setSpriteLimit(!options.noSpriteLimit)
    }

    func onSetAudio(ring: SampleRing, sampleRate: Double) {
        audioRing = ring
        audioRate = sampleRate
        console?.setSampleRate(sampleRate)
    }

    /// Runs `work` with the console, if a game is loaded.
    func onConsole<T>(_ work: (Console) -> T) -> T? {
        console.map(work)
    }

    func metalDisplayLink(_ link: CAMetalDisplayLink, needsUpdate update: CAMetalDisplayLink.Update) {
        let t0 = CACurrentMediaTime()
        var stepped = 0, t1 = t0
        let presentAt = update.targetPresentationTimestamp
        let rate = refresh.update(presentationTime: presentAt)
        if let console {
            let (frameTime, speed) = NES.frameTime(forRefresh: rate)
            if paused {
                pacer.restart(at: presentAt, frameTime: frameTime)
            } else {
                let n = pacer.frames(at: presentAt, frameTime: frameTime)
                if n > 0 {
                    setButtons(console)
                    for _ in 0..<n {
                        console.stepFrame()
                    }
                    stepped = n
                    console.copyFrame(to: renderer.pixels)
                    renderer.uploadFrame()
                }
                if let ring = audioRing {
                    while case let count = console.readAudio(into: audioScratch), count > 0 {
                        ring.push(UnsafeBufferPointer(rebasing: audioScratch[..<count]))
                    }
                    // A burst after a stall (e.g. while a game loads) would
                    // delay sound for many seconds at the gentle rate
                    // correction; skip it instead.
                    if Double(ring.count) > 3 * AudioMixer.target {
                        ring.dropOldest(keeping: Int(AudioMixer.target))
                    }
                    console.adjustSampleRate(AudioMixer.correctedRate(
                        sampleRate: audioRate, speed: speed, queued: ring.count))
                }
            }
        }
        t1 = CACurrentMediaTime()
        renderer.draw(to: update.drawable, showFrame: console != nil)
        stats.record(game: console?.url.deletingPathExtension().lastPathComponent ?? "-", start: t0, stepped: stepped, step: t1 - t0,
                     draw: CACurrentMediaTime() - t1, refresh: rate,
                     queued: audioRing?.count ?? 0, ahead: presentAt - t0)
    }

    private func setButtons(_ console: Console) {
        let bits = input.load(ordering: .relaxed) | padInput.load(ordering: .relaxed)
        let turboOn = console.frameCount % 6 < 3
        for player in 0..<2 {
            var buttons = Console.Buttons(rawValue: UInt8(truncatingIfNeeded: bits >> (8 * player)))
            let turbo = bits >> (16 + 2 * player)
            if turboOn && turbo & 1 != 0 { buttons.insert(.a) }
            if turboOn && turbo & 2 != 0 { buttons.insert(.b) }
            console.setButtons(buttons, player: player)
        }
    }
}

/// Per-second timing report, written to stderr when NES_TIMING is set.
private struct TickStats {
    static let enabled = ProcessInfo.processInfo.environment["NES_TIMING"] != nil
    var since = 0.0, last = 0.0, maxGap = 0.0
    var ticks = 0, frames = 0, perTick = [0, 0, 0]
    var step = 0.0, draw = 0.0, maxStep = 0.0, ahead = 0.0

    mutating func record(game: String, start: Double, stepped: Int, step: Double, draw: Double,
                         refresh: Double, queued: Int, ahead: Double) {
        guard Self.enabled else { return }
        if last > 0 { maxGap = max(maxGap, start - last) }
        last = start
        if since == 0 { since = start }
        ticks += 1
        frames += stepped
        perTick[min(stepped, 2)] += 1
        self.step += step
        self.draw += draw
        maxStep = max(maxStep, step)
        self.ahead += ahead
        guard start - since >= 1 else { return }
        let ms = { (v: Double) in String(format: "%.2f", v * 1000) }
        let line = "[\(game)] ticks/s \(ticks) frames/s \(frames) by-frames 0:\(perTick[0]) 1:\(perTick[1]) 2+:\(perTick[2])"
            + " maxgap \(ms(maxGap))ms step \(ms(self.step / Double(ticks)))ms maxstep \(ms(maxStep))ms"
            + " draw \(ms(self.draw / Double(ticks)))ms refresh \(String(format: "%.2f", refresh)) queued \(queued) ahead \(ms(self.ahead / Double(ticks)))ms\n"
        FileHandle.standardError.write(line.data(using: .utf8)!)
        self = TickStats()
    }
}
