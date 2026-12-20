package nes

import "encoding/gob"

// Mapper4 is the MMC3 (TxROM boards), and with txsrom set mapper 118
// (TxSROM), where bit 7 of the CHR bank registers selects the nametable
// page instead of the mirroring register.
// https://www.nesdev.org/wiki/MMC3
type Mapper4 struct {
	board
	txsrom    bool
	protect   bool // honor PRG RAM protection ($A001); NES 2.0 headers only
	register  byte
	registers [8]byte
	prgMode   byte
	chrMode   byte
	reload    byte
	counter   byte
	irqEnable bool
}

func NewMapper4(console *Console, txsrom bool) Mapper {
	m := &Mapper4{board: newBoard(console), txsrom: txsrom}
	// MMC6 games (StarTropics) use $A001 differently and are mapper 4 in
	// iNES headers, so protection is only emulated for NES 2.0 headers
	m.protect = console.Cartridge.NES2
	m.registers = [8]byte{0, 2, 4, 5, 6, 7, 0, 1}
	m.update()
	return m
}

func (m *Mapper4) Save(encoder *gob.Encoder) error {
	m.board.Save(encoder)
	encoder.Encode(m.register)
	encoder.Encode(m.registers)
	encoder.Encode(m.prgMode)
	encoder.Encode(m.chrMode)
	encoder.Encode(m.reload)
	encoder.Encode(m.counter)
	return encoder.Encode(m.irqEnable)
}

func (m *Mapper4) Load(decoder *gob.Decoder) error {
	m.board.Load(decoder)
	decoder.Decode(&m.register)
	decoder.Decode(&m.registers)
	decoder.Decode(&m.prgMode)
	decoder.Decode(&m.chrMode)
	decoder.Decode(&m.reload)
	decoder.Decode(&m.counter)
	return decoder.Decode(&m.irqEnable)
}

func (m *Mapper4) Step() {
	ppu := m.console.PPU
	if ppu.Cycle != 280 { // TODO: this *should* be 260
		return
	}
	if ppu.ScanLine > 239 && ppu.ScanLine < 261 {
		return
	}
	if ppu.flagShowBackground == 0 && ppu.flagShowSprites == 0 {
		return
	}
	m.HandleScanLine()
}

func (m *Mapper4) HandleScanLine() {
	if m.counter == 0 {
		m.counter = m.reload
	} else {
		m.counter--
		if m.counter == 0 && m.irqEnable {
			m.console.CPU.triggerIRQ()
		}
	}
}

func (m *Mapper4) Write(address uint16, value byte) {
	if address < 0x8000 {
		m.board.Write(address, value)
		return
	}
	even := address&1 == 0
	switch {
	case address < 0xA000 && even: // bank select
		m.prgMode = (value >> 6) & 1
		m.chrMode = (value >> 7) & 1
		m.register = value & 7
		m.update()
	case address < 0xA000: // bank data
		m.registers[m.register] = value
		m.update()
	case address < 0xC000 && even: // mirroring
		if !m.txsrom && m.Mirror != MirrorFour {
			if value&1 == 0 {
				m.setMirror(MirrorVertical)
			} else {
				m.setMirror(MirrorHorizontal)
			}
		}
	case address < 0xC000: // PRG RAM enable and write protect
		if m.protect {
			enabled := value&0x80 != 0
			m.setWRAMEnabled(enabled, enabled && value&0x40 == 0)
		}
	case address < 0xE000 && even:
		m.reload = value
	case address < 0xE000:
		m.counter = 0
	case even:
		m.irqEnable = false
		m.console.CPU.clearIRQ()
	default:
		m.irqEnable = true
	}
}

func (m *Mapper4) update() {
	r := m.registers
	if m.prgMode == 0 {
		m.setPRG8(0, int(r[6]))
		m.setPRG8(2, -2)
	} else {
		m.setPRG8(0, -2)
		m.setPRG8(2, int(r[6]))
	}
	m.setPRG8(1, int(r[7]))
	m.setPRG8(3, -1)

	// the two 2 KiB banks (R0, R1) and four 1 KiB banks (R2-R5) swap
	// pattern tables in CHR mode 1
	low, high := 0, 4
	if m.chrMode == 1 {
		low, high = 4, 0
	}
	m.setCHR1(low+0, int(r[0]&0xFE))
	m.setCHR1(low+1, int(r[0]|1))
	m.setCHR1(low+2, int(r[1]&0xFE))
	m.setCHR1(low+3, int(r[1]|1))
	for i := range 4 {
		m.setCHR1(high+i, int(r[2+i]))
	}

	if m.txsrom {
		// each nametable uses bit 7 of the bank mapped at the same
		// offset in pattern table 0
		if m.chrMode == 0 {
			a, b := r[0]>>7, r[1]>>7
			m.setNameTables(a, a, b, b)
		} else {
			m.setNameTables(r[2]>>7, r[3]>>7, r[4]>>7, r[5]>>7)
		}
	}
}
