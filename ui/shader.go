package ui

import (
	"fmt"
	"strings"

	"github.com/go-gl/gl/v2.1/gl"
	"github.com/go-gl/glfw/v3.3/glfw"
)

// The game screen is drawn as one textured quad. This shader program
// post-processes it: an optional colorize pass blends similar neighbouring
// colours into in-between shades, then an effect (scanlines, CRT, LCD) is
// applied. The upscaler is the texture's filter mode (nearest or linear).

const vertexShaderSource = `
#version 120
varying vec2 uv;
void main() {
	uv = gl_MultiTexCoord0.xy;
	gl_Position = gl_Vertex;
}
` + "\x00"

const fragmentShaderSource = `
#version 120
uniform sampler2D tex;
uniform vec2 srcSize;
uniform int effect;
uniform int smoothing;
uniform int colorize;
// the shown part of the texture, as texture y coordinates
uniform float top;
uniform float bottom;
varying vec2 uv;

const float PI = 3.14159265;

// colour of the texel at integer texel coordinate p
vec3 texel(vec2 p) {
	p = clamp(p, vec2(0.0), srcSize - 1.0);
	return texture2D(tex, (p + 0.5) / srcSize).rgb;
}

// Edge-preserving smoothing: average a 4x4 neighbourhood, weighting each
// texel by its distance and by how similar its colour is to the nearest
// texel. Similar colours (gradients, dither patterns) blend into new
// shades; strongly different colours (outlines, edges) stay apart.
vec3 colorized(vec2 t) {
	vec2 pos = t - 0.5;
	if (smoothing == 0) {
		pos = floor(t);
	}
	vec3 center = texel(floor(t));
	vec2 base = floor(pos);
	vec3 sum = vec3(0.0);
	float wsum = 0.0;
	for (int j = -1; j <= 2; j++) {
		for (int i = -1; i <= 2; i++) {
			vec2 p = base + vec2(float(i), float(j));
			vec3 c = texel(p);
			vec2 d = p - pos;
			vec3 dc = c - center;
			float w = exp(-dot(d, d) / 1.0) * exp(-dot(dc, dc) / 0.04);
			sum += c * w;
			wsum += w;
		}
	}
	vec3 col = sum / wsum;
	// a little extra vibrance
	float luma = dot(col, vec3(0.299, 0.587, 0.114));
	return clamp(mix(vec3(luma), col, 1.15), 0.0, 1.0);
}

vec3 sampleColor(vec2 coord) {
	if (colorize == 1) {
		return colorized(coord * srcSize);
	}
	return texture2D(tex, coord).rgb;
}

// texCoord maps a position on the screen quad (0..1) to the texture
vec2 texCoord(vec2 q) {
	return vec2(q.x, top + q.y * (bottom - top));
}

void main() {
	// q is the position on the screen quad, coord the texture coordinate
	vec2 q = vec2(uv.x, (uv.y - top) / (bottom - top));
	vec2 coord = uv;
	vec3 col;

	if (effect == 2) {
		// CRT: curve the screen
		vec2 cc = q * 2.0 - 1.0;
		vec2 bend = abs(cc.yx) / vec2(5.0, 4.0);
		cc = cc + cc * bend * bend;
		q = cc * 0.5 + 0.5;
		if (q.x < 0.0 || q.x > 1.0 || q.y < 0.0 || q.y > 1.0) {
			gl_FragColor = vec4(0.0, 0.0, 0.0, 1.0);
			return;
		}
		coord = texCoord(q);
	}

	col = sampleColor(coord);

	if (effect == 1) {
		// scanlines: darken the gap between source rows
		float f = fract(coord.y * srcSize.y);
		col *= 0.6 + 0.4 * sin(f * PI);
		col *= 1.15;
	} else if (effect == 2) {
		float f = fract(coord.y * srcSize.y);
		col *= 0.65 + 0.35 * sin(f * PI);
		// aperture grille: tint every third screen column
		float m = mod(floor(gl_FragCoord.x), 3.0);
		vec3 mask = m < 1.0 ? vec3(1.0, 0.8, 0.8) : (m < 2.0 ? vec3(0.8, 1.0, 0.8) : vec3(0.8, 0.8, 1.0));
		col *= mask;
		// vignette
		float v = 16.0 * q.x * q.y * (1.0 - q.x) * (1.0 - q.y);
		col *= pow(v, 0.2) * 1.3;
	} else if (effect == 3) {
		// LCD: thin dark grid between pixels
		vec2 f = fract(coord * srcSize);
		float g = smoothstep(0.0, 0.12, f.x) * smoothstep(0.0, 0.12, f.y);
		col *= mix(0.55, 1.05, g);
	}

	gl_FragColor = vec4(clamp(col, 0.0, 1.0), 1.0);
}
` + "\x00"

// Renderer draws the game texture through the post-processing shader.
type Renderer struct {
	program   uint32
	srcSize   int32
	effect    int32
	smoothing int32
	colorize  int32
	top       int32
	bottom    int32
	tex       int32
}

func NewRenderer() (*Renderer, error) {
	vs, err := compileShader(vertexShaderSource, gl.VERTEX_SHADER)
	if err != nil {
		return nil, err
	}
	fs, err := compileShader(fragmentShaderSource, gl.FRAGMENT_SHADER)
	if err != nil {
		return nil, err
	}
	program := gl.CreateProgram()
	gl.AttachShader(program, vs)
	gl.AttachShader(program, fs)
	gl.LinkProgram(program)
	gl.DeleteShader(vs)
	gl.DeleteShader(fs)
	var status int32
	gl.GetProgramiv(program, gl.LINK_STATUS, &status)
	if status == gl.FALSE {
		var n int32
		gl.GetProgramiv(program, gl.INFO_LOG_LENGTH, &n)
		log := strings.Repeat("\x00", int(n+1))
		gl.GetProgramInfoLog(program, n, nil, gl.Str(log))
		return nil, fmt.Errorf("link shader program: %s", log)
	}
	r := &Renderer{program: program}
	r.srcSize = gl.GetUniformLocation(program, gl.Str("srcSize\x00"))
	r.effect = gl.GetUniformLocation(program, gl.Str("effect\x00"))
	r.smoothing = gl.GetUniformLocation(program, gl.Str("smoothing\x00"))
	r.colorize = gl.GetUniformLocation(program, gl.Str("colorize\x00"))
	r.top = gl.GetUniformLocation(program, gl.Str("top\x00"))
	r.bottom = gl.GetUniformLocation(program, gl.Str("bottom\x00"))
	r.tex = gl.GetUniformLocation(program, gl.Str("tex\x00"))
	return r, nil
}

func compileShader(source string, kind uint32) (uint32, error) {
	shader := gl.CreateShader(kind)
	csrc, free := gl.Strs(source)
	gl.ShaderSource(shader, 1, csrc, nil)
	free()
	gl.CompileShader(shader)
	var status int32
	gl.GetShaderiv(shader, gl.COMPILE_STATUS, &status)
	if status == gl.FALSE {
		var n int32
		gl.GetShaderiv(shader, gl.INFO_LOG_LENGTH, &n)
		log := strings.Repeat("\x00", int(n+1))
		gl.GetShaderInfoLog(shader, n, nil, gl.Str(log))
		gl.DeleteShader(shader)
		return 0, fmt.Errorf("compile shader: %s", log)
	}
	return shader, nil
}

// Draw renders the currently bound game texture with the given settings.
// A nil Renderer (shader unavailable) falls back to plain drawing.
func (r *Renderer) Draw(window *glfw.Window, s *Settings) {
	filter := int32(gl.NEAREST)
	if s.Upscaler == UpscalerSmooth {
		filter = gl.LINEAR
	}
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, filter)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, filter)
	if r != nil {
		gl.UseProgram(r.program)
		gl.Uniform1i(r.tex, 0)
		gl.Uniform2f(r.srcSize, 256, 240)
		gl.Uniform1i(r.effect, int32(s.Effect))
		gl.Uniform1i(r.smoothing, int32(s.Upscaler))
		colorize := int32(0)
		if s.Colorize {
			colorize = 1
		}
		gl.Uniform1i(r.colorize, colorize)
		first, rows := visibleRows(s)
		gl.Uniform1f(r.top, float32(first)/240)
		gl.Uniform1f(r.bottom, float32(first+rows)/240)
	}
	drawBuffer(window, s)
	if r != nil {
		gl.UseProgram(0)
	}
}
