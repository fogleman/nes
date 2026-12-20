package nes

import (
	"encoding/gob"
	"fmt"
	"image"
	"image/color"
	"os"
	"path"
)

// ppuAccessDot is how many of the 3 PPU dots in a CPU cycle run before the
// CPU's memory access in that cycle.
const ppuAccessDot = 3

// apuAccessCycle is how many APU cycles of a CPU cycle run before the
// CPU's memory access in that cycle (0 or 1).
const apuAccessCycle = 0

type Console struct {
	CPU         *CPU
	APU         *APU
	PPU         *PPU
	Cartridge   *Cartridge
	Controller1 *Controller
	Controller2 *Controller
	Mapper      Mapper
	RAM         []byte

	// PPU dots and APU cycles already run during the current CPU step
	// (see syncPPU and syncAPU)
	ppuDots   int
	apuCycles int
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
	console.PPU = NewPPU(&console)
	return &console, nil
}

func (console *Console) Reset() {
	console.CPU.Reset()
}

func (console *Console) Step() int {
	console.ppuDots = 0
	console.apuCycles = 0
	cpuCycles := console.CPU.Step()
	console.runPPU(cpuCycles * 3)
	console.runAPU(cpuCycles)
	return cpuCycles
}

// runPPU runs the PPU (and mapper) until it has done target dots in the
// current CPU step.
func (console *Console) runPPU(target int) {
	for ; console.ppuDots < target; console.ppuDots++ {
		console.PPU.Step()
		console.Mapper.Step()
	}
}

// syncPPU brings the PPU up to the CPU cycle on which the current
// instruction accesses memory, so PPU register reads and writes see the
// PPU state of that exact cycle rather than of the instruction's start.
func (console *Console) syncPPU() {
	cpu := console.CPU
	cycle := int(cpu.accessCycle - cpu.stepStart)
	console.runPPU(cycle*3 + ppuAccessDot)
}

// runAPU runs the APU until it has done target cycles in the current CPU
// step.
func (console *Console) runAPU(target int) {
	for ; console.apuCycles < target; console.apuCycles++ {
		console.APU.Step()
	}
}

// syncAPU brings the APU up to the CPU cycle on which the current
// instruction accesses memory, like syncPPU.
func (console *Console) syncAPU() {
	cpu := console.CPU
	cycle := int(cpu.accessCycle - cpu.stepStart)
	console.runAPU(cycle + apuAccessCycle)
}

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

func (console *Console) SetAudioSampleRate(sampleRate float64) {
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
const saveVersion = 3

func (console *Console) Save(encoder *gob.Encoder) error {
	encoder.Encode(saveHeader{saveVersion})
	encoder.Encode(console.RAM)
	console.CPU.Save(encoder)
	console.APU.Save(encoder)
	console.PPU.Save(encoder)
	console.Cartridge.Save(encoder)
	console.Mapper.Save(encoder)
	return encoder.Encode(true)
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
	return nil
}
