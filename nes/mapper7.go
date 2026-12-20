package nes

// Mapper7 is AxROM: a switchable 32 KiB PRG bank and one-screen mirroring.
type Mapper7 struct {
	board
}

func NewMapper7(console *Console) Mapper {
	m := &Mapper7{newBoard(console)}
	m.setPRG32(0)
	m.setMirror(MirrorSingle0)
	return m
}

func (m *Mapper7) Write(address uint16, value byte) {
	if address >= 0x8000 {
		m.setPRG32(int(value & 7))
		if value&0x10 == 0 {
			m.setMirror(MirrorSingle0)
		} else {
			m.setMirror(MirrorSingle1)
		}
		return
	}
	m.board.Write(address, value)
}
