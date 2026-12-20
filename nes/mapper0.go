package nes

// Mapper0 is NROM: 16 or 32 KiB of PRG ROM and 8 KiB of CHR, no banking.
type Mapper0 struct {
	board
}

func NewMapper0(console *Console) Mapper {
	return &Mapper0{newBoard(console)}
}
