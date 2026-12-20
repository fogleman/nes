package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"
	"slices"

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
	itemControls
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

	// the Controls page, where keys are bound for one player at a time
	controls bool
	player   int
	row      int  // selected row of the Controls page
	capture  bool // waiting for the key to bind to the selected action
}

// Rows of the Controls page: the player, one per action, then two more.
const (
	rowPlayer   = 0
	rowFirstKey = 1
	rowDefaults = rowFirstKey + numActions
	rowBack     = rowDefaults + 1
	numRows     = rowBack + 1
)

func NewSystemMenu(view *GameView) *SystemMenu {
	m := &SystemMenu{view: view, slot: 1}
	m.texture = createTexture()
	m.image = image.NewRGBA(image.Rect(0, 0, menuWidth, menuHeight))
	return m
}

func (m *SystemMenu) Open() {
	m.open = true
	m.selected = itemResume
	m.controls, m.capture = false, false
	m.message = ""
	m.dirty = true
	pads := gamepads()
	m.joyPrev = [2][8]bool{readJoystick(pads[0], false), readJoystick(pads[1], false)}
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
	if m.capture {
		if !repeat {
			m.captureKey(key)
		}
		return
	}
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
		m.back()
	case glfw.KeyDelete, glfw.KeyBackspace:
		if m.controls && m.row >= rowFirstKey && m.row < rowDefaults {
			m.settings().Keys[m.player][m.row-rowFirstKey] = glfw.KeyUnknown
			m.changed()
			m.dirty = true
		}
	}
}

// back leaves the Controls page, or closes the menu.
func (m *SystemMenu) back() {
	if m.controls {
		m.controls = false
		m.message = ""
		m.dirty = true
		return
	}
	m.Close()
}

// captureKey binds the key just pressed to the selected action. Escape
// cancels; keys the game view uses itself are refused.
func (m *SystemMenu) captureKey(key glfw.Key) {
	m.capture = false
	m.dirty = true
	switch {
	case key == glfw.KeyEscape:
		m.message = ""
	case reservedKey(key) || key == glfw.KeyUnknown:
		m.message = keyName(key) + " is reserved"
	default:
		m.settings().bind(m.player, m.row-rowFirstKey, key)
		m.changed()
		m.message = ""
	}
}

// pollJoysticks navigates the menu with a game controller: d-pad to move
// and change values, A or Start to choose, B to close.
func (m *SystemMenu) pollJoysticks() {
	for i, joy := range gamepads() {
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
			if m.capture {
				m.capture = false
				m.message = ""
				m.dirty = true
			} else {
				m.back()
			}
		}
		if !m.open {
			return
		}
	}
}

func (m *SystemMenu) move(dir int) {
	if m.capture {
		return
	}
	if m.controls {
		m.row = (m.row + dir + numRows) % numRows
		m.message = ""
		m.dirty = true
		return
	}
	m.selected = (m.selected + menuItem(dir) + numItems) % numItems
	m.message = ""
	m.dirty = true
}

func (m *SystemMenu) adjust(dir int) {
	if m.capture {
		return
	}
	if m.controls {
		if m.row == rowPlayer {
			m.player = 1 - m.player
			m.dirty = true
		}
		return
	}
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
	if m.capture {
		return
	}
	if m.controls {
		m.activateRow()
		return
	}
	v := m.view
	switch m.selected {
	case itemResume:
		m.Close()
	case itemUpscaler, itemEffect, itemColorize, itemOverscan:
		m.adjust(1)
	case itemControls:
		m.controls = true
		m.row = rowPlayer
		m.message = ""
		m.dirty = true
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

func (m *SystemMenu) activateRow() {
	switch {
	case m.row == rowPlayer:
		m.adjust(1)
	case m.row < rowDefaults:
		m.capture = true
		m.message = "Press a key (Esc: cancel)"
		m.dirty = true
	case m.row == rowDefaults:
		m.settings().Keys[m.player] = defaultKeys[m.player]
		// a key the other player has taken from these defaults is freed
		other := &m.settings().Keys[1-m.player]
		for a, k := range other {
			if k != glfw.KeyUnknown && slices.Contains(defaultKeys[m.player][:], k) {
				other[a] = glfw.KeyUnknown
			}
		}
		m.changed()
		m.message = fmt.Sprintf("Player %d keys reset", m.player+1)
		m.dirty = true
	case m.row == rowBack:
		m.back()
	}
}

// controlsLabel is the text of a row of the Controls page.
func (m *SystemMenu) controlsLabel(row int) (string, string) {
	switch {
	case row == rowPlayer:
		return "Player", fmt.Sprintf("%d", m.player+1)
	case row < rowDefaults:
		action := row - rowFirstKey
		key := keyName(m.settings().Keys[m.player][action])
		if m.capture && row == m.row {
			key = "?"
		}
		return actionNames[action], key
	case row == rowDefaults:
		return "Reset to defaults", ""
	}
	return "Back", ""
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
	case itemControls:
		return "Controls", ""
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
	title, rows, selected := "PAUSED", int(numItems), int(m.selected)
	label := func(i int) (string, string) { return m.label(menuItem(i)) }
	if m.controls {
		title, rows, selected = "CONTROLS", numRows, m.row
		label = m.controlsLabel
	}
	panelH := (rows+4)*lineHeight + 2*glyph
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
	DrawText(im, px+(panelW-len(title)*glyph)/2, y, title, color.White)
	y += 2 * lineHeight

	normal := color.RGBA{170, 170, 170, 255}
	highlight := color.RGBA{255, 220, 80, 255}
	for item := 0; item < rows; item++ {
		name, value := label(item)
		c := normal
		if item == selected {
			c = highlight
			DrawText(im, x, y, ">", c)
		}
		DrawText(im, x+glyph, y, name, c)
		if value != "" {
			text := value
			if item == selected && (!m.controls || item == rowPlayer) {
				text = "<" + value + ">"
			}
			DrawText(im, x+(cols-len(text))*glyph, y, text, c)
		}
		y += lineHeight
	}
	message, c := m.message, color.Color(color.White)
	if message == "" && m.controls && m.row >= rowFirstKey && m.row < rowDefaults {
		message, c = "Enter: set  Del: clear", normal
	}
	if message != "" {
		y += lineHeight / 2
		DrawText(im, px+(panelW-len(message)*glyph)/2, y, message, c)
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
