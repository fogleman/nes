package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"

	"github.com/fogleman/nes/nes"
	"github.com/go-gl/gl/v2.1/gl"
	"github.com/go-gl/glfw/v3.3/glfw"
)

// The menu is drawn into an image at twice the NES resolution: the font's
// glyphs are 16x16, so this gives 32 characters per line.
const (
	menuWidth  = 512
	menuHeight = 480
	glyph      = 16
	lineHeight = 24
)

type menuItem int

const (
	itemResume menuItem = iota
	itemUpscaler
	itemEffect
	itemColorize
	itemOverscan
	itemVolume
	itemSave
	itemLoad
	itemReset
	itemQuit
	numItems
)

// SystemMenu is the in-game menu shown over a paused game.
type SystemMenu struct {
	view     *GameView
	open     bool
	selected menuItem
	slot     int
	message  string
	texture  uint32
	image    *image.RGBA
	dirty    bool
	joyPrev  [2][8]bool
}

func NewSystemMenu(view *GameView) *SystemMenu {
	m := &SystemMenu{view: view, slot: 1}
	m.texture = createTexture()
	m.image = image.NewRGBA(image.Rect(0, 0, menuWidth, menuHeight))
	return m
}

func (m *SystemMenu) Open() {
	m.open = true
	m.selected = itemResume
	m.message = ""
	m.dirty = true
	m.joyPrev = [2][8]bool{readJoystick(glfw.Joystick1, false), readJoystick(glfw.Joystick2, false)}
}

func (m *SystemMenu) Close() {
	m.open = false
	m.view.suppressHeldButtons()
}

func (m *SystemMenu) settings() *Settings {
	return m.view.director.settings
}

func (m *SystemMenu) changed() {
	d := m.view.director
	d.audio.SetVolume(d.settings.Volume)
	d.settings.Save()
}

// onKey handles a keyboard key press or repeat while the menu is open.
// Only the arrow keys auto-repeat.
func (m *SystemMenu) onKey(key glfw.Key, repeat bool) {
	if repeat && key != glfw.KeyUp && key != glfw.KeyDown &&
		key != glfw.KeyLeft && key != glfw.KeyRight {
		return
	}
	switch key {
	case glfw.KeyUp:
		m.move(-1)
	case glfw.KeyDown:
		m.move(1)
	case glfw.KeyLeft:
		m.adjust(-1)
	case glfw.KeyRight:
		m.adjust(1)
	case glfw.KeyEnter, glfw.KeyKPEnter, glfw.KeyZ:
		m.activate()
	case glfw.KeyEscape, glfw.KeyX:
		m.Close()
	}
}

// pollJoysticks navigates the menu with a game controller: d-pad to move
// and change values, A or Start to choose, B to close.
func (m *SystemMenu) pollJoysticks() {
	for i, joy := range []glfw.Joystick{glfw.Joystick1, glfw.Joystick2} {
		now := readJoystick(joy, false)
		prev := m.joyPrev[i]
		m.joyPrev[i] = now
		pressed := func(b int) bool { return now[b] && !prev[b] }
		switch {
		case pressed(nes.ButtonUp):
			m.move(-1)
		case pressed(nes.ButtonDown):
			m.move(1)
		case pressed(nes.ButtonLeft):
			m.adjust(-1)
		case pressed(nes.ButtonRight):
			m.adjust(1)
		case pressed(nes.ButtonA), pressed(nes.ButtonStart):
			m.activate()
		case pressed(nes.ButtonB):
			m.Close()
		}
		if !m.open {
			return
		}
	}
}

func (m *SystemMenu) move(dir int) {
	m.selected = (m.selected + menuItem(dir) + numItems) % numItems
	m.message = ""
	m.dirty = true
}

func (m *SystemMenu) adjust(dir int) {
	s := m.settings()
	switch m.selected {
	case itemUpscaler:
		s.Upscaler = (s.Upscaler + dir + numUpscalers) % numUpscalers
	case itemEffect:
		s.Effect = (s.Effect + dir + numEffects) % numEffects
	case itemColorize:
		s.Colorize = !s.Colorize
	case itemOverscan:
		s.CropOverscan = !s.CropOverscan
	case itemVolume:
		s.Volume = min(max(s.Volume+float64(dir)*0.1, 0), 1)
	case itemSave, itemLoad:
		m.slot = (m.slot + dir + 10) % 10
		m.message = ""
		m.dirty = true
		return
	default:
		return
	}
	m.changed()
	m.dirty = true
}

func (m *SystemMenu) activate() {
	v := m.view
	switch m.selected {
	case itemResume:
		m.Close()
	case itemUpscaler, itemEffect, itemColorize, itemOverscan:
		m.adjust(1)
	case itemSave:
		v.save(m.slot)
		m.message = fmt.Sprintf("Saved to slot %d", m.slot)
		m.dirty = true
	case itemLoad:
		if _, err := os.Stat(savePath(v.hash, m.slot)); err != nil {
			m.message = fmt.Sprintf("Slot %d is empty", m.slot)
			m.dirty = true
			return
		}
		v.load(m.slot)
		m.Close()
	case itemReset:
		v.console.Reset()
		m.Close()
	case itemQuit:
		m.open = false
		v.director.ShowMenu()
	}
}

func (m *SystemMenu) label(item menuItem) (string, string) {
	s := m.settings()
	switch item {
	case itemResume:
		return "Resume", ""
	case itemUpscaler:
		return "Upscaler", upscalerNames[s.Upscaler]
	case itemEffect:
		return "Effect", effectNames[s.Effect]
	case itemColorize:
		if s.Colorize {
			return "Colorize", "On"
		}
		return "Colorize", "Off"
	case itemOverscan:
		if s.CropOverscan {
			return "Crop overscan", "On"
		}
		return "Crop overscan", "Off"
	case itemVolume:
		return "Volume", fmt.Sprintf("%d%%", int(s.Volume*100+0.5))
	case itemSave:
		return "Save state", fmt.Sprintf("Slot %d", m.slot)
	case itemLoad:
		return "Load state", fmt.Sprintf("Slot %d", m.slot)
	case itemReset:
		return "Reset game", ""
	case itemQuit:
		return "Quit to game list", ""
	}
	return "", ""
}

func (m *SystemMenu) render() {
	m.renderImage()
	gl.BindTexture(gl.TEXTURE_2D, m.texture)
	setTexture(m.image)
	gl.BindTexture(gl.TEXTURE_2D, 0)
	m.dirty = false
}

// renderImage draws the menu panel into m.image.
func (m *SystemMenu) renderImage() {
	im := m.image
	draw.Draw(im, im.Rect, image.Transparent, image.Point{}, draw.Src)

	const cols = 26 // characters per panel line
	panelW := cols*glyph + 2*glyph
	panelH := (int(numItems)+4)*lineHeight + 2*glyph
	px := (menuWidth - panelW) / 2
	py := (menuHeight - panelH) / 2
	panel := image.Rect(px, py, px+panelW, py+panelH)
	draw.Draw(im, panel, &image.Uniform{color.RGBA{0, 0, 0, 220}}, image.Point{}, draw.Over)
	border := color.RGBA{200, 200, 200, 255}
	for _, r := range []image.Rectangle{
		image.Rect(panel.Min.X, panel.Min.Y, panel.Max.X, panel.Min.Y+2),
		image.Rect(panel.Min.X, panel.Max.Y-2, panel.Max.X, panel.Max.Y),
		image.Rect(panel.Min.X, panel.Min.Y, panel.Min.X+2, panel.Max.Y),
		image.Rect(panel.Max.X-2, panel.Min.Y, panel.Max.X, panel.Max.Y),
	} {
		draw.Draw(im, r, &image.Uniform{border}, image.Point{}, draw.Src)
	}

	x := px + glyph
	y := py + glyph
	title := "PAUSED"
	DrawText(im, px+(panelW-len(title)*glyph)/2, y, title, color.White)
	y += 2 * lineHeight

	normal := color.RGBA{170, 170, 170, 255}
	highlight := color.RGBA{255, 220, 80, 255}
	for item := menuItem(0); item < numItems; item++ {
		name, value := m.label(item)
		c := normal
		if item == m.selected {
			c = highlight
			DrawText(im, x, y, ">", c)
		}
		DrawText(im, x+glyph, y, name, c)
		if value != "" {
			text := value
			if item == m.selected {
				text = "<" + value + ">"
			}
			DrawText(im, x+(cols-len(text))*glyph, y, text, c)
		}
		y += lineHeight
	}
	if m.message != "" {
		y += lineHeight / 2
		DrawText(im, px+(panelW-len(m.message)*glyph)/2, y, m.message, color.White)
	}
}

// Draw dims the game screen and draws the menu over it.
func (m *SystemMenu) Draw(window *glfw.Window) {
	if m.dirty {
		m.render()
	}
	_, rows := visibleRows(m.settings())
	x, y := screenExtents(window, rows)
	gl.Enable(gl.BLEND)
	// the menu image has premultiplied alpha
	gl.BlendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA)

	gl.Disable(gl.TEXTURE_2D)
	gl.Color4f(0, 0, 0, 0.5)
	gl.Begin(gl.QUADS)
	gl.Vertex2f(-x, -y)
	gl.Vertex2f(x, -y)
	gl.Vertex2f(x, y)
	gl.Vertex2f(-x, y)
	gl.End()
	gl.Enable(gl.TEXTURE_2D)
	gl.Color4f(1, 1, 1, 1)

	gl.BindTexture(gl.TEXTURE_2D, m.texture)
	drawQuad(x, y)
	gl.BindTexture(gl.TEXTURE_2D, 0)
	gl.Disable(gl.BLEND)
}
