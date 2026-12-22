package nes

import "encoding/gob"

// Mapper24 is Konami's VRC6: a 16 KiB and an 8 KiB PRG bank, eight 1 KiB
// CHR banks, a scanline/cycle IRQ counter and a sound chip with two pulse
// channels and a sawtooth. Mapper 24 is the VRC6a (Akumajou Densetsu);
// mapper 26 is the VRC6b (Madara, Esper Dream 2), whose register lines A0
// and A1 are swapped.
// https://www.nesdev.org/wiki/VRC6
type Mapper24 struct {
	board
	swapped bool // mapper 26
	s       vrc6State
}

// vrc6State is the VRC6's registers, for save states (exported for gob).
type vrc6State struct {
	PRG16, PRG8 byte
	CHR         [8]byte
	Control     byte // $B003
	IRQ         vrcIRQ
	Audio       vrc6Audio
}

func NewMapper24(console *Console, swapped bool) Mapper {
	m := &Mapper24{board: newBoard(console), swapped: swapped}
	m.s.Audio.Pulse1.Step, m.s.Audio.Pulse2.Step = 15, 15
	m.update()
	return m
}

func (m *Mapper24) Save(encoder *gob.Encoder) error {
	m.board.Save(encoder)
	return encoder.Encode(m.s)
}

func (m *Mapper24) Load(decoder *gob.Decoder) error {
	m.board.Load(decoder)
	// gob leaves out zero fields: start from a clean state
	m.s = vrc6State{}
	err := decoder.Decode(&m.s)
	m.update()
	return err
}

// update maps the banks and sets the mirroring from the registers.
func (m *Mapper24) update() {
	m.setPRG16(0, int(m.s.PRG16&0x0F))
	m.setPRG8(2, int(m.s.PRG8&0x1F))
	m.setPRG8(3, -1)
	for i, bank := range m.s.CHR {
		m.setCHR1(i, int(bank))
	}
	// the mirroring as the games use it: CHR mode 0 with bit 5 set
	switch m.s.Control >> 2 & 3 {
	case 0:
		m.setMirror(MirrorVertical)
	case 1:
		m.setMirror(MirrorHorizontal)
	case 2:
		m.setMirror(MirrorSingle0)
	case 3:
		m.setMirror(MirrorSingle1)
	}
	ram := m.s.Control&0x80 != 0
	m.setWRAMEnabled(ram, ram)
}

func (m *Mapper24) Write(address uint16, value byte) {
	if address < 0x8000 {
		m.board.Write(address, value)
		return
	}
	register := address & 3
	if m.swapped {
		register = register>>1 | register&1<<1
	}
	switch address & 0xF000 {
	case 0x8000:
		m.s.PRG16 = value
	case 0x9000, 0xA000:
		m.s.Audio.write(address, register, value)
		return
	case 0xB000:
		if register == 3 {
			m.s.Control = value
		} else {
			m.s.Audio.write(address, register, value)
			return
		}
	case 0xC000:
		m.s.PRG8 = value
	case 0xD000:
		m.s.CHR[register] = value
	case 0xE000:
		m.s.CHR[4+register] = value
	case 0xF000:
		m.s.IRQ.write(m.console.CPU, register, value)
		return
	}
	m.update()
}

func (m *Mapper24) cpuCycle() {
	m.s.IRQ.clock(m.console.CPU)
	m.s.Audio.clock()
}

func (m *Mapper24) audioOutput() float32 {
	return m.s.Audio.output()
}

// vrcIRQ is the IRQ counter of Konami's VRC4, VRC6 and VRC7: an 8-bit
// counter that counts up from a latch and raises the IRQ when it
// overflows, clocked every CPU cycle or, in scanline mode, by a prescaler
// that approximates a scanline (341 PPU dots: 113 2/3 CPU cycles).
// https://www.nesdev.org/wiki/VRC_IRQ
type vrcIRQ struct {
	Latch          byte
	Counter        byte
	Prescaler      int
	Enabled        bool
	EnableAfterAck bool
	CycleMode      bool
}

// write handles the three IRQ registers: latch, control and acknowledge.
func (q *vrcIRQ) write(cpu *CPU, register uint16, value byte) {
	switch register {
	case 0:
		q.Latch = value
	case 1:
		q.EnableAfterAck = value&1 != 0
		q.Enabled = value&2 != 0
		q.CycleMode = value&4 != 0
		if q.Enabled {
			q.Counter = q.Latch
			q.Prescaler = 341
		}
		cpu.clearIRQ()
	case 2:
		q.Enabled = q.EnableAfterAck
		cpu.clearIRQ()
	}
}

func (q *vrcIRQ) clock(cpu *CPU) {
	if !q.Enabled {
		return
	}
	if !q.CycleMode {
		q.Prescaler -= 3
		if q.Prescaler > 0 {
			return
		}
		q.Prescaler += 341
	}
	if q.Counter == 0xFF {
		q.Counter = q.Latch
		cpu.triggerIRQ()
	} else {
		q.Counter++
	}
}
