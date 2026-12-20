package nes

import "encoding/gob"

// Mapper1 is the MMC1 (SxROM boards). Registers are written one bit at a
// time through a serial port at $8000-$FFFF.
// https://www.nesdev.org/wiki/MMC1
type Mapper1 struct {
	board
	shift     byte   // serial shift register; the 1 marks when it is full
	control   byte   // $8000: mirroring, PRG and CHR bank modes
	chr0      byte   // $A000: CHR bank 0 (and, on some boards, PRG/WRAM lines)
	chr1      byte   // $C000: CHR bank 1
	prgBank   byte   // $E000: PRG bank and WRAM disable
	lastWrite uint64 // CPU cycle of the last write to $8000-$FFFF
}

func NewMapper1(console *Console) Mapper {
	m := &Mapper1{board: newBoard(console)}
	m.shift = 0x10
	m.control = 0x0C // power on with the last PRG bank fixed at $C000
	m.update()
	return m
}

func (m *Mapper1) Save(encoder *gob.Encoder) error {
	m.board.Save(encoder)
	encoder.Encode(m.shift)
	encoder.Encode(m.control)
	encoder.Encode(m.chr0)
	encoder.Encode(m.chr1)
	encoder.Encode(m.prgBank)
	return encoder.Encode(m.lastWrite)
}

func (m *Mapper1) Load(decoder *gob.Decoder) error {
	m.board.Load(decoder)
	decoder.Decode(&m.shift)
	decoder.Decode(&m.control)
	decoder.Decode(&m.chr0)
	decoder.Decode(&m.chr1)
	decoder.Decode(&m.prgBank)
	return decoder.Decode(&m.lastWrite)
}

func (m *Mapper1) Write(address uint16, value byte) {
	if address < 0x8000 {
		m.board.Write(address, value)
		return
	}
	// the MMC1 ignores a write on the cycle after another one (the two
	// writes of a read-modify-write instruction count once)
	cycle := m.console.CPU.Cycles
	consecutive := cycle == m.lastWrite+1
	m.lastWrite = cycle
	if value&0x80 != 0 {
		m.shift = 0x10
		m.control |= 0x0C
		m.update()
		return
	}
	if consecutive {
		return
	}
	full := m.shift&1 == 1
	m.shift = m.shift>>1 | (value&1)<<4
	if !full {
		return
	}
	switch {
	case address < 0xA000:
		m.control = m.shift
	case address < 0xC000:
		m.chr0 = m.shift
	case address < 0xE000:
		m.chr1 = m.shift
	default:
		m.prgBank = m.shift
	}
	m.shift = 0x10
	m.update()
}

func (m *Mapper1) update() {
	switch m.control & 3 {
	case 0:
		m.setMirror(MirrorSingle0)
	case 1:
		m.setMirror(MirrorSingle1)
	case 2:
		m.setMirror(MirrorVertical)
	case 3:
		m.setMirror(MirrorHorizontal)
	}

	if m.control&0x10 == 0 { // 8 KiB CHR mode
		m.setCHR8(int(m.chr0 >> 1))
	} else {
		m.setCHR4(0, int(m.chr0))
		m.setCHR4(1, int(m.chr1))
	}

	// 512 KiB boards (SUROM, SXROM) use CHR bank bit 4 as PRG A18, for
	// the whole $8000-$FFFF range
	outer := 0
	if len(m.PRG) > 0x40000 {
		outer = int(m.chr0 & 0x10)
	}
	bank := int(m.prgBank & 0x0F)
	switch (m.control >> 2) & 3 {
	case 0, 1: // 32 KiB
		m.setPRG16(0, outer|bank&^1)
		m.setPRG16(1, outer|bank|1)
	case 2: // first bank fixed at $8000
		m.setPRG16(0, outer)
		m.setPRG16(1, outer|bank)
	case 3: // last bank fixed at $C000
		m.setPRG16(0, outer|bank)
		m.setPRG16(1, outer|0x0F)
	}

	// 16 KiB (SOROM) and 32 KiB (SXROM) of PRG RAM are banked by CHR bank
	// bits 3 and 3-2
	switch len(m.SRAM) {
	case 0x8000:
		m.setWRAM8(int(m.chr0>>2) & 3)
	case 0x4000:
		m.setWRAM8(int(m.chr0>>3) & 1)
	default:
		m.setWRAM8(0)
	}

	// PRG bank bit 4 disables PRG RAM (MMC1B); SNROM also disables it
	// with CHR bank bit 4
	enabled := m.prgBank&0x10 == 0
	snrom := m.CHRRAM && len(m.CHR) == 0x2000 && len(m.PRG) <= 0x40000 && len(m.SRAM) == 0x2000
	if snrom && m.chr0&0x10 != 0 {
		enabled = false
	}
	m.setWRAMEnabled(enabled, enabled)
}
