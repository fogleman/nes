package nes

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

const iNESFileMagic = 0x1a53454e

type iNESFileHeader struct {
	Magic    uint32  // iNES magic number
	NumPRG   byte    // number of PRG-ROM banks (16KB each)
	NumCHR   byte    // number of CHR-ROM banks (8KB each)
	Control1 byte    // control bits
	Control2 byte    // control bits
	NumRAM   byte    // iNES: PRG-RAM size (x 8KB); NES 2.0: mapper/submapper
	ROMSize  byte    // NES 2.0: upper bits of the PRG and CHR ROM sizes
	RAMSize  byte    // NES 2.0: PRG RAM and PRG NVRAM (battery) size shifts
	CHRRAM   byte    // NES 2.0: CHR RAM and CHR NVRAM size shifts
	_        [4]byte // unused padding
}

// nes2Size decodes a NES 2.0 RAM size shift: 0 is none, otherwise 64 << n.
func nes2Size(shift byte) int {
	if shift == 0 {
		return 0
	}
	return 64 << shift
}

// LoadNESFile reads an iNES file (.nes) and returns a Cartridge on success.
// http://wiki.nesdev.com/w/index.php/INES
// http://nesdev.com/NESDoc.pdf (page 28)
func LoadNESFile(path string) (*Cartridge, error) {
	// open file
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	// read file header
	header := iNESFileHeader{}
	if err := binary.Read(file, binary.LittleEndian, &header); err != nil {
		return nil, err
	}

	// verify header magic number
	if header.Magic != iNESFileMagic {
		return nil, errors.New("invalid .nes file")
	}

	// NES 2.0 headers have bits 2-3 of byte 7 = 10
	// https://www.nesdev.org/wiki/NES_2.0
	nes2 := header.Control2&0x0C == 0x08

	// mapper type
	mapper1 := header.Control1 >> 4
	mapper2 := header.Control2 >> 4
	mapper := mapper1 | mapper2<<4
	var submapper byte
	if nes2 {
		if header.NumRAM&0x0F != 0 {
			return nil, fmt.Errorf("unsupported mapper: %d", int(header.NumRAM&0x0F)<<8|int(mapper))
		}
		submapper = header.NumRAM >> 4
	}

	// mirroring type: bit 3 selects four-screen VRAM on the cartridge
	mirror := byte(MirrorHorizontal)
	if header.Control1&1 == 1 {
		mirror = MirrorVertical
	}
	if header.Control1&8 == 8 {
		mirror = MirrorFour
	}

	// battery-backed RAM
	battery := (header.Control1 >> 1) & 1

	// read trainer if present (unused)
	if header.Control1&4 == 4 {
		trainer := make([]byte, 512)
		if _, err := io.ReadFull(file, trainer); err != nil {
			return nil, err
		}
	}

	numPRG, numCHR := int(header.NumPRG), int(header.NumCHR)
	if nes2 {
		if header.ROMSize&0x0F == 0x0F || header.ROMSize>>4 == 0x0F {
			return nil, errors.New("unsupported NES 2.0 ROM size")
		}
		numPRG |= int(header.ROMSize&0x0F) << 8
		numCHR |= int(header.ROMSize>>4) << 8
	}

	// read prg-rom bank(s)
	prg := make([]byte, numPRG*16384)
	if _, err := io.ReadFull(file, prg); err != nil {
		return nil, err
	}

	// read chr-rom bank(s)
	chr := make([]byte, numCHR*8192)
	if _, err := io.ReadFull(file, chr); err != nil {
		return nil, err
	}

	// provide chr-ram if there is no chr-rom: 8 KiB, or the size given
	// in a NES 2.0 header
	if numCHR == 0 {
		size := 8192
		if nes2 {
			if n := nes2Size(header.CHRRAM&0x0F) + nes2Size(header.CHRRAM>>4); n != 0 {
				size = n
			}
		}
		chr = make([]byte, size)
	}

	// success
	cartridge := NewCartridge(prg, chr, mapper, mirror, battery)
	cartridge.CHRRAM = numCHR == 0
	cartridge.NES2 = nes2
	cartridge.Submapper = submapper
	if nes2 {
		// PRG RAM size from the header; it may have none
		size := nes2Size(header.RAMSize&0x0F) + nes2Size(header.RAMSize>>4)
		cartridge.SRAM = make([]byte, size)
	}
	return cartridge, nil
}
