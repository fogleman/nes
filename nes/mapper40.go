package nes

import "encoding/gob"

// Mapper40 is the NTDEC 2722 (SMB2j pirate): fixed 8 KiB PRG banks 6 at
// $6000, 4, 5 and 7, a switchable bank at $C000 and an IRQ 4096 CPU
// cycles after it is enabled.
type Mapper40 struct {
	board
	cycles int // CPU cycles since the IRQ was enabled, or -1 if disabled
}

func NewMapper40(console *Console) Mapper {
	m := &Mapper40{board: newBoard(console)}
	m.setPRG8(0, 4)
	m.setPRG8(1, 5)
	m.setPRG8(2, 0)
	m.setPRG8(3, 7)
	return m
}

func (m *Mapper40) Save(encoder *gob.Encoder) error {
	m.board.Save(encoder)
	return encoder.Encode(m.cycles)
}

func (m *Mapper40) Load(decoder *gob.Decoder) error {
	m.board.Load(decoder)
	return decoder.Decode(&m.cycles)
}

func (m *Mapper40) cpuCycle() {
	if m.cycles < 0 {
		return
	}
	m.cycles++
	if m.cycles == 4096 {
		m.cycles = 0
		m.console.CPU.triggerIRQ()
	}
}

func (m *Mapper40) Read(address uint16) byte {
	if address >= 0x6000 && address < 0x8000 {
		return m.PRG[bankOffset(6, 0x2000, len(m.PRG))+int(address&0x1FFF)]
	}
	return m.board.Read(address)
}

func (m *Mapper40) Write(address uint16, value byte) {
	switch {
	case address < 0x8000:
		m.board.Write(address, value)
	case address < 0xA000:
		m.cycles = -1
		m.console.CPU.clearIRQ()
	case address < 0xC000:
		m.cycles = 0
	case address >= 0xE000:
		m.setPRG8(2, int(value&7))
	}
}
