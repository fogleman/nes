package nes

// Mapper2 is UxROM: a switchable 16 KiB PRG bank at $8000 and the last
// bank fixed at $C000.
type Mapper2 struct {
	board
}

func NewMapper2(console *Console) Mapper {
	return &Mapper2{newBoard(console)}
}

func (m *Mapper2) Write(address uint16, value byte) {
	if address >= 0x8000 {
		m.setPRG16(0, int(value))
		return
	}
	m.board.Write(address, value)
}

// Mapper180 is UNROM wired with AND logic (Crazy Climber): the first bank
// fixed at $8000 and a switchable bank at $C000.
type Mapper180 struct {
	board
}

func NewMapper180(console *Console) Mapper {
	m := &Mapper180{newBoard(console)}
	m.setPRG16(1, 0)
	return m
}

func (m *Mapper180) Write(address uint16, value byte) {
	if address >= 0x8000 {
		m.setPRG16(1, int(value&7))
		return
	}
	m.board.Write(address, value)
}
