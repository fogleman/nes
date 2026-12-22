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

	// A12 watching (not saved: it settles within a scanline)
	dots   uint64 // PPU dots since power-on
	a12    bool
	a12Low uint64 // dot on which A12 last went low
}

// a12Filter is how many PPU dots A12 must stay low before a rise clocks
// the counter. The MMC3 filters out the short drops between the pattern
// fetches of a scanline; this is about 3 CPU cycles.
const a12Filter = 10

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

// the A12 watcher, saved after the end marker
type mapper4Extra struct {
	Dots, A12Low uint64
	A12          bool
}

func (m *Mapper4) saveExtra(encoder *gob.Encoder) error {
	return encoder.Encode(mapper4Extra{m.dots, m.a12Low, m.a12})
}

func (m *Mapper4) loadExtra(decoder *gob.Decoder) error {
	var e mapper4Extra
	if err := decoder.Decode(&e); err != nil {
		return err
	}
	m.dots, m.a12Low, m.a12 = e.Dots, e.A12Low, e.A12
	return nil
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
	m.dots++
}

// ppuBus clocks the scanline counter when PPU A12 rises after being low
// for a while. With the usual setup (background tiles at $0000, sprites
// at $1000) that happens once per line, on the first sprite fetch.
func (m *Mapper4) ppuBus(address uint16) {
	high := address&0x1000 != 0
	switch {
	case high && !m.a12:
		if m.dots-m.a12Low >= a12Filter {
			m.clockCounter()
		}
	case !high && m.a12:
		m.a12Low = m.dots
	}
	m.a12 = high
}

// clockCounter is the MMC3's (revision B) counter clock: reload when zero
// (or after a $C001 write), else decrement, then raise the IRQ if it is
// zero and enabled.
func (m *Mapper4) clockCounter() {
	if m.counter == 0 {
		m.counter = m.reload
	} else {
		m.counter--
	}
	if m.counter == 0 && m.irqEnable {
		m.console.CPU.triggerIRQ()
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
