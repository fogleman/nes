#include <metal_stdlib>
using namespace metal;

// The frame is drawn as one quad over the viewport, post-processed as in
// the GLFW version (ui/shader.go): an optional colorize pass blends similar
// neighbouring colours into in-between shades, then an effect (scanlines,
// CRT, LCD) is applied. The upscaler picks nearest or linear sampling.

struct FrameUniforms {
    float top;      // first and last shown row, as texture y coordinates
    float bottom;
    int effect;     // 0 none, 1 scanlines, 2 CRT, 3 LCD
    int smoothing;  // 0 sharp, 1 smooth
    int colorize;
};

struct VertexOut {
    float4 position [[position]];
    float2 q;       // position on the quad, 0..1, y down
};

vertex VertexOut frameVertex(uint vid [[vertex_id]]) {
    float2 corner = float2(vid & 1, vid >> 1); // (0,0) (1,0) (0,1) (1,1)
    VertexOut out;
    out.position = float4(corner.x * 2 - 1, 1 - corner.y * 2, 0, 1);
    out.q = corner;
    return out;
}

constant float2 srcSize = float2(256, 240);
constexpr sampler nearestSampler(filter::nearest, address::clamp_to_edge);
constexpr sampler linearSampler(filter::linear, address::clamp_to_edge);

// colour of the texel at integer texel coordinate p
static float3 texel(texture2d<float> tex, float2 p) {
    p = clamp(p, float2(0), srcSize - 1);
    return tex.sample(nearestSampler, (p + 0.5) / srcSize).rgb;
}

// Edge-preserving smoothing: average a 4x4 neighbourhood, weighting each
// texel by its distance and by how similar its colour is to the nearest
// texel. Similar colours (gradients, dither) blend into new shades;
// strongly different colours (outlines, edges) stay apart.
static float3 colorized(texture2d<float> tex, float2 t, int smoothing) {
    float2 pos = smoothing == 0 ? floor(t) : t - 0.5;
    float3 center = texel(tex, floor(t));
    float2 base = floor(pos);
    float3 sum = 0;
    float wsum = 0;
    for (int j = -1; j <= 2; j++) {
        for (int i = -1; i <= 2; i++) {
            float2 p = base + float2(i, j);
            float3 c = texel(tex, p);
            float2 d = p - pos;
            float3 dc = c - center;
            float w = exp(-dot(d, d)) * exp(-dot(dc, dc) / 0.04);
            sum += c * w;
            wsum += w;
        }
    }
    float3 col = sum / wsum;
    // a little extra vibrance
    float luma = dot(col, float3(0.299, 0.587, 0.114));
    return clamp(mix(float3(luma), col, 1.15), 0.0, 1.0);
}

fragment float4 frameFragment(VertexOut in [[stage_in]],
                              texture2d<float> tex [[texture(0)]],
                              constant FrameUniforms &u [[buffer(0)]]) {
    float2 q = in.q;
    if (u.effect == 2) {
        // CRT: curve the screen
        float2 cc = q * 2 - 1;
        float2 bend = abs(cc.yx) / float2(5, 4);
        cc = cc + cc * bend * bend;
        q = cc * 0.5 + 0.5;
        if (q.x < 0 || q.x > 1 || q.y < 0 || q.y > 1) {
            return float4(0, 0, 0, 1);
        }
    }
    float2 coord = float2(q.x, u.top + q.y * (u.bottom - u.top));

    float3 col;
    if (u.colorize == 1) {
        col = colorized(tex, coord * srcSize, u.smoothing);
    } else if (u.smoothing == 1) {
        col = tex.sample(linearSampler, coord).rgb;
    } else {
        col = tex.sample(nearestSampler, coord).rgb;
    }

    if (u.effect == 1) {
        // scanlines: darken the gap between source rows
        float f = fract(coord.y * srcSize.y);
        col *= 0.6 + 0.4 * sin(f * M_PI_F);
        col *= 1.15;
    } else if (u.effect == 2) {
        float f = fract(coord.y * srcSize.y);
        col *= 0.65 + 0.35 * sin(f * M_PI_F);
        // aperture grille: tint every third screen column
        float m = fmod(floor(in.position.x), 3.0);
        float3 mask = m < 1 ? float3(1, 0.8, 0.8) : (m < 2 ? float3(0.8, 1, 0.8) : float3(0.8, 0.8, 1));
        col *= mask;
        // vignette
        float v = 16 * q.x * q.y * (1 - q.x) * (1 - q.y);
        col *= pow(v, 0.2) * 1.3;
    } else if (u.effect == 3) {
        // LCD: thin dark grid between pixels
        float2 f = fract(coord * srcSize);
        float g = smoothstep(0.0, 0.12, f.x) * smoothstep(0.0, 0.12, f.y);
        col *= mix(0.55, 1.05, g);
    }
    return float4(clamp(col, 0.0, 1.0), 1);
}
