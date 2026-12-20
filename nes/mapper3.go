package nes

// Mapper3 is CNROM: fixed PRG and a switchable 8 KiB CHR bank.
type Mapper3 struct {
	board
}

func NewMapper3(console *Console) Mapper {
	return &Mapper3{newBoard(console)}
}

func (m *Mapper3) Write(address uint16, value byte) {
	if address >= 0x8000 {
		m.setCHR8(int(value))
		return
	}
	m.board.Write(address, value)
}
