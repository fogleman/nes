package ui

import (
	"image"

	"github.com/fogleman/nes/nes"
	"github.com/go-gl/gl/v2.1/gl"
	"github.com/go-gl/glfw/v3.3/glfw"
)

const padding = 0

type GameView struct {
	director *Director
	console  *nes.Console
	title    string
	hash     string
	texture  uint32
	record   bool
	frames   []image.Image
	menu     *SystemMenu

	// buttons held when the menu closed are ignored until released, so
	// the key that closed it (e.g. Enter = Start) does not reach the game;
	// other buttons work immediately
	suppressed [2][8]bool
	resetHeld  bool
}

func NewGameView(director *Director, console *nes.Console, title, hash string) View {
	view := &GameView{director: director, console: console, title: title, hash: hash}
	view.texture = createTexture()
	view.menu = NewSystemMenu(view)
	return view
}

func (view *GameView) load(snapshot int) {
	// load state
	if err := view.console.LoadState(savePath(view.hash, snapshot)); err == nil {
		return
	} else {
		view.console.Reset()
	}
	// load sram
	cartridge := view.console.Cartridge
	if cartridge.Battery != 0 {
		if sram, err := readSRAM(sramPath(view.hash, snapshot), len(cartridge.SRAM)); err == nil {
			cartridge.SRAM = sram
		}
	}
}

func (view *GameView) save(snapshot int) {
	// save sram
	cartridge := view.console.Cartridge
	if cartridge.Battery != 0 {
		writeSRAM(sramPath(view.hash, snapshot), cartridge.SRAM)
	}
	// save state
	view.console.SaveState(savePath(view.hash, snapshot))
}

func (view *GameView) Enter() {
	gl.ClearColor(0, 0, 0, 1)
	view.director.SetTitle(view.title)
	view.console.SetAudioChannel(view.director.audio.channel)
	view.console.SetAudioSampleRate(view.director.audio.sampleRate)
	view.director.window.SetKeyCallback(view.onKey)
	view.load(-1)
}

func (view *GameView) Exit() {
	view.menu.open = false
	view.director.window.SetKeyCallback(nil)
	view.console.SetAudioChannel(nil)
	view.console.SetAudioSampleRate(0)
	view.save(-1)
}

func (view *GameView) Update(t, dt float64) {
	if dt > 1 {
		dt = 0
	}
	window := view.director.window
	console := view.console
	// the controller reset combo toggles the system menu
	reset := joystickReset(glfw.Joystick1) || joystickReset(glfw.Joystick2)
	if reset && !view.resetHeld {
		view.toggleMenu()
	}
	view.resetHeld = reset

	if view.menu.open {
		// paused: keep showing the last frame under the menu
		view.menu.pollJoysticks()
		gl.BindTexture(gl.TEXTURE_2D, view.texture)
		view.director.renderer.Draw(window, view.director.settings)
		gl.BindTexture(gl.TEXTURE_2D, 0)
		if view.menu.open {
			view.menu.Draw(window)
		}
		return
	}

	view.updateControllers()
	console.StepSeconds(dt)
	gl.BindTexture(gl.TEXTURE_2D, view.texture)
	setTexture(console.Buffer())
	view.director.renderer.Draw(window, view.director.settings)
	gl.BindTexture(gl.TEXTURE_2D, 0)
	if view.record {
		view.frames = append(view.frames, copyImage(console.Buffer()))
	}
}

func (view *GameView) onKey(window *glfw.Window,
	key glfw.Key, scancode int, action glfw.Action, mods glfw.ModifierKey) {
	if view.menu.open {
		if action == glfw.Press || action == glfw.Repeat {
			view.menu.onKey(key, action == glfw.Repeat)
		}
		return
	}
	if action == glfw.Press && key == glfw.KeyEscape {
		view.toggleMenu()
		return
	}
	if action == glfw.Press {
		if key >= glfw.Key0 && key <= glfw.Key9 {
			snapshot := int(key - glfw.Key0)
			if mods&glfw.ModShift == 0 {
				view.load(snapshot)
			} else {
				view.save(snapshot)
			}
		}
		switch key {
		case glfw.KeySpace:
			screenshot(view.console.Buffer())
		case glfw.KeyR:
			view.console.Reset()
		case glfw.KeyTab:
			if view.record {
				view.record = false
				animation(view.frames)
				view.frames = nil
			} else {
				view.record = true
			}
		}
	}
}

func (view *GameView) toggleMenu() {
	if view.menu.open {
		view.menu.Close()
	} else {
		view.menu.Open()
	}
}

// screenExtents returns the half-size, in normalized device coordinates,
// of the largest 256x240 area that fits the window.
func screenExtents(window *glfw.Window) (float32, float32) {
	w, h := window.GetFramebufferSize()
	s1 := float32(w) / 256
	s2 := float32(h) / 240
	f := float32(1 - padding)
	var x, y float32
	if s1 >= s2 {
		x = f * s2 / s1
		y = f
	} else {
		x = f
		y = f * s1 / s2
	}
	return x, y
}

func drawBuffer(window *glfw.Window) {
	drawQuad(screenExtents(window))
}

// drawQuad draws the bound texture over the centered area (-x,-y)..(x,y).
func drawQuad(x, y float32) {
	gl.Begin(gl.QUADS)
	gl.TexCoord2f(0, 1)
	gl.Vertex2f(-x, -y)
	gl.TexCoord2f(1, 1)
	gl.Vertex2f(x, -y)
	gl.TexCoord2f(1, 0)
	gl.Vertex2f(x, y)
	gl.TexCoord2f(0, 0)
	gl.Vertex2f(-x, y)
	gl.End()
}

// suppressHeldButtons marks every currently held button as ignored until
// it is released.
func (view *GameView) suppressHeldButtons() {
	window := view.director.window
	view.suppressed[0] = combineButtons(readKeys(window, true), readJoystick(glfw.Joystick1, true))
	view.suppressed[1] = readJoystick(glfw.Joystick2, true)
}

func (view *GameView) updateControllers() {
	window := view.director.window
	console := view.console
	turbo := console.PPU.Frame%6 < 3
	b1 := combineButtons(readKeys(window, turbo), readJoystick(glfw.Joystick1, turbo))
	b2 := readJoystick(glfw.Joystick2, turbo)
	for _, p := range []struct {
		buttons    *[8]bool
		suppressed *[8]bool
	}{{&b1, &view.suppressed[0]}, {&b2, &view.suppressed[1]}} {
		for i := range p.buttons {
			if !p.buttons[i] {
				p.suppressed[i] = false
			} else if p.suppressed[i] {
				p.buttons[i] = false
			}
		}
	}
	console.SetButtons1(b1)
	console.SetButtons2(b2)
}
