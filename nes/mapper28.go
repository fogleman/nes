package nes

import "encoding/gob"

// Mapper28 is the Action 53 multicart mapper, which can act as NROM,
// CNROM, BNROM, UNROM (mappers 2 and 180) or AOROM within an outer bank.
// https://www.nesdev.org/wiki/Action_53_mapper
type Mapper28 struct {
	board
	selected byte // register selected by $5000: $00, $01, $80 or $81
	chrBank  byte // $00
	inner    byte // $01
	mode     byte // $80
	outer    byte // $81
}

func NewMapper28(console *Console) Mapper {
	m := &Mapper28{board: newBoard(console)}
	// power on with the last 16 KiB at $C000
	m.mode = 0x0F
	m.outer = 0xFF
	m.update()
	return m
}

func (m *Mapper28) Save(encoder *gob.Encoder) error {
	m.board.Save(encoder)
	encoder.Encode(m.selected)
	encoder.Encode(m.chrBank)
	encoder.Encode(m.inner)
	encoder.Encode(m.mode)
	return encoder.Encode(m.outer)
}

func (m *Mapper28) Load(decoder *gob.Decoder) error {
	m.board.Load(decoder)
	decoder.Decode(&m.selected)
	decoder.Decode(&m.chrBank)
	decoder.Decode(&m.inner)
	decoder.Decode(&m.mode)
	return decoder.Decode(&m.outer)
}

func (m *Mapper28) Write(address uint16, value byte) {
	switch {
	case address >= 0x5000 && address < 0x6000:
		m.selected = value & 0x81
		return
	case address < 0x8000:
		m.board.Write(address, value)
		return
	}
	// in one-screen modes, bit 4 of the user registers sets the screen
	oneScreen := m.mode&2 == 0
	switch m.selected {
	case 0x00:
		m.chrBank = value & 3
		if oneScreen {
			m.mode = m.mode&^1 | (value>>4)&1
		}
	case 0x01:
		m.inner = value & 0x0F
		if oneScreen {
			m.mode = m.mode&^1 | (value>>4)&1
		}
	case 0x80:
		m.mode = value & 0x3F
	case 0x81:
		m.outer = value
	}
	m.update()
}

func (m *Mapper28) update() {
	switch m.mode & 3 {
	case 0:
		m.setMirror(MirrorSingle0)
	case 1:
		m.setMirror(MirrorSingle1)
	case 2:
		m.setMirror(MirrorVertical)
	case 3:
		m.setMirror(MirrorHorizontal)
	}
	m.setCHR8(int(m.chrBank))
	m.setPRG16(0, m.prgBank(0))
	m.setPRG16(1, m.prgBank(1))
}

// prgBank returns the 16 KiB bank for $8000 (a14 = 0) or $C000 (a14 = 1).
func (m *Mapper28) prgBank(a14 int) int {
	outer := int(m.outer) << 1
	prgMode := int(m.mode>>2) & 3
	mask := 2<<((m.mode>>4)&3) - 1 // inner bits within the outer bank
	switch {
	case prgMode < 2: // 32 KiB
		return outer&^mask | (int(m.inner)<<1|a14)&mask
	case prgMode&1 == a14: // the fixed half: as in 32 KiB mode with a 32 KiB outer bank
		return outer | a14
	default: // the switchable half
		return outer&^mask | int(m.inner)&mask
	}
}
