import AVFoundation
import Synchronization

/// A single-producer, single-consumer queue of samples. The emulation
/// thread pushes; the audio render thread pops, without locks or
/// allocation. Only the consumer moves `head`: the producer asks it to
/// drop samples through `drop`.
final class SampleRing: @unchecked Sendable {
    private let storage: UnsafeMutablePointer<Float>
    private let capacity: Int
    private let head = Atomic<Int>(0) // next sample to read (consumer)
    private let tail = Atomic<Int>(0) // next slot to write (producer)
    private let drop = Atomic<Int>(0) // samples the consumer should skip

    init(capacity: Int) {
        self.capacity = capacity
        storage = .allocate(capacity: capacity)
        storage.initialize(repeating: 0, count: capacity)
    }

    deinit { storage.deallocate() }

    var count: Int {
        tail.load(ordering: .acquiring) - head.load(ordering: .acquiring)
    }

    /// Pushes as many samples as fit; drops the rest.
    func push(_ samples: UnsafeBufferPointer<Float>) {
        let t = tail.load(ordering: .relaxed)
        let free = capacity - (t - head.load(ordering: .acquiring))
        let n = min(free, samples.count)
        for i in 0..<n {
            storage[(t + i) % capacity] = samples[i]
        }
        tail.store(t + n, ordering: .releasing)
    }

    /// Fills `out`, padding with silence when the queue runs dry.
    func pop(into out: UnsafeMutableBufferPointer<Float>) {
        let available = tail.load(ordering: .acquiring) - head.load(ordering: .relaxed)
        let h = head.load(ordering: .relaxed) + min(drop.exchange(0, ordering: .relaxed), available)
        let n = min(tail.load(ordering: .acquiring) - h, out.count)
        for i in 0..<n {
            out[i] = storage[(h + i) % capacity]
        }
        for i in n..<out.count {
            out[i] = 0
        }
        head.store(h + n, ordering: .releasing)
    }

    /// Asks the consumer to skip the oldest samples, leaving `keeping`.
    func dropOldest(keeping: Int) {
        drop.store(max(count - keeping, 0), ordering: .relaxed)
    }

    func removeAll() {
        dropOldest(keeping: 0)
    }
}

/// One game's sound: its sample queue and its input to the mixer.
@MainActor
final class AudioChannel {
    let ring: SampleRing
    let sampleRate: Double
    fileprivate let node: AVAudioSourceNode

    fileprivate init(node: AVAudioSourceNode, ring: SampleRing, sampleRate: Double) {
        self.node = node
        self.ring = ring
        self.sampleRate = sampleRate
    }

    /// Whether this game is heard; silent channels keep draining their queue.
    var isAudible: Bool {
        get { node.volume > 0 }
        set { node.volume = newValue ? 1 : 0 }
    }
}

/// Mixes the games' mono output to the default output device. One engine
/// serves every window; each game plays through its own AudioChannel.
@MainActor
final class AudioMixer {
    static let shared = AudioMixer()

    private let engine = AVAudioEngine()
    private let sampleRate: Double

    private init() {
        let hardwareRate = engine.outputNode.outputFormat(forBus: 0).sampleRate
        sampleRate = hardwareRate > 0 ? hardwareRate : 48000
    }

    /// Output volume for every game, 0 to 1.
    var volume: Float {
        get { engine.mainMixerNode.outputVolume }
        set { engine.mainMixerNode.outputVolume = newValue }
    }

    /// Adds a channel to the mix, starting the engine if needed.
    func makeChannel() -> AudioChannel? {
        guard let format = AVAudioFormat(standardFormatWithSampleRate: sampleRate, channels: 1) else {
            return nil
        }
        let ring = SampleRing(capacity: 16384)
        let node = Self.makeSource(format: format, ring: ring)
        engine.attach(node)
        engine.connect(node, to: engine.mainMixerNode, format: format)
        if !engine.isRunning {
            do {
                try engine.start()
            } catch {
                NSLog("audio: \(error)")
            }
        }
        return AudioChannel(node: node, ring: ring, sampleRate: sampleRate)
    }

    /// Removes a channel from the mix; stops the engine when none are left.
    func remove(_ channel: AudioChannel) {
        engine.disconnectNodeOutput(channel.node)
        engine.detach(channel.node)
        if engine.attachedNodes.allSatisfy({ !($0 is AVAudioSourceNode) }) {
            engine.stop()
        }
    }

    /// Built outside the main actor: the render block runs on the audio
    /// thread and must not inherit main-actor isolation.
    private nonisolated static func makeSource(format: AVAudioFormat, ring: SampleRing) -> AVAudioSourceNode {
        AVAudioSourceNode(format: format) { _, _, frameCount, audioBufferList in
            let buffers = UnsafeMutableAudioBufferListPointer(audioBufferList)
            for buffer in buffers {
                let samples = UnsafeMutableBufferPointer(
                    start: buffer.mData?.assumingMemoryBound(to: Float.self),
                    count: Int(frameCount))
                ring.pop(into: samples)
            }
            return noErr
        }
    }

    /// How many samples a queue should hold, about 21 ms at 48 kHz:
    /// enough to ride out a late frame, little enough to stay in sync.
    nonisolated static let target = 1024.0
    /// Bound on the rate correction; 0.5% is not heard as a pitch change.
    private nonisolated static let maxCorrection = 0.005

    /// The sample rate the core should produce, per emulated second, so that
    /// at the given emulation speed the queue settles at `target`.
    nonisolated static func correctedRate(sampleRate: Double, speed: Double, queued: Int) -> Double {
        let e = min(max((target - Double(queued)) / target, -1), 1)
        return sampleRate / speed * (1 + e * maxCorrection)
    }
}
