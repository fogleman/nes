package nes

import (
	"bytes"
	"encoding/gob"
	"fmt"
	"image"
	"image/color"
	"os"
	"path"
)

type Console struct {
	CPU         *CPU
	APU         *APU
	PPU         *PPU
	Cartridge   *Cartridge
	Controller1 *Controller
	Controller2 *Controller
	Mapper      Mapper
	RAM         []byte

	nameTables nameTableMapper // set if the mapper supplies the nametables
	cpuWatcher cpuWriteWatcher // set if the mapper listens to PPU writes
}

func NewConsole(path string) (*Console, error) {
	cartridge, err := LoadNESFile(path)
	if err != nil {
		return nil, err
	}
	ram := make([]byte, 2048)
	controller1 := NewController()
	controller2 := NewController()
	console := Console{
		Cartridge:   cartridge,
		Controller1: controller1,
		Controller2: controller2,
		RAM:         ram,
	}
	mapper, err := NewMapper(&console)
	if err != nil {
		return nil, err
	}
	console.Mapper = mapper
	console.CPU = NewCPU(&console)
	console.APU = NewAPU(&console)
	console.CPU.irqLine = console.APU.irqLine
	if m, ok := mapper.(expansionAudio); ok {
		console.APU.expansion = m
	}
	if m, ok := mapper.(cpuCycleMapper); ok {
		console.CPU.mapperCycle = m.cpuCycle
	}
	console.PPU = NewPPU(&console)
	if m, ok := mapper.(ppuBusMapper); ok {
		console.PPU.busHook = m.ppuBus
	}
	if m, ok := mapper.(nameTableMapper); ok {
		console.nameTables = m
	}
	if m, ok := mapper.(cpuWriteWatcher); ok {
		console.cpuWatcher = m
	}
	return &console, nil
}

func (console *Console) Reset() {
	console.CPU.Reset()
}

func (console *Console) Step() int {
	return console.CPU.Step()
}

// runPPU runs the PPU (and mapper) for n dots.
func (console *Console) runPPU(n int) {
	for range n {
		console.PPU.Step()
		console.Mapper.Step()
	}
}

// ppuDotsBeforeAccess is how many of a CPU cycle's 3 PPU dots run before
// the CPU's memory access; the rest run after it, before the interrupt
// lines are sampled. Tuned against ppu_vbl_nmi and cpu_interrupts_v2.
const ppuDotsBeforeAccess = 0

func (console *Console) StepFrame() int {
	cpuCycles := 0
	frame := console.PPU.Frame
	for frame == console.PPU.Frame {
		cpuCycles += console.Step()
	}
	return cpuCycles
}

func (console *Console) StepSeconds(seconds float64) {
	cycles := int(CPUFrequency * seconds)
	for cycles > 0 {
		cycles -= console.Step()
	}
}

func (console *Console) Buffer() *image.RGBA {
	return console.PPU.front
}

func (console *Console) BackgroundColor() color.RGBA {
	return Palette[console.PPU.readPalette(0)%64]
}

func (console *Console) SetButtons1(buttons [8]bool) {
	console.Controller1.SetButtons(buttons)
}

func (console *Console) SetButtons2(buttons [8]bool) {
	console.Controller2.SetButtons(buttons)
}

func (console *Console) SetAudioChannel(channel chan float32) {
	console.APU.channel = channel
}

// AdjustAudioSampleRate changes how many samples per emulated second the
// APU produces, without resetting its filters, to keep the audio output
// fed when the emulation runs slightly off the NES's own speed.
func (console *Console) AdjustAudioSampleRate(sampleRate float64) {
	if sampleRate > 0 && console.APU.filterChain != nil {
		console.APU.sampleRate = CPUFrequency / sampleRate
	}
}

func (console *Console) SetAudioSampleRate(sampleRate float64) {
	if sampleRate == 0 {
		console.APU.sampleRate = 0
	}
	if sampleRate != 0 {
		// Convert samples per second to cpu steps per sample
		console.APU.sampleRate = CPUFrequency / sampleRate
		// Initialize filters
		console.APU.filterChain = FilterChain{
			HighPassFilter(float32(sampleRate), 90),
			HighPassFilter(float32(sampleRate), 440),
			LowPassFilter(float32(sampleRate), 14000),
		}
	} else {
		console.APU.filterChain = nil
	}
}

// RunAhead shows what the next frames would look like: it runs frames
// more frames with the buttons as they are and no sound, so Buffer has
// the last of them, then rewinds the console to where it was. Games
// react to a button a frame or more after it is pressed; showing frames
// ahead hides that delay. It returns an error if the state could not be
// saved, without running anything.
func (console *Console) RunAhead(frames int) error {
	var state bytes.Buffer
	if err := console.Save(gob.NewEncoder(&state)); err != nil {
		return err
	}
	console.APU.muted = true
	for i := 0; i < frames; i++ {
		console.StepFrame()
	}
	console.APU.muted = false
	return console.Load(gob.NewDecoder(&state))
}

func (console *Console) SaveState(filename string) error {
	dir, _ := path.Split(filename)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	file, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer file.Close()
	encoder := gob.NewEncoder(file)
	return console.Save(encoder)
}

// saveHeader starts every save state. Save states from before it existed
// start with RAM instead and fail to decode it, so they are rejected
// without changing the console.
type saveHeader struct {
	Version int
}

// saveVersion changes whenever the save state layout does.
const saveVersion = 6

func (console *Console) Save(encoder *gob.Encoder) error {
	encoder.Encode(saveHeader{saveVersion})
	encoder.Encode(console.RAM)
	console.CPU.Save(encoder)
	console.APU.Save(encoder)
	console.PPU.Save(encoder)
	console.Cartridge.Save(encoder)
	console.Mapper.Save(encoder)
	encoder.Encode(true)
	// state added later goes after the end marker, so older saves still
	// load (without it) and older versions ignore it
	encoder.Encode(extraState{
		Controllers: [2]controllerState{console.Controller1.state(), console.Controller2.state()},
		SpriteRows:  console.PPU.spriteRows,
		SpriteLow:   console.PPU.spriteLow,
	})
	if m, ok := console.Mapper.(extraSaver); ok {
		return m.saveExtra(encoder)
	}
	return nil
}

// extraState is the part of a save state that came after the end marker.
type extraState struct {
	Controllers [2]controllerState
	SpriteRows  [8]int
	SpriteLow   byte
}

// extraSaver is implemented by mappers with state that came after the
// end marker.
type extraSaver interface {
	saveExtra(encoder *gob.Encoder) error
	loadExtra(decoder *gob.Decoder) error
}

func (console *Console) LoadState(filename string) error {
	file, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer file.Close()
	decoder := gob.NewDecoder(file)
	return console.Load(decoder)
}

func (console *Console) Load(decoder *gob.Decoder) error {
	var header saveHeader
	if err := decoder.Decode(&header); err != nil {
		return fmt.Errorf("unsupported save state: %w", err)
	}
	if header.Version != saveVersion {
		return fmt.Errorf("unsupported save state version %d", header.Version)
	}
	decoder.Decode(&console.RAM)
	console.CPU.Load(decoder)
	console.APU.Load(decoder)
	console.PPU.Load(decoder)
	console.Cartridge.Load(decoder)
	console.Mapper.Load(decoder)
	var dummy bool
	if err := decoder.Decode(&dummy); err != nil {
		return err
	}
	var extra extraState
	if decoder.Decode(&extra) != nil {
		return nil // an older save
	}
	console.Controller1.setState(extra.Controllers[0])
	console.Controller2.setState(extra.Controllers[1])
	console.PPU.spriteRows = extra.SpriteRows
	console.PPU.spriteLow = extra.SpriteLow
	if m, ok := console.Mapper.(extraSaver); ok {
		m.loadExtra(decoder)
	}
	return nil
}
