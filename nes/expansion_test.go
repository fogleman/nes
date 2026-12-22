package nes

import (
	"bytes"
	"encoding/gob"
	"os"
	"path/filepath"
	"testing"
)

// newCartConsole builds an iNES cartridge for the given mapper with
// 128 KiB PRG ROM and 128 KiB CHR ROM, each 8 KiB PRG bank and 1 KiB CHR
// bank filled with its own number, and a program that only waits.
func newCartConsole(t *testing.T, mapper int) *Console {
	t.Helper()
	prg := make([]byte, 128*1024)
	for i := range prg {
		prg[i] = byte(i / 0x2000)
	}
	last := len(prg) - 0x2000
	copy(prg[last:], []byte{0x78, 0x4C, 0x01, 0xE0}) // $E000: SEI; $E001: JMP $E001
	for _, v := range []int{0x1FFA, 0x1FFC, 0x1FFE} {
		prg[last+v], prg[last+v+1] = 0x01, 0xE0
	}
	chr := make([]byte, 128*1024)
	for i := range chr {
		chr[i] = byte(i / 0x400)
	}
	header := []byte{'N', 'E', 'S', 0x1A, byte(len(prg) / 0x4000), byte(len(chr) / 0x2000),
		byte(mapper&0x0F) << 4, byte(mapper & 0xF0), 0, 0, 0, 0, 0, 0, 0, 0}
	path := filepath.Join(t.TempDir(), "cart.nes")
	if err := os.WriteFile(path, append(append(header, prg...), chr...), 0644); err != nil {
		t.Fatal(err)
	}
	console, err := NewConsole(path)
	if err != nil {
		t.Fatal(err)
	}
	return console
}

// wave runs clock n times and records output after each.
func wave(n int, clock func(), output func() float32) []float32 {
	w := make([]float32, n)
	for i := range w {
		clock()
		w[i] = output()
	}
	return w
}

// rises returns the indexes at which w goes from 0 to above 0.
func rises(w []float32) []int {
	var r []int
	for i := 1; i < len(w); i++ {
		if w[i-1] == 0 && w[i] > 0 {
			r = append(r, i)
		}
	}
	return r
}

// checkPeriod checks that the rising edges of w are period samples apart,
// and returns how many samples of one period are above 0.
func checkPeriod(t *testing.T, w []float32, period int) int {
	t.Helper()
	r := rises(w)
	if len(r) < 3 {
		t.Fatalf("only %d rising edges", len(r))
	}
	for i := 1; i < len(r); i++ {
		if r[i]-r[i-1] != period {
			t.Fatalf("rising edges %d apart, want %d", r[i]-r[i-1], period)
		}
	}
	high := 0
	for _, v := range w[r[0]:r[1]] {
		if v > 0 {
			high++
		}
	}
	return high
}

func TestVRC6Pulse(t *testing.T) {
	for _, tc := range []struct {
		control byte
		high    int // of 16 steps
	}{
		{0x0F, 1},  // duty 0: 1/16
		{0x3F, 4},  // duty 3: 4/16
		{0x7F, 8},  // duty 7: 8/16
		{0x8F, 16}, // mode bit: always on
	} {
		var a vrc6Audio
		a.write(0x9000, 0, tc.control)
		a.write(0x9001, 1, 99) // period 99: 16 * 100 cycles a cycle
		a.write(0x9002, 2, 0x80)
		w := wave(16*100*5, a.clock, a.output)
		if tc.high == 16 {
			for _, v := range w {
				if want := float32(15) * vrc6Level; v != want {
					t.Fatalf("control %02X: output %v, want constant %v", tc.control, v, want)
				}
			}
			continue
		}
		if high := checkPeriod(t, w, 1600); high != tc.high*100 {
			t.Errorf("control %02X: high for %d cycles, want %d", tc.control, high, tc.high*100)
		}
	}
	// disabling silences the channel
	var a vrc6Audio
	a.write(0x9000, 0, 0x8F)
	a.write(0x9002, 2, 0x80)
	a.write(0x9002, 2, 0x00)
	if a.output() != 0 {
		t.Error("a disabled pulse is not silent")
	}
}

func TestVRC6Saw(t *testing.T) {
	var a vrc6Audio
	a.write(0xB000, 0, 8)
	a.write(0xB001, 1, 9) // period 9: the accumulator steps every 10 cycles
	a.write(0xB002, 2, 0x80)
	w := wave(140*4, a.clock, func() float32 { return float32(a.Saw.output()) })
	// one period: 0, 1, 2, ..., 6 (rising every 2 steps), back to 0
	r := rises(w)
	if len(r) < 2 || r[1]-r[0] != 140 {
		t.Fatalf("saw rising edges %v, want 140 cycles apart", r)
	}
	var levels []float32
	for i := r[0]; i < r[1]; i += 20 {
		levels = append(levels, w[i])
	}
	want := []float32{1, 2, 3, 4, 5, 6, 0}
	for i := range want {
		if levels[i] != want[i] {
			t.Fatalf("saw levels %v, want %v", levels, want)
		}
	}
}

func TestVRC6Frequency(t *testing.T) {
	// $9003 bit 1 shifts the periods right by 4: 16 times the frequency
	var a vrc6Audio
	a.write(0x9003, 3, 2)
	a.write(0x9000, 0, 0x7F)
	a.write(0x9001, 1, 0xFF) // period 255 >> 4 = 15
	a.write(0x9002, 2, 0x80)
	checkPeriod(t, wave(16*16*5, a.clock, a.output), 16*16)
	// bit 0 halts everything
	a.write(0x9003, 3, 1)
	w := wave(1000, a.clock, a.output)
	for _, v := range w {
		if v != w[0] {
			t.Fatal("halted pulse changed")
		}
	}
}

func TestVRC6Mapper(t *testing.T) {
	c := newCartConsole(t, 24)
	m := c.Mapper.(*Mapper24)
	cpuWrite(c, 0x8000, 3)    // 16 KiB bank 3 at $8000
	cpuWrite(c, 0xC000, 5)    // 8 KiB bank 5 at $C000
	cpuWrite(c, 0xD002, 9)    // CHR bank 9 at $0800
	cpuWrite(c, 0xE003, 0x21) // CHR bank $21 at $1C00
	cpuWrite(c, 0xB003, 0x24) // horizontal mirroring
	for _, x := range []struct {
		address uint16
		want    byte
	}{{0x8000, 6}, {0xA000, 7}, {0xC000, 5}, {0xF000, 15}} {
		if got := cpuRead(c, x.address); got != x.want {
			t.Errorf("$%04X reads bank %d, want %d", x.address, got, x.want)
		}
	}
	if got := m.Read(0x0800); got != 9 {
		t.Errorf("PPU $0800 reads bank %d, want 9", got)
	}
	if got := m.Read(0x1C00); got != 0x21 {
		t.Errorf("PPU $1C00 reads bank %d, want $21", got)
	}
	if m.Mirror != MirrorHorizontal {
		t.Errorf("mirroring %d, want horizontal", m.Mirror)
	}
	// $B003 bit 7 enables PRG RAM
	cpuWrite(c, 0x6000, 0x42)
	cpuWrite(c, 0xB003, 0xA4)
	cpuWrite(c, 0x6000, 0x42)
	if got := cpuRead(c, 0x6000); got != 0x42 {
		t.Errorf("PRG RAM reads %02X, want 42", got)
	}

	// mapper 26 swaps A0 and A1
	c26 := newCartConsole(t, 26)
	m26 := c26.Mapper.(*Mapper24)
	cpuWrite(c26, 0x9002, 99)   // period low
	cpuWrite(c26, 0x9001, 0x80) // enable
	if p := m26.s.Audio.Pulse1; p.Period != 99 || !p.Enabled {
		t.Errorf("mapper 26 pulse: period %d enabled %v, want 99 true", p.Period, p.Enabled)
	}
	cpuWrite(c26, 0xD001, 9) // CHR register 2
	if got := m26.Read(0x0800); got != 9 {
		t.Errorf("mapper 26 PPU $0800 reads bank %d, want 9", got)
	}
}

func TestVRCIRQ(t *testing.T) {
	c := newCartConsole(t, 24)
	m := c.Mapper.(*Mapper24)
	// cycle mode: counts up from the latch every CPU cycle
	cpuWrite(c, 0xF000, 0xFD)
	cpuWrite(c, 0xF001, 0x06)
	for i := 1; i <= 3; i++ {
		m.cpuCycle()
		if got, want := c.CPU.mapperIRQ, i == 3; got != want {
			t.Fatalf("cycle mode: IRQ %v after %d cycles, want %v", got, i, want)
		}
	}
	cpuWrite(c, 0xF002, 0) // acknowledge; enable after ack is clear
	if c.CPU.mapperIRQ || m.s.IRQ.Enabled {
		t.Fatal("acknowledge did not clear and disable the IRQ")
	}
	// scanline mode: the prescaler clocks the counter every 113 2/3 cycles
	cpuWrite(c, 0xF000, 0xFF)
	cpuWrite(c, 0xF001, 0x02)
	for i := 1; i <= 114; i++ {
		m.cpuCycle()
		if got, want := c.CPU.mapperIRQ, i == 114; got != want {
			t.Fatalf("scanline mode: IRQ %v after %d cycles, want %v", got, i, want)
		}
	}
}

func TestMMC5Audio(t *testing.T) {
	var a mmc5Audio
	a.write(0x5015, 1)
	a.write(0x5000, 0xBF) // duty 2, length halted, constant volume 15
	a.write(0x5002, 3)    // a period below 8 still plays
	a.write(0x5003, 0)
	if a.readStatus() != 1 {
		t.Fatalf("$5015 reads %d, want 1", a.readStatus())
	}
	// 8 duty steps of (3+1) timer clocks, every 2 CPU cycles: 64 cycles;
	// duty 2 is high for 4 of the 8 steps
	if high := checkPeriod(t, wave(64*5, a.clock, a.output), 64); high != 32 {
		t.Errorf("high for %d cycles, want 32", high)
	}
	// the length counter runs at 240 Hz
	a.write(0x5000, 0x9F) // length counter enabled
	a.write(0x5003, 0x18) // length index 3: 2
	for i := 0; i < 2*mmc5FramePeriod; i++ {
		a.clock()
	}
	if a.readStatus() != 0 {
		t.Error("the length counter did not run out after 2 frame steps")
	}
	// PCM: writing 0 changes nothing
	a.write(0x5011, 0x80)
	a.write(0x5011, 0)
	if a.pcm != 0x80 {
		t.Errorf("PCM %02X, want 80", a.pcm)
	}
	a.write(0x5010, 1) // read mode: writes are ignored
	a.write(0x5011, 0x40)
	if a.pcm != 0x80 {
		t.Errorf("PCM %02X in read mode, want 80", a.pcm)
	}
}

func TestSunsoftTone(t *testing.T) {
	a := newSunsoftAudio()
	set := func(r, v byte) { a.write(0xC000, r); a.write(0xE000, v) }
	set(0, 100)  // channel A period 100
	set(7, 0x3E) // tone A only, no noise
	set(8, 15)   // full volume
	high := checkPeriod(t, wave(32*100*4, a.clock, a.output), 32*100)
	if high != 16*100 {
		t.Errorf("high for %d cycles, want %d", high, 16*100)
	}
	w := wave(32*100, a.clock, a.output)
	for _, v := range w {
		if v != 0 && v != sunsoftLevel {
			t.Fatalf("output %v, want 0 or %v", v, float32(sunsoftLevel))
		}
	}
	// writes are ignored while the select register's high bits are set
	a.write(0xC000, 0x18)
	a.write(0xE000, 0)
	if a.Regs[8] != 15 {
		t.Error("write with a high select went through")
	}
}

func TestSunsoftEnvelope(t *testing.T) {
	a := newSunsoftAudio()
	set := func(r, v byte) { a.write(0xC000, r); a.write(0xE000, v) }
	set(7, 0x3F)  // no tone or noise: constant output at the volume
	set(8, 0x10)  // channel A uses the envelope
	set(0x0B, 1)  // a step every 16 cycles
	set(0x0D, 13) // rise once and hold
	var levels []byte
	for i := 0; i < 40; i++ {
		levels = append(levels, a.envelopeLevel())
		for j := 0; j < 16; j++ {
			a.clock()
		}
	}
	for i, l := range levels {
		want := byte(i)
		if i > 31 {
			want = 31
		}
		if l != want {
			t.Fatalf("envelope levels %v", levels)
		}
	}
	if a.output() != sunsoftLevel {
		t.Errorf("output %v at the top, want %v", a.output(), float32(sunsoftLevel))
	}
	// shape 8 repeats a falling saw: 512 cycles a cycle
	set(0x0D, 8)
	first := a.envelopeLevel()
	for i := 0; i < 512; i++ {
		a.clock()
	}
	if first != 31 || a.envelopeLevel() != 31 {
		t.Errorf("saw envelope from %d to %d after a cycle, want 31 and 31", first, a.envelopeLevel())
	}
	// shape 0: fall once, then silence
	set(0x0D, 0)
	for i := 0; i < 16*40; i++ {
		a.clock()
	}
	if a.output() != 0 {
		t.Error("envelope shape 0 does not end silent")
	}
}

// TestExpansionAudioSaveState checks that save states keep the sound
// chips' state: after loading, the sound continues exactly as it did
// after saving (as run-ahead needs).
func TestExpansionAudioSaveState(t *testing.T) {
	for _, tc := range []struct {
		mapper int
		writes [][2]uint16
	}{
		{24, [][2]uint16{{0x9000, 0x3A}, {0x9001, 0x37}, {0x9002, 0x81}, {0xB000, 0x0B}, {0xB001, 0x55}, {0xB002, 0x80}}},
		{5, [][2]uint16{{0x5015, 3}, {0x5000, 0x93}, {0x5002, 0x80}, {0x5003, 0x08}, {0x5004, 0x5F}, {0x5006, 0x21}, {0x5007, 0x01}, {0x5011, 0x60}}},
		{69, [][2]uint16{{0xC000, 0}, {0xE000, 0x40}, {0xC000, 6}, {0xE000, 7}, {0xC000, 7}, {0xE000, 0x30}, {0xC000, 8}, {0xE000, 0x1F}, {0xC000, 9}, {0xE000, 12}, {0xC000, 0x0B}, {0xE000, 3}, {0xC000, 0x0D}, {0xE000, 0x0E}}},
	} {
		c := newCartConsole(t, tc.mapper)
		for _, w := range tc.writes {
			cpuWrite(c, w[0], byte(w[1]))
		}
		for i := 0; i < 5000; i++ {
			c.Step()
		}
		var state bytes.Buffer
		if err := c.Save(gob.NewEncoder(&state)); err != nil {
			t.Fatal(err)
		}
		record := func() []float32 {
			w := make([]float32, 20000)
			for i := range w {
				c.Step()
				w[i] = c.APU.output()
			}
			return w
		}
		before := record()
		if err := c.Load(gob.NewDecoder(&state)); err != nil {
			t.Fatal(err)
		}
		after := record()
		silent := true
		for i := range before {
			if before[i] != after[i] {
				t.Fatalf("mapper %d: output differs after loading, at step %d", tc.mapper, i)
			}
			if before[i] != before[0] {
				silent = false
			}
		}
		if silent {
			t.Errorf("mapper %d: no sound", tc.mapper)
		}
	}
}
