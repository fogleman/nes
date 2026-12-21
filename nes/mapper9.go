package nes

import "encoding/gob"

// Mapper9 is the MMC2 (Punch-Out!!), and with mmc4 set mapper 10, the
// MMC4. Each pattern table has two 4 KiB CHR banks, chosen by a latch
// that the PPU sets by fetching tile $FD or $FE.
// https://www.nesdev.org/wiki/MMC2
type Mapper9 struct {
	board
	mmc4    bool
	chr     [4]byte // banks for $0000/FD, $0000/FE, $1000/FD, $1000/FE
	latches [2]byte // $FD or $FE, per pattern table
}

func NewMapper9(console *Console, mmc4 bool) Mapper {
	m := &Mapper9{board: newBoard(console), mmc4: mmc4}
	m.latches = [2]byte{0xFE, 0xFE}
	if mmc4 {
		m.setPRG16(0, 0)
		m.setPRG16(1, -1)
	} else {
		m.setPRG8(0, 0)
		m.setPRG8(1, -3)
		m.setPRG8(2, -2)
		m.setPRG8(3, -1)
	}
	m.updateCHR()
	return m
}

func (m *Mapper9) Save(encoder *gob.Encoder) error {
	m.board.Save(encoder)
	encoder.Encode(m.chr)
	return encoder.Encode(m.latches)
}

func (m *Mapper9) Load(decoder *gob.Decoder) error {
	m.board.Load(decoder)
	decoder.Decode(&m.chr)
	return decoder.Decode(&m.latches)
}

func (m *Mapper9) updateCHR() {
	for table := range 2 {
		bank := m.chr[table*2]
		if m.latches[table] == 0xFE {
			bank = m.chr[table*2+1]
		}
		m.setCHR4(table, int(bank))
	}
}

func (m *Mapper9) peekCHR(address uint16) byte {
	return m.board.Read(address)
}

func (m *Mapper9) Read(address uint16) byte {
	value := m.board.Read(address)
	if address >= 0x2000 {
		return value
	}
	// the latch changes after the fetch, so tiles $FD and $FE are drawn
	// with the old bank. The MMC2's first latch reacts to one address,
	// the others to the 8 bytes of the tile's second bit plane.
	tile := address & 0x0FF8
	exact := address&0x0FFF == 0x0FD8 || address&0x0FFF == 0x0FE8
	if address < 0x1000 && !m.mmc4 && !exact {
		return value
	}
	switch tile {
	case 0x0FD8:
		m.latches[address>>12] = 0xFD
		m.updateCHR()
	case 0x0FE8:
		m.latches[address>>12] = 0xFE
		m.updateCHR()
	}
	return value
}

func (m *Mapper9) Write(address uint16, value byte) {
	switch {
	case address < 0xA000:
		m.board.Write(address, value)
	case address < 0xB000:
		if m.mmc4 {
			m.setPRG16(0, int(value&0x0F))
		} else {
			m.setPRG8(0, int(value&0x0F))
		}
	case address < 0xF000:
		m.chr[(address-0xB000)>>12] = value & 0x1F
		m.updateCHR()
	default:
		if value&1 == 0 {
			m.setMirror(MirrorVertical)
		} else {
			m.setMirror(MirrorHorizontal)
		}
	}
}
