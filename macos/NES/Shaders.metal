#include <metal_stdlib>
using namespace metal;

struct VertexOut {
    float4 position [[position]];
    float2 uv;
};

// Draws the frame over the whole viewport as a triangle strip of 4 vertices;
// the renderer sets the viewport to the area the picture fills.
vertex VertexOut frameVertex(uint vid [[vertex_id]],
                             constant float2 &rows [[buffer(0)]]) {
    float2 corner = float2(vid & 1, vid >> 1); // (0,0) (1,0) (0,1) (1,1)
    VertexOut out;
    out.position = float4(corner.x * 2 - 1, 1 - corner.y * 2, 0, 1);
    // rows: first and last visible row, as fractions of the frame height
    out.uv = float2(corner.x, mix(rows.x, rows.y, corner.y));
    return out;
}

fragment float4 frameFragment(VertexOut in [[stage_in]],
                              texture2d<float> frame [[texture(0)]]) {
    constexpr sampler nearest(filter::nearest, address::clamp_to_edge);
    return frame.sample(nearest, in.uv);
}
