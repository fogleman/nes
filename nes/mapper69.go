package nes

import "encoding/gob"

// Mapper69 is the Sunsoft FME-7 and 5A/5B: four 8 KiB PRG banks (the one
// at $6000 may be RAM), eight 1 KiB CHR banks and a CPU-cycle IRQ counter.
// The 5B adds a sound chip (Gimmick!); the FME-7 and 5A ignore its
// registers, so it is always emulated: those games never write them.
// https://www.nesdev.org/wiki/Sunsoft_FME-7
type Mapper69 struct {
	board
	command    byte
	prg6000    byte // command 8: bank at $6000, RAM select and RAM enable
	irqEnable  bool
	irqCounter bool // counter decrements
	counter    uint16
	audio      sunsoftAudio
}

func NewMapper69(console *Console) Mapper {
	m := &Mapper69{board: newBoard(console), audio: newSunsoftAudio()}
	m.setPRG8(3, -1)
	return m
}

func (m *Mapper69) Save(encoder *gob.Encoder) error {
	m.board.Save(encoder)
	encoder.Encode(m.command)
	encoder.Encode(m.prg6000)
	encoder.Encode(m.irqEnable)
	encoder.Encode(m.irqCounter)
	return encoder.Encode(m.counter)
}

func (m *Mapper69) Load(decoder *gob.Decoder) error {
	m.board.Load(decoder)
	decoder.Decode(&m.command)
	decoder.Decode(&m.prg6000)
	decoder.Decode(&m.irqEnable)
	decoder.Decode(&m.irqCounter)
	return decoder.Decode(&m.counter)
}

// saveExtra and loadExtra save the sound chip, which came after the end
// marker of save states.
func (m *Mapper69) saveExtra(encoder *gob.Encoder) error {
	return encoder.Encode(m.audio)
}

func (m *Mapper69) loadExtra(decoder *gob.Decoder) error {
	// gob leaves out zero fields: start from a clean state
	m.audio = sunsoftAudio{}
	return decoder.Decode(&m.audio)
}

func (m *Mapper69) cpuCycle() {
	m.audio.clock()
	if !m.irqCounter {
		return
	}
	m.counter--
	if m.counter == 0xFFFF && m.irqEnable {
		m.console.CPU.triggerIRQ()
	}
}

func (m *Mapper69) audioOutput() float32 {
	return m.audio.output()
}

func (m *Mapper69) Read(address uint16) byte {
	if address >= 0x6000 && address < 0x8000 && m.prg6000&0x40 == 0 {
		// ROM at $6000
		bank := bankOffset(int(m.prg6000&0x3F), 0x2000, len(m.PRG))
		return m.PRG[bank+int(address&0x1FFF)]
	}
	return m.board.Read(address)
}

func (m *Mapper69) Write(address uint16, value byte) {
	switch {
	case address < 0x8000:
		if address < 0x6000 || m.prg6000&0x40 != 0 {
			m.board.Write(address, value)
		}
	case address < 0xA000:
		m.command = value & 0x0F
	case address < 0xC000:
		m.writeParameter(value)
	default:
		m.audio.write(address, value)
	}
}

func (m *Mapper69) writeParameter(value byte) {
	switch c := m.command; {
	case c < 8:
		m.setCHR1(int(c), int(value))
	case c == 8:
		m.prg6000 = value
		m.setWRAM8(int(value & 0x3F))
		// RAM selected but disabled is open bus
		enabled := value&0xC0 == 0xC0
		m.setWRAMEnabled(enabled, enabled)
	case c < 0x0C:
		m.setPRG8(int(c-9), int(value&0x3F))
	case c == 0x0C:
		switch value & 3 {
		case 0:
			m.setMirror(MirrorVertical)
		case 1:
			m.setMirror(MirrorHorizontal)
		case 2:
			m.setMirror(MirrorSingle0)
		case 3:
			m.setMirror(MirrorSingle1)
		}
	case c == 0x0D:
		m.irqEnable = value&1 != 0
		m.irqCounter = value&0x80 != 0
		m.console.CPU.clearIRQ()
	case c == 0x0E:
		m.counter = m.counter&0xFF00 | uint16(value)
	case c == 0x0F:
		m.counter = m.counter&0x00FF | uint16(value)<<8
	}
}
