package nes

// Mapper11 is Color Dreams: 32 KiB PRG banks and 8 KiB CHR banks.
type Mapper11 struct {
	board
}

func NewMapper11(console *Console) Mapper {
	m := &Mapper11{newBoard(console)}
	m.setPRG32(0)
	return m
}

func (m *Mapper11) Write(address uint16, value byte) {
	if address >= 0x8000 {
		m.setPRG32(int(value & 3))
		m.setCHR8(int(value >> 4))
		return
	}
	m.board.Write(address, value)
}

// Mapper66 is GxROM: 32 KiB PRG banks and 8 KiB CHR banks.
type Mapper66 struct {
	board
}

func NewMapper66(console *Console) Mapper {
	m := &Mapper66{newBoard(console)}
	m.setPRG32(0)
	return m
}

func (m *Mapper66) Write(address uint16, value byte) {
	if address >= 0x8000 {
		m.setPRG32(int(value>>4) & 3)
		m.setCHR8(int(value & 3))
		return
	}
	m.board.Write(address, value)
}
