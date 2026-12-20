package nes

import (
	"os"
	"path/filepath"
	"testing"
)

// newMMC5Console builds an MMC5 cartridge (iNES header, so 64 KiB PRG
// RAM) with 128 KiB PRG ROM and 128 KiB CHR ROM in which every 8 KiB PRG
// bank and every 1 KiB CHR bank is filled with its own number. The last
// PRG bank starts with a program that only waits (SEI; JMP *), which the
// vectors point to.
func newMMC5Console(t *testing.T) *Console {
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
	header := []byte{'N', 'E', 'S', 0x1A, byte(len(prg) / 0x4000), byte(len(chr) / 0x2000), 0x50, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	path := filepath.Join(t.TempDir(), "mmc5.nes")
	data := append(append(header, prg...), chr...)
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
	console, err := NewConsole(path)
	if err != nil {
		t.Fatal(err)
	}
	return console
}

// cpuWrite and cpuRead go through the CPU's memory map, as a program would.
func cpuWrite(c *Console, address uint16, value byte) { c.CPU.Memory.Write(address, value) }
func cpuRead(c *Console, address uint16) byte         { return c.CPU.Memory.Read(address) }

// atDot pretends the PPU is rendering the given dot of a visible line.
func atDot(c *Console, line, dot int) {
	c.PPU.ScanLine, c.PPU.Cycle = line, dot
}

func TestMMC5PRGModes(t *testing.T) {
	c := newMMC5Console(t)
	check := func(mode string, want [4]byte) {
		t.Helper()
		for i, address := range []uint16{0x8000, 0xA000, 0xC000, 0xE000} {
			if got := cpuRead(c, address+0x1000); got != want[i] {
				t.Errorf("%s: $%04X is bank %d, want %d", mode, address, got, want[i])
			}
		}
	}
	// power on: mode 3 with $5117 = $FF, the last bank at $E000
	if got := cpuRead(c, 0xF000); got != 15 {
		t.Errorf("power on: $E000 is bank %d, want 15", got)
	}
	cpuWrite(c, 0x5100, 0)
	cpuWrite(c, 0x5117, 0x87) // 32 KiB: the low 2 bits are ignored
	check("mode 0", [4]byte{4, 5, 6, 7})
	cpuWrite(c, 0x5100, 1)
	cpuWrite(c, 0x5115, 0x87) // 16 KiB: bit 0 is ignored
	cpuWrite(c, 0x5117, 0x8B)
	check("mode 1", [4]byte{6, 7, 10, 11})
	cpuWrite(c, 0x5100, 2)
	cpuWrite(c, 0x5115, 0x82)
	cpuWrite(c, 0x5116, 0x89)
	cpuWrite(c, 0x5117, 0x8F)
	check("mode 2", [4]byte{2, 3, 9, 15})
	cpuWrite(c, 0x5100, 3)
	cpuWrite(c, 0x5114, 0x81)
	cpuWrite(c, 0x5115, 0x83)
	cpuWrite(c, 0x5116, 0x85)
	cpuWrite(c, 0x5117, 0x00) // bit 7 is ignored: $E000 is always ROM
	check("mode 3", [4]byte{1, 3, 5, 0})
}

func TestMMC5PRGRAM(t *testing.T) {
	c := newMMC5Console(t)
	cpuWrite(c, 0x5113, 2)
	cpuWrite(c, 0x6000, 0xAB) // protected at power on
	if got := cpuRead(c, 0x6000); got == 0xAB {
		t.Error("PRG RAM written while protected")
	}
	cpuWrite(c, 0x5102, 2)
	cpuWrite(c, 0x5103, 1)
	cpuWrite(c, 0x6000, 0xAB)
	// the same RAM bank mapped at $8000 (bit 7 clear) reads it back
	// (Uncharted Waters) and can be written there (Bandit Kings)
	cpuWrite(c, 0x5114, 0x02)
	if got := cpuRead(c, 0x8000); got != 0xAB {
		t.Errorf("RAM bank 2 at $8000 reads %02X, want AB", got)
	}
	cpuWrite(c, 0x8001, 0xCD)
	if got := cpuRead(c, 0x6001); got != 0xCD {
		t.Errorf("write through $8000 reads back %02X at $6001, want CD", got)
	}
	// ROM ignores writes
	cpuWrite(c, 0x5114, 0x83)
	cpuWrite(c, 0x8000, 0xEE)
	if got := cpuRead(c, 0x8000); got != 3 {
		t.Errorf("ROM at $8000 reads %d after a write, want 3", got)
	}
}

func TestMMC5CHR(t *testing.T) {
	c := newMMC5Console(t)
	read := func(address uint16) byte { return c.Mapper.Read(address) }
	cpuWrite(c, 0x5101, 3)
	for i := range 8 {
		cpuWrite(c, 0x5120+uint16(i), byte(10+i))
	}
	if read(0x0000) != 10 || read(0x1C00) != 17 {
		t.Errorf("1 KiB banks: $0000 is %d, $1C00 is %d, want 10 and 17", read(0x0000), read(0x1C00))
	}
	cpuWrite(c, 0x5101, 1) // 4 KiB banks from $5123 and $5127, indexed in 4 KiB
	if read(0x0000) != 13*4 || read(0x1C00) != 17*4+3 {
		t.Errorf("4 KiB banks: $0000 is %d, $1C00 is %d, want %d and %d", read(0x0000), read(0x1C00), 13*4, 17*4+3)
	}

	// 8x16 sprites: the background uses $5128-$512B while rendering
	cpuWrite(c, 0x5101, 3)
	for i := range 4 {
		cpuWrite(c, 0x5128+uint16(i), byte(40+i))
	}
	cpuWrite(c, 0x2000, 0x20)
	cpuWrite(c, 0x2001, 0x18)
	atDot(c, 10, 5) // a background fetch
	if read(0x0400) != 41 || read(0x1400) != 41 {
		t.Errorf("8x16 background: $0400 is %d, $1400 is %d, want 41", read(0x0400), read(0x1400))
	}
	atDot(c, 10, 261) // a sprite fetch
	if read(0x0400) != 11 {
		t.Errorf("8x16 sprites: $0400 is %d, want 11", read(0x0400))
	}
	atDot(c, 245, 5) // vblank: the set written last ($5128-$512B)
	if read(0x0400) != 41 {
		t.Errorf("8x16 outside rendering: $0400 is %d, want 41", read(0x0400))
	}
	cpuWrite(c, 0x2000, 0x00) // 8x8 sprites: $5120-$5127 only
	atDot(c, 10, 5)
	if read(0x0400) != 11 {
		t.Errorf("8x8 background: $0400 is %d, want 11", read(0x0400))
	}
}

func TestMMC5NameTables(t *testing.T) {
	c := newMMC5Console(t)
	ppu := c.PPU
	cpuWrite(c, 0x5104, 2) // ExRAM as plain RAM, to fill it
	cpuWrite(c, 0x5C00, 0x5A)
	if got := cpuRead(c, 0x5C00); got != 0x5A {
		t.Errorf("ExRAM reads %02X, want 5A", got)
	}
	cpuWrite(c, 0x5104, 0)
	cpuWrite(c, 0x5105, 0xE4) // $2000: CIRAM 0, $2400: CIRAM 1, $2800: ExRAM, $2C00: fill
	cpuWrite(c, 0x5106, 0x77)
	cpuWrite(c, 0x5107, 2)
	atDot(c, 245, 0)
	ppu.Write(0x2001, 0x11)
	ppu.Write(0x2401, 0x22)
	if ppu.nameTableData[0x001] != 0x11 || ppu.nameTableData[0x401] != 0x22 {
		t.Error("CIRAM pages not mapped as set")
	}
	if got := ppu.Read(0x2800); got != 0x5A {
		t.Errorf("ExRAM nametable reads %02X, want 5A", got)
	}
	if got := ppu.Read(0x2C05); got != 0x77 {
		t.Errorf("fill tile reads %02X, want 77", got)
	}
	if got := ppu.Read(0x2FC1); got != 0xAA {
		t.Errorf("fill attribute reads %02X, want AA", got)
	}
	if got := cpuRead(c, 0x5C00); got == 0x5A {
		t.Error("ExRAM readable by the CPU in mode 0")
	}
}

func TestMMC5ExtendedAttributes(t *testing.T) {
	c := newMMC5Console(t)
	cpuWrite(c, 0x5104, 2)
	cpuWrite(c, 0x5C05, 0xC3) // palette 3, 4 KiB CHR bank 3
	cpuWrite(c, 0x5104, 1)
	cpuWrite(c, 0x2001, 0x18)
	atDot(c, 10, 1)
	c.PPU.Read(0x2005) // nametable byte of tile 5
	atDot(c, 10, 3)
	if got := c.PPU.Read(0x23C1); got != 0xFF {
		t.Errorf("attribute reads %02X, want FF (palette 3)", got)
	}
	atDot(c, 10, 5)
	if got := c.Mapper.Read(0x0010); got != 12 {
		t.Errorf("pattern comes from 1 KiB bank %d, want 12 (4 KiB bank 3)", got)
	}
}

func TestMMC5Split(t *testing.T) {
	c := newMMC5Console(t)
	cpuWrite(c, 0x5104, 2)
	cpuWrite(c, 0x5C00+2*32+2, 0x99) // split row 2, column 2
	cpuWrite(c, 0x5104, 0)
	cpuWrite(c, 0x5200, 0x80|4) // left split, 4 tiles wide
	cpuWrite(c, 0x5202, 5)      // split CHR: 4 KiB bank 5
	cpuWrite(c, 0x2001, 0x18)
	c.PPU.nameTableData[0x010] = 0x33
	atDot(c, 16, 1) // tile 2 of line 16: in the split, row 2
	if got := c.PPU.Read(0x2010); got != 0x99 {
		t.Errorf("split tile reads %02X, want 99", got)
	}
	atDot(c, 16, 5)
	if got := c.Mapper.Read(0x0010); got != 20 {
		t.Errorf("split pattern from 1 KiB bank %d, want 20 (4 KiB bank 5)", got)
	}
	atDot(c, 16, 33) // tile 6: outside the split
	if got := c.PPU.Read(0x2010); got != 0x33 {
		t.Errorf("tile outside the split reads %02X, want 33", got)
	}
}

func TestMMC5Multiplier(t *testing.T) {
	c := newMMC5Console(t)
	cpuWrite(c, 0x5205, 200)
	cpuWrite(c, 0x5206, 250)
	if lo, hi := cpuRead(c, 0x5205), cpuRead(c, 0x5206); lo != 0x50 || hi != 0xC3 {
		t.Errorf("200*250 = %02X%02X, want C350", hi, lo)
	}
}

func TestMMC5ScanlineIRQ(t *testing.T) {
	c := newMMC5Console(t)
	c.StepFrame()
	cpuWrite(c, 0x2001, 0x18) // rendering on, NMI off
	cpuWrite(c, 0x5203, 100)
	cpuWrite(c, 0x5204, 0x80)
	c.StepFrame()
	c.StepFrame()
	cpuRead(c, 0x5204) // acknowledge the IRQ of the frames run so far
	for c.PPU.ScanLine != 50 {
		c.Step()
	}
	for range 100000 {
		if c.CPU.mapperIRQ {
			break
		}
		c.Step()
	}
	if !c.CPU.mapperIRQ {
		t.Fatal("no IRQ")
	}
	if c.PPU.ScanLine != 100 || c.PPU.Cycle > 12 {
		t.Errorf("IRQ at line %d dot %d, want line 100 near dot 4", c.PPU.ScanLine, c.PPU.Cycle)
	}
	if got := cpuRead(c, 0x5204); got != 0xC0 {
		t.Errorf("$5204 reads %02X, want C0 (pending, in frame)", got)
	}
	if c.CPU.mapperIRQ || cpuRead(c, 0x5204) != 0x40 {
		t.Error("reading $5204 did not acknowledge the IRQ")
	}
	for c.PPU.ScanLine != 245 {
		c.Step()
	}
	if got := cpuRead(c, 0x5204); got != 0x00 {
		t.Errorf("$5204 in vblank reads %02X, want 00 (not in frame)", got)
	}
}
