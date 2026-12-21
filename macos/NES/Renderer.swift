import Metal
import QuartzCore

/// Draws the console's 256x240 frame into a CAMetalLayer's drawables,
/// scaled with sharp nearest-neighbour sampling and letterboxed to keep
/// its shape. Created on the main thread, then used only on the emulation
/// thread.
final class Renderer: @unchecked Sendable {
    let device: MTLDevice
    private let queue: MTLCommandQueue
    private let pipeline: MTLRenderPipelineState
    private let texture: MTLTexture
    let pixels: UnsafeMutablePointer<UInt8>

    /// Upscaling, effect, colorize and overscan; set on the emulation thread.
    var options = DisplayOptions()

    /// Matches FrameUniforms in Shaders.metal.
    private struct Uniforms {
        var top: Float
        var bottom: Float
        var effect: Int32
        var smoothing: Int32
        var colorize: Int32
    }

    static let pixelFormat = MTLPixelFormat.bgra8Unorm

    init?() {
        guard let device = MTLCreateSystemDefaultDevice(),
              let queue = device.makeCommandQueue(),
              let library = device.makeDefaultLibrary() else { return nil }

        let descriptor = MTLRenderPipelineDescriptor()
        descriptor.vertexFunction = library.makeFunction(name: "frameVertex")
        descriptor.fragmentFunction = library.makeFunction(name: "frameFragment")
        descriptor.colorAttachments[0].pixelFormat = Self.pixelFormat
        guard let pipeline = try? device.makeRenderPipelineState(descriptor: descriptor) else { return nil }

        let textureDescriptor = MTLTextureDescriptor.texture2DDescriptor(
            pixelFormat: .rgba8Unorm, width: Console.width, height: Console.height, mipmapped: false)
        textureDescriptor.usage = .shaderRead
        guard let texture = device.makeTexture(descriptor: textureDescriptor) else { return nil }

        self.device = device
        self.queue = queue
        self.pipeline = pipeline
        self.texture = texture
        let count = Console.width * Console.height * 4
        pixels = .allocate(capacity: count)
        pixels.initialize(repeating: 0, count: count)
    }

    /// Uploads `pixels` (filled by the caller) to the frame texture.
    func uploadFrame() {
        texture.replace(
            region: MTLRegionMake2D(0, 0, Console.width, Console.height),
            mipmapLevel: 0, withBytes: pixels, bytesPerRow: Console.width * 4)
    }

    /// Draws into `drawable` and presents it; black only, without a game.
    func draw(to drawable: CAMetalDrawable, showFrame: Bool) {
        let pass = MTLRenderPassDescriptor()
        pass.colorAttachments[0].texture = drawable.texture
        pass.colorAttachments[0].loadAction = .clear
        pass.colorAttachments[0].clearColor = MTLClearColor(red: 0, green: 0, blue: 0, alpha: 1)
        pass.colorAttachments[0].storeAction = .store
        guard let commands = queue.makeCommandBuffer(),
              let encoder = commands.makeRenderCommandEncoder(descriptor: pass) else { return }
        if showFrame {
            // hide the top and bottom 8 rows, as a TV's overscan did
            let first = options.cropOverscan ? 8 : 0
            let rows = Console.height - 2 * first
            let size = CGSize(width: drawable.texture.width, height: drawable.texture.height)
            encoder.setRenderPipelineState(pipeline)
            encoder.setViewport(fittedViewport(size: size, rows: rows))
            var uniforms = Uniforms(
                top: Float(first) / Float(Console.height),
                bottom: Float(first + rows) / Float(Console.height),
                effect: Int32(options.effect.rawValue),
                smoothing: Int32(options.upscaler.rawValue),
                colorize: options.colorize ? 1 : 0)
            encoder.setFragmentBytes(&uniforms, length: MemoryLayout<Uniforms>.stride, index: 0)
            encoder.setFragmentTexture(texture, index: 0)
            encoder.drawPrimitives(type: .triangleStrip, vertexStart: 0, vertexCount: 4)
        }
        encoder.endEncoding()
        commands.present(drawable)
        commands.commit()
    }

    /// The largest centered area with the picture's shape (square pixels).
    private func fittedViewport(size: CGSize, rows: Int) -> MTLViewport {
        let scale = min(size.width / Double(Console.width), size.height / Double(rows))
        let w = Double(Console.width) * scale
        let h = Double(rows) * scale
        return MTLViewport(originX: (size.width - w) / 2, originY: (size.height - h) / 2,
                           width: w, height: h, znear: 0, zfar: 1)
    }
}
