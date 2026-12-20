package nes

import "encoding/gob"

// board holds what most cartridge boards have in common: PRG ROM mapped in
// 8 KiB windows at CPU $8000-$FFFF, CHR mapped in 1 KiB windows at PPU
// $0000-$1FFF, and an 8 KiB window of PRG RAM at CPU $6000-$7FFF. Mappers
// embed it, decode their registers and set the windows with the set*
// methods. Bank numbers wrap around the memory's size, and negative bank
// numbers count from the end (-1 is the last bank).
type board struct {
	*Cartridge
	console *Console

	prg       [4]int // offsets into PRG of the windows at $8000, $A000, $C000, $E000
	chr       [8]int // offsets into CHR of the 1 KiB windows
	wram      int    // offset into SRAM of the window at $6000
	wramRead  bool   // PRG RAM enabled for reading
	wramWrite bool   // PRG RAM enabled for writing
}

// newBoard maps the first 16 KiB of PRG at $8000, the last at $C000, the
// first 8 KiB of CHR and the first 8 KiB of PRG RAM, enabled.
func newBoard(console *Console) board {
	b := board{Cartridge: console.Cartridge, console: console}
	b.setPRG16(0, 0)
	b.setPRG16(1, -1)
	b.setCHR8(0)
	b.wramRead, b.wramWrite = true, true
	return b
}

// bankOffset returns the offset of a bank of the given size in a memory of
// the given total size.
func bankOffset(bank, size, total int) int {
	n := total / size
	if n == 0 {
		return 0
	}
	bank %= n
	if bank < 0 {
		bank += n
	}
	return bank * size
}

func (b *board) setPRG8(slot, bank int) {
	b.prg[slot] = bankOffset(bank, 0x2000, len(b.PRG))
}

func (b *board) setPRG16(slot, bank int) {
	b.setPRG8(slot*2, bank*2)
	b.setPRG8(slot*2+1, bank*2+1)
}

func (b *board) setPRG32(bank int) {
	b.setPRG16(0, bank*2)
	b.setPRG16(1, bank*2+1)
}

func (b *board) setCHR1(slot, bank int) {
	b.chr[slot] = bankOffset(bank, 0x400, len(b.CHR))
}

func (b *board) setCHR2(slot, bank int) {
	b.setCHR1(slot*2, bank*2)
	b.setCHR1(slot*2+1, bank*2+1)
}

func (b *board) setCHR4(slot, bank int) {
	b.setCHR2(slot*2, bank*2)
	b.setCHR2(slot*2+1, bank*2+1)
}

func (b *board) setCHR8(bank int) {
	b.setCHR4(0, bank*2)
	b.setCHR4(1, bank*2+1)
}

func (b *board) setWRAM8(bank int) {
	b.wram = bankOffset(bank, 0x2000, len(b.SRAM))
}

func (b *board) setWRAMEnabled(read, write bool) {
	b.wramRead, b.wramWrite = read, write
}

// setMirror sets one of the fixed nametable arrangements.
func (b *board) setMirror(mode byte) {
	b.Mirror = mode
}

// setNameTables maps each of the four nametables to one of the console's
// two (or the cartridge's four) 1 KiB nametable pages.
func (b *board) setNameTables(t0, t1, t2, t3 byte) {
	b.Mirror = MirrorCustom
	b.NameTables = [4]byte{t0, t1, t2, t3}
}

func (b *board) readCHR(address uint16) byte {
	return b.CHR[b.chr[address>>10]+int(address&0x3FF)]
}

func (b *board) writeCHR(address uint16, value byte) {
	if b.CHRRAM { // CHR ROM is read-only
		b.CHR[b.chr[address>>10]+int(address&0x3FF)] = value
	}
}

func (b *board) readPRG(address uint16) byte {
	return b.PRG[b.prg[(address-0x8000)>>13]+int(address&0x1FFF)]
}

// openBus is what the CPU reads where nothing drives the data bus.
func (b *board) openBus() byte {
	return b.console.CPU.bus
}

func (b *board) readWRAM(address uint16) byte {
	if !b.wramRead || len(b.SRAM) == 0 {
		return b.openBus()
	}
	return b.SRAM[(b.wram+int(address&0x1FFF))%len(b.SRAM)]
}

func (b *board) writeWRAM(address uint16, value byte) {
	if b.wramWrite && len(b.SRAM) != 0 {
		b.SRAM[(b.wram+int(address&0x1FFF))%len(b.SRAM)] = value
	}
}

// Read handles PPU reads of $0000-$1FFF and CPU reads of $4020-$FFFF.
func (b *board) Read(address uint16) byte {
	switch {
	case address < 0x2000:
		return b.readCHR(address)
	case address >= 0x8000:
		return b.readPRG(address)
	case address >= 0x6000:
		return b.readWRAM(address)
	}
	return b.openBus()
}

// Write handles CHR and PRG RAM writes. Mappers decode their registers
// first and pass everything else here.
func (b *board) Write(address uint16, value byte) {
	switch {
	case address < 0x2000:
		b.writeCHR(address, value)
	case address >= 0x6000 && address < 0x8000:
		b.writeWRAM(address, value)
	}
}

func (b *board) Step() {
}

func (b *board) Save(encoder *gob.Encoder) error {
	encoder.Encode(b.prg)
	encoder.Encode(b.chr)
	encoder.Encode(b.wram)
	encoder.Encode(b.wramRead)
	return encoder.Encode(b.wramWrite)
}

func (b *board) Load(decoder *gob.Decoder) error {
	decoder.Decode(&b.prg)
	decoder.Decode(&b.chr)
	decoder.Decode(&b.wram)
	decoder.Decode(&b.wramRead)
	return decoder.Decode(&b.wramWrite)
}
