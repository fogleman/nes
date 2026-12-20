package ui

import (
	"log"
	"time"

	"github.com/fogleman/nes/nes"
	"github.com/go-gl/gl/v2.1/gl"
	"github.com/go-gl/glfw/v3.3/glfw"
)

type View interface {
	Enter()
	Exit()
	Update(t, dt float64)
}

type Director struct {
	window    *glfw.Window
	audio     *Audio
	settings  *Settings
	renderer  *Renderer
	view      View
	menuView  View
	timestamp float64

	// wakeAt is when the main loop runs next: views that pace themselves
	// (the game) set it in Update; otherwise it is one display refresh on
	refresh float64
	wakeAt  float64
}

func NewDirector(window *glfw.Window, audio *Audio, settings *Settings) *Director {
	director := Director{}
	director.window = window
	director.audio = audio
	director.settings = settings
	renderer, err := NewRenderer()
	if err != nil {
		log.Println("shaders unavailable:", err)
	}
	director.renderer = renderer
	return &director
}

func (d *Director) SetTitle(title string) {
	d.window.SetTitle(title)
}

func (d *Director) SetView(view View) {
	if d.view != nil {
		d.view.Exit()
	}
	d.view = view
	if d.view != nil {
		d.view.Enter()
	}
	d.timestamp = glfw.GetTime()
}

// refreshRate returns the primary display's refresh rate in Hz.
func refreshRate() float64 {
	if m := glfw.GetPrimaryMonitor(); m != nil {
		if mode := m.GetVideoMode(); mode != nil && mode.RefreshRate > 0 {
			return float64(mode.RefreshRate)
		}
	}
	return 60
}

func (d *Director) Step() {
	gl.Clear(gl.COLOR_BUFFER_BIT)
	timestamp := glfw.GetTime()
	d.wakeAt = timestamp + 1/d.refresh
	dt := timestamp - d.timestamp
	d.timestamp = timestamp
	if d.view != nil {
		d.view.Update(timestamp, dt)
	}
}

func (d *Director) Start(paths []string, dir string) {
	d.menuView = NewMenuView(d, paths, dir)
	if len(paths) == 1 {
		d.PlayGame(paths[0])
	} else {
		d.ShowMenu()
	}
	d.Run()
}

// Run is the main loop. It does not rely on vsync, which macOS does not
// apply reliably to OpenGL windows: it sleeps until the next frame is due,
// draws it and swaps, and the window compositor shows it at the next
// refresh.
func (d *Director) Run() {
	d.refresh = refreshRate()
	for !d.window.ShouldClose() {
		d.Step()
		d.window.SwapBuffers()
		glfw.PollEvents()
		if wait := d.wakeAt - glfw.GetTime(); wait > 0 {
			time.Sleep(time.Duration(wait * float64(time.Second)))
		}
	}
	d.SetView(nil)
}

func (d *Director) PlayGame(path string) {
	hash, err := hashFile(path)
	if err != nil {
		log.Fatalln(err)
	}
	console, err := nes.NewConsole(path)
	if err != nil {
		log.Fatalln(err)
	}
	d.SetView(NewGameView(d, console, path, hash))
}

func (d *Director) ShowMenu() {
	d.SetView(d.menuView)
}
