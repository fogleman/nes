package nes

// Mapper225 is a multicart board (52 Games, 64-in-1): the bank numbers,
// PRG mode and mirroring are taken from the address written to.
type Mapper225 struct {
	board
}

func NewMapper225(console *Console) Mapper {
	return &Mapper225{newBoard(console)}
}

func (m *Mapper225) Write(address uint16, value byte) {
	if address < 0x8000 {
		m.board.Write(address, value)
		return
	}
	a := int(address)
	high := (a >> 14) & 1
	m.setCHR8(a&0x3F | high<<6)
	prg := (a>>6)&0x3F | high<<6
	if (a>>12)&1 == 1 { // 16 KiB mode: the bank at both halves
		m.setPRG16(0, prg)
		m.setPRG16(1, prg)
	} else {
		m.setPRG16(0, prg)
		m.setPRG16(1, prg+1)
	}
	if (a>>13)&1 == 1 {
		m.setMirror(MirrorHorizontal)
	} else {
		m.setMirror(MirrorVertical)
	}
}
