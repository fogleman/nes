package nes

import "encoding/gob"

// Mapper5 is the MMC5 (ExROM boards: Castlevania III, Just Breed, the
// Koei games). It has four PRG and four CHR banking modes, PRG RAM that
// can also be mapped into $8000-$DFFF, separate CHR banks for the
// background and 8x16 sprites, 1 KiB of internal RAM (ExRAM) usable as a
// nametable, as extended attributes (a CHR bank and palette per tile) or
// for a vertical split screen, a fill-mode nametable, a scanline IRQ and a
// multiplier, and a sound chip with two pulse channels and a PCM channel.
// https://www.nesdev.org/wiki/MMC5
type Mapper5 struct {
	*Cartridge
	console *Console
	s       mmc5State
	audio   mmc5Audio
}

// mmc5State is everything a save state needs (exported for gob).
type mmc5State struct {
	PRGMode, CHRMode byte
	RAMProtect       [2]byte
	ExRAMMode        byte
	NameTableMap     byte
	FillTile         byte
	FillColor        byte
	PRGRegs          [5]byte // $5113-$5117
	CHRRegs          [12]int // $5120-$512B, with the $5130 bits
	CHRHigh          byte    // $5130
	LastCHRSet       byte    // 0: $5120-$5127 written last, 1: $5128-$512B
	SplitControl     byte
	SplitScroll      byte
	SplitBank        byte
	IRQTarget        byte
	IRQEnable        bool
	IRQPending       bool
	InFrame          bool
	Scanline         byte
	Multiplicand     byte
	Multiplier       byte
	ExRAM            [1024]byte
	Sprite16         bool // $2000 bit 5, as the MMC5 saw it
	Substitutions    bool // $2001 bits 3-4 not both clear
	LastPPURead      int  // last PPU read address, or -1
	MatchCount       int  // consecutive identical nametable reads
	LineDetected     bool // three matching reads seen: the next read starts a line
	PPUReading       bool // a PPU read happened this CPU cycle
	IdleCycles       int  // CPU cycles without a PPU read
	LastTile         int  // ExRAM index of the last background tile fetched
	SplitTile        bool // the background tile being fetched is in the split
	SplitY           int  // split region row of that tile
	SplitColumn      int  // split region column of that tile
}

func NewMapper5(console *Console) Mapper {
	cart := console.Cartridge
	if !cart.NES2 {
		// iNES headers do not give the PRG RAM size: 64 KiB covers the
		// layouts of all boards
		cart.SRAM = make([]byte, 0x10000)
	}
	m := &Mapper5{Cartridge: cart, console: console}
	m.s.PRGMode = 3
	m.s.PRGRegs[4] = 0xFF
	m.s.ExRAMMode = 3
	m.s.LastPPURead = -1
	m.s.RAMProtect = [2]byte{1, 2}
	return m
}

func (m *Mapper5) Save(encoder *gob.Encoder) error {
	return encoder.Encode(m.s)
}

func (m *Mapper5) Load(decoder *gob.Decoder) error {
	// gob leaves out zero fields: decoding over the current state would
	// keep the current value of every field that was zero when saved
	m.s = mmc5State{}
	return decoder.Decode(&m.s)
}

func (m *Mapper5) Step() {
}

// ---- PRG

// prgBank returns, for a CPU address in $6000-$FFFF, the bank register
// value that maps it and the 8 KiB bank number within it, as a register
// value whose bit 7 selects ROM.
func (m *Mapper5) prgBank(address uint16) byte {
	r := &m.s.PRGRegs
	slot := int(address-0x6000) >> 13 // 0: $6000, 1: $8000 ... 4: $E000
	if slot == 0 {
		return r[0] & 0x7F // always RAM
	}
	i := byte(slot - 1) // 8 KiB slot within $8000-$FFFF
	switch m.s.PRGMode {
	case 0:
		return r[4]&0xFC | i | 0x80
	case 1:
		if i < 2 {
			return r[2]&0xFE | i&1
		}
		return r[4]&0xFE | i&1 | 0x80
	case 2:
		switch i {
		case 0, 1:
			return r[2]&0xFE | i&1
		case 2:
			return r[3]
		}
		return r[4] | 0x80
	}
	if i == 3 {
		return r[4] | 0x80
	}
	return r[1+i]
}

// ramOffset returns the offset in PRG RAM of an 8 KiB RAM bank, or -1 if
// no RAM answers to it. Bit 2 of the bank selects one of two chips on the
// real boards; the layouts follow the wiki's table per RAM size.
func (m *Mapper5) ramOffset(bank byte) int {
	size := len(m.SRAM)
	bank &= 0x0F
	switch size {
	case 0:
		return -1
	case 0x2000:
		if bank&4 != 0 {
			return -1
		}
		return 0
	case 0x4000:
		return int(bank>>2&1) * 0x2000
	case 0x8000:
		if bank&4 != 0 {
			return -1
		}
		return int(bank&3) * 0x2000
	}
	return int(bank) * 0x2000 % size
}

func (m *Mapper5) ramWritable() bool {
	return m.s.RAMProtect[0]&3 == 2 && m.s.RAMProtect[1]&3 == 1
}

func (m *Mapper5) readPRG(address uint16) byte {
	bank := m.prgBank(address)
	if bank&0x80 != 0 {
		offset := int(bank&0x7F) * 0x2000 % len(m.PRG)
		return m.PRG[offset+int(address&0x1FFF)]
	}
	offset := m.ramOffset(bank)
	if offset < 0 {
		return m.console.CPU.bus
	}
	return m.SRAM[offset+int(address&0x1FFF)]
}

func (m *Mapper5) writePRG(address uint16, value byte) {
	bank := m.prgBank(address)
	if bank&0x80 != 0 || !m.ramWritable() {
		return
	}
	if offset := m.ramOffset(bank); offset >= 0 {
		m.SRAM[offset+int(address&0x1FFF)] = value
	}
}

// ---- CPU registers

func (m *Mapper5) Read(address uint16) byte {
	switch {
	case address < 0x2000:
		m.ppuRead(address)
		return m.readCHR(address)
	case address >= 0x6000:
		if address == 0xFFFA || address == 0xFFFB {
			// the NMI vector is read: vblank started
			m.s.InFrame = false
			m.s.LastPPURead = -1
			m.s.Scanline = 0
			m.s.IRQPending = false
			m.updateIRQ()
		}
		value := m.readPRG(address)
		if m.audio.pcmRead && address >= 0x8000 && address < 0xC000 {
			m.audio.setPCM(value) // PCM read mode: the DAC takes what is read
		}
		return value
	case address >= 0x5C00:
		if m.s.ExRAMMode >= 2 {
			return m.s.ExRAM[address-0x5C00]
		}
	case address == 0x5204:
		var value byte
		if m.s.IRQPending {
			value |= 0x80
		}
		if m.s.InFrame {
			value |= 0x40
		}
		m.s.IRQPending = false
		m.updateIRQ()
		return value
	case address == 0x5015:
		return m.audio.readStatus()
	case address == 0x5205:
		return byte(uint16(m.s.Multiplicand) * uint16(m.s.Multiplier))
	case address == 0x5206:
		return byte(uint16(m.s.Multiplicand) * uint16(m.s.Multiplier) >> 8)
	}
	return m.console.CPU.bus
}

func (m *Mapper5) Write(address uint16, value byte) {
	switch {
	case address < 0x2000:
		if m.CHRRAM {
			m.CHR[m.chrOffset(address, m.s.LastCHRSet == 1 && m.s.Sprite16)] = value
		}
	case address >= 0x6000:
		m.writePRG(address, value)
	case address >= 0x5C00:
		switch m.s.ExRAMMode {
		case 0, 1:
			// writable only while rendering; otherwise 0 is written
			if !m.s.InFrame {
				value = 0
			}
			m.s.ExRAM[address-0x5C00] = value
		case 2:
			m.s.ExRAM[address-0x5C00] = value
		}
	case address <= 0x5015:
		m.audio.write(address, value)
	case address == 0x5100:
		m.s.PRGMode = value & 3
	case address == 0x5101:
		m.s.CHRMode = value & 3
	case address == 0x5102 || address == 0x5103:
		m.s.RAMProtect[address-0x5102] = value & 3
	case address == 0x5104:
		m.s.ExRAMMode = value & 3
	case address == 0x5105:
		m.s.NameTableMap = value
	case address == 0x5106:
		m.s.FillTile = value
	case address == 0x5107:
		m.s.FillColor = value & 3
	case address >= 0x5113 && address <= 0x5117:
		m.s.PRGRegs[address-0x5113] = value
	case address >= 0x5120 && address <= 0x512B:
		m.s.CHRRegs[address-0x5120] = int(value) | int(m.s.CHRHigh)<<8
		m.s.LastCHRSet = 0
		if address >= 0x5128 {
			m.s.LastCHRSet = 1
		}
	case address == 0x5130:
		m.s.CHRHigh = value & 3
	case address == 0x5200:
		m.s.SplitControl = value
	case address == 0x5201:
		m.s.SplitScroll = value
	case address == 0x5202:
		m.s.SplitBank = value
	case address == 0x5203:
		m.s.IRQTarget = value
	case address == 0x5204:
		m.s.IRQEnable = value&0x80 != 0
		m.updateIRQ()
	case address == 0x5205:
		m.s.Multiplicand = value
	case address == 0x5206:
		m.s.Multiplier = value
	}
}

// watchCPUWrite follows the PPU control registers, which the MMC5 decodes
// fully (writes to their mirrors are not seen).
func (m *Mapper5) watchCPUWrite(address uint16, value byte) {
	switch address {
	case 0x2000:
		m.s.Sprite16 = value&0x20 != 0
	case 0x2001:
		m.s.Substitutions = value&0x18 != 0
		if !m.s.Substitutions {
			m.s.InFrame = false
			m.s.LastPPURead = -1
		}
	}
}

func (m *Mapper5) updateIRQ() {
	if m.s.IRQPending && m.s.IRQEnable {
		m.console.CPU.triggerIRQ()
	} else {
		m.console.CPU.clearIRQ()
	}
}

// ---- scanline detection

// ppuRead follows the PPU's reads to find the start of each rendered line:
// the two unused nametable fetches at the end of a line and the first
// fetch of the next are three reads of the same nametable address, and
// the read after them starts the line.
func (m *Mapper5) ppuRead(address uint16) {
	s := &m.s
	s.PPUReading = true
	if s.LineDetected {
		s.LineDetected = false
		if !s.InFrame {
			s.InFrame = true
			s.Scanline = 0
		} else {
			s.Scanline++
			if s.Scanline == s.IRQTarget && s.IRQTarget != 0 {
				s.IRQPending = true
				m.updateIRQ()
			}
		}
	}
	if address >= 0x2000 && address < 0x3000 && int(address) == s.LastPPURead {
		s.MatchCount++
		if s.MatchCount == 2 {
			s.LineDetected = true
		}
	} else {
		s.MatchCount = 0
	}
	s.LastPPURead = int(address)
}

// saveExtra and loadExtra save the sound chip, which came after the end
// marker of save states.
func (m *Mapper5) saveExtra(encoder *gob.Encoder) error {
	a := &m.audio
	a.pulse1.Save(encoder)
	a.pulse2.Save(encoder)
	return encoder.Encode(mmc5AudioState{a.pcm, a.pcmRead, a.frameCycle, a.odd})
}

func (m *Mapper5) loadExtra(decoder *gob.Decoder) error {
	a := &m.audio
	a.pulse1.Load(decoder)
	a.pulse2.Load(decoder)
	var s mmc5AudioState
	err := decoder.Decode(&s)
	a.pcm, a.pcmRead, a.frameCycle, a.odd = s.PCM, s.PCMRead, s.FrameCycle, s.Odd
	return err
}

func (m *Mapper5) audioOutput() float32 {
	return m.audio.output()
}

// cpuCycle clocks the sound chip, and ends the frame when the PPU has
// stopped reading for 3 cycles.
func (m *Mapper5) cpuCycle() {
	m.audio.clock()
	s := &m.s
	if s.PPUReading {
		s.IdleCycles = 0
	} else {
		s.IdleCycles++
		if s.IdleCycles == 3 {
			s.InFrame = false
			s.LastPPURead = -1
		}
	}
	s.PPUReading = false
}

// ---- PPU side

// fetching reports whether the PPU is rendering, and if so whether this
// dot fetches background (not sprite) data.
func (m *Mapper5) fetching() (rendering, background bool) {
	ppu := m.console.PPU
	if ppu.flagShowBackground == 0 && ppu.flagShowSprites == 0 {
		return false, false
	}
	if ppu.ScanLine >= 240 && ppu.ScanLine != 261 {
		return false, false
	}
	return true, ppu.Cycle <= 256 || ppu.Cycle >= 321 && ppu.Cycle <= 336
}

// chrOffset maps a pattern table address through the sprite (A, $5120-
// $5127) or background (B, $5128-$512B) bank registers.
func (m *Mapper5) chrOffset(address uint16, setB bool) int {
	r := &m.s.CHRRegs
	var bank, size int
	switch m.s.CHRMode {
	case 0:
		size = 0x2000
		bank = r[7]
		if setB {
			bank = r[11]
		}
	case 1:
		size = 0x1000
		bank = r[3+int(address>>12)*4]
		if setB {
			bank = r[11]
		}
	case 2:
		size = 0x800
		bank = r[1+int(address>>11)*2]
		if setB {
			bank = r[9+int(address>>11&1)*2]
		}
	default:
		size = 0x400
		bank = r[address>>10]
		if setB {
			bank = r[8+int(address>>10&3)]
		}
	}
	return bank*size%len(m.CHR) + int(address)&(size-1)
}

func (m *Mapper5) peekCHR(address uint16) byte {
	return m.readCHR(address)
}

func (m *Mapper5) readCHR(address uint16) byte {
	rendering, background := m.fetching()
	if rendering && background && m.s.Substitutions {
		if m.s.SplitTile {
			offset := int(m.s.SplitBank)*0x1000%len(m.CHR) + int(address&0x0FF8) | m.s.SplitY&7
			return m.CHR[offset]
		}
		if m.s.ExRAMMode == 1 {
			bank := int(m.s.ExRAM[m.s.LastTile]&0x3F) | int(m.s.CHRHigh)<<6
			return m.CHR[bank*0x1000%len(m.CHR)+int(address&0x0FFF)]
		}
	}
	setB := false
	if m.s.Sprite16 {
		if rendering {
			setB = background && m.s.Substitutions
		} else {
			setB = m.s.LastCHRSet == 1
		}
	}
	return m.CHR[m.chrOffset(address, setB)]
}

// splitTile decides whether the background tile whose nametable byte is
// fetched now lies in the vertical split, and where in it.
func (m *Mapper5) splitTile() bool {
	s := &m.s
	if s.SplitControl&0x80 == 0 || s.ExRAMMode >= 2 || !s.Substitutions {
		return false
	}
	ppu := m.console.PPU
	// tiles are counted from the two fetched at the end of the previous
	// line: 0 and 1 are the first two on screen
	line := ppu.ScanLine
	var tile int
	if ppu.Cycle >= 321 {
		tile = (ppu.Cycle - 321) / 8
		line++
		if line > 261 {
			line = 0
		}
	} else {
		tile = (ppu.Cycle-1)/8 + 2
	}
	threshold := int(s.SplitControl & 0x1F)
	right := s.SplitControl&0x40 != 0
	if right != (tile >= threshold) {
		return false
	}
	y := (int(s.SplitScroll) + line) % 240
	s.SplitY = y
	s.SplitColumn = tile & 31
	return true
}

func (m *Mapper5) readNameTable(address uint16) byte {
	address = 0x2000 | address&0x0FFF
	m.ppuRead(address)
	s := &m.s
	offset := int(address & 0x3FF)
	attribute := offset >= 0x3C0
	rendering, background := m.fetching()
	if rendering && background {
		if !attribute {
			s.SplitTile = m.splitTile()
			if s.SplitTile {
				return s.ExRAM[s.SplitY/8*32+s.SplitColumn]
			}
			s.LastTile = offset
		} else {
			if s.SplitTile {
				a := s.ExRAM[0x3C0+s.SplitY/32*8+s.SplitColumn/4]
				shift := (s.SplitY/16&1)*4 + (s.SplitColumn/2&1)*2
				return (a >> shift & 3) * 0x55
			}
			if s.ExRAMMode == 1 && s.Substitutions {
				return (s.ExRAM[s.LastTile] >> 6) * 0x55
			}
		}
	}
	switch s.NameTableMap >> (address >> 10 & 3 * 2) & 3 {
	case 2:
		if s.ExRAMMode <= 1 {
			return s.ExRAM[offset]
		}
		return 0
	case 3:
		if attribute {
			return s.FillColor * 0x55
		}
		return s.FillTile
	case 1:
		return m.console.PPU.nameTableData[0x400+offset]
	}
	return m.console.PPU.nameTableData[offset]
}

func (m *Mapper5) writeNameTable(address uint16, value byte) {
	offset := int(address & 0x3FF)
	switch m.s.NameTableMap >> (address >> 10 & 3 * 2) & 3 {
	case 0:
		m.console.PPU.nameTableData[offset] = value
	case 1:
		m.console.PPU.nameTableData[0x400+offset] = value
	case 2:
		if m.s.ExRAMMode <= 1 {
			m.s.ExRAM[offset] = value
		}
	}
}
