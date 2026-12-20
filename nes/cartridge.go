package nes

import "encoding/gob"

type Cartridge struct {
	PRG     []byte // PRG-ROM banks
	CHR     []byte // CHR-ROM banks
	SRAM    []byte // Save RAM
	Mapper  byte   // mapper type
	Mirror  byte   // mirroring mode
	Battery byte   // battery present
	CHRRAM  bool   // CHR is RAM (the file has no CHR-ROM), so it is writable

	NES2      bool // the file has a NES 2.0 header
	Submapper byte // NES 2.0 submapper number

	// NameTables maps each of the four nametables to a 1 KiB page of
	// nametable memory when Mirror is MirrorCustom
	NameTables [4]byte
}

func NewCartridge(prg, chr []byte, mapper, mirror, battery byte) *Cartridge {
	sram := make([]byte, 0x2000)
	return &Cartridge{PRG: prg, CHR: chr, SRAM: sram, Mapper: mapper, Mirror: mirror, Battery: battery}
}

func (cartridge *Cartridge) Save(encoder *gob.Encoder) error {
	encoder.Encode(cartridge.PRG)
	encoder.Encode(cartridge.CHR)
	encoder.Encode(cartridge.SRAM)
	encoder.Encode(cartridge.Mirror)
	encoder.Encode(cartridge.NameTables)
	return nil
}

func (cartridge *Cartridge) Load(decoder *gob.Decoder) error {
	decoder.Decode(&cartridge.PRG)
	decoder.Decode(&cartridge.CHR)
	decoder.Decode(&cartridge.SRAM)
	decoder.Decode(&cartridge.Mirror)
	decoder.Decode(&cartridge.NameTables)
	return nil
}

// nameTableIndex returns the offset in nametable memory of a PPU address
// in $2000-$3EFF.
func (cartridge *Cartridge) nameTableIndex(address uint16) int {
	table := (address >> 10) & 3
	var page byte
	if cartridge.Mirror == MirrorCustom {
		page = cartridge.NameTables[table]
	} else {
		page = byte(MirrorLookup[cartridge.Mirror][table])
	}
	return int(page&3)<<10 | int(address&0x3FF)
}
