package nes

// Mapper34 is two unrelated boards: BNROM (32 KiB PRG banks, CHR RAM) and
// NINA-001 (32 KiB PRG banks and two 4 KiB CHR banks, with registers on
// top of PRG RAM at $7FFD-$7FFF). NES 2.0 submapper 1 is NINA-001 and 2 is
// BNROM; otherwise more than 8 KiB of CHR means NINA-001.
type Mapper34 struct {
	board
	nina bool
}

func NewMapper34(console *Console) Mapper {
	m := &Mapper34{board: newBoard(console)}
	c := console.Cartridge
	m.nina = c.Submapper == 1 || (c.Submapper == 0 && len(c.CHR) > 0x2000)
	m.setPRG32(0)
	return m
}

func (m *Mapper34) Write(address uint16, value byte) {
	switch {
	case !m.nina && address >= 0x8000:
		m.setPRG32(int(value))
		return
	case m.nina && address == 0x7FFD:
		m.setPRG32(int(value & 1))
	case m.nina && address == 0x7FFE:
		m.setCHR4(0, int(value&0x0F))
	case m.nina && address == 0x7FFF:
		m.setCHR4(1, int(value&0x0F))
	}
	m.board.Write(address, value)
}

// Mapper78 is used by Holy Diver (NES 2.0 submapper 3, or an iNES header
// with the four-screen bit set), with H/V mirroring, and by Uchuusen -
// Cosmo Carrier, with one-screen mirroring: a switchable 16 KiB PRG bank
// at $8000 and 8 KiB CHR banks.
type Mapper78 struct {
	board
	holyDiver bool
}

func NewMapper78(console *Console) Mapper {
	m := &Mapper78{board: newBoard(console)}
	c := console.Cartridge
	m.holyDiver = c.Submapper == 3 || (!c.NES2 && c.Mirror == MirrorFour)
	if m.holyDiver {
		m.setMirror(MirrorHorizontal)
	} else {
		m.setMirror(MirrorSingle0)
	}
	return m
}

func (m *Mapper78) Write(address uint16, value byte) {
	if address < 0x8000 {
		m.board.Write(address, value)
		return
	}
	m.setPRG16(0, int(value&7))
	m.setCHR8(int(value >> 4))
	switch {
	case m.holyDiver && value&8 == 0:
		m.setMirror(MirrorHorizontal)
	case m.holyDiver:
		m.setMirror(MirrorVertical)
	case value&8 == 0:
		m.setMirror(MirrorSingle0)
	default:
		m.setMirror(MirrorSingle1)
	}
}
