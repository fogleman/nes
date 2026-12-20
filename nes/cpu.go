package nes

import (
	"encoding/gob"
	"fmt"
)

const CPUFrequency = 1789773

// interrupt types
const (
	_ = iota
	interruptNone
	interruptNMI
	interruptIRQ
)

// addressing modes
const (
	_ = iota
	modeAbsolute
	modeAbsoluteX
	modeAbsoluteY
	modeAccumulator
	modeImmediate
	modeImplied
	modeIndexedIndirect
	modeIndirect
	modeIndirectIndexed
	modeRelative
	modeZeroPage
	modeZeroPageX
	modeZeroPageY
)

// instructionModes indicates the addressing mode for each instruction
var instructionModes = [256]byte{
	6, 7, 6, 7, 11, 11, 11, 11, 6, 5, 4, 5, 1, 1, 1, 1,
	10, 9, 6, 9, 12, 12, 12, 12, 6, 3, 6, 3, 2, 2, 2, 2,
	1, 7, 6, 7, 11, 11, 11, 11, 6, 5, 4, 5, 1, 1, 1, 1,
	10, 9, 6, 9, 12, 12, 12, 12, 6, 3, 6, 3, 2, 2, 2, 2,
	6, 7, 6, 7, 11, 11, 11, 11, 6, 5, 4, 5, 1, 1, 1, 1,
	10, 9, 6, 9, 12, 12, 12, 12, 6, 3, 6, 3, 2, 2, 2, 2,
	6, 7, 6, 7, 11, 11, 11, 11, 6, 5, 4, 5, 8, 1, 1, 1,
	10, 9, 6, 9, 12, 12, 12, 12, 6, 3, 6, 3, 2, 2, 2, 2,
	5, 7, 5, 7, 11, 11, 11, 11, 6, 5, 6, 5, 1, 1, 1, 1,
	10, 9, 6, 9, 12, 12, 13, 13, 6, 3, 6, 3, 2, 2, 3, 3,
	5, 7, 5, 7, 11, 11, 11, 11, 6, 5, 6, 5, 1, 1, 1, 1,
	10, 9, 6, 9, 12, 12, 13, 13, 6, 3, 6, 3, 2, 2, 3, 3,
	5, 7, 5, 7, 11, 11, 11, 11, 6, 5, 6, 5, 1, 1, 1, 1,
	10, 9, 6, 9, 12, 12, 12, 12, 6, 3, 6, 3, 2, 2, 2, 2,
	5, 7, 5, 7, 11, 11, 11, 11, 6, 5, 6, 5, 1, 1, 1, 1,
	10, 9, 6, 9, 12, 12, 12, 12, 6, 3, 6, 3, 2, 2, 2, 2,
}

// instructionSizes indicates the size of each instruction in bytes
var instructionSizes = [256]byte{
	2, 2, 0, 0, 2, 2, 2, 0, 1, 2, 1, 0, 3, 3, 3, 0,
	2, 2, 0, 0, 2, 2, 2, 0, 1, 3, 1, 0, 3, 3, 3, 0,
	3, 2, 0, 0, 2, 2, 2, 0, 1, 2, 1, 0, 3, 3, 3, 0,
	2, 2, 0, 0, 2, 2, 2, 0, 1, 3, 1, 0, 3, 3, 3, 0,
	1, 2, 0, 0, 2, 2, 2, 0, 1, 2, 1, 0, 3, 3, 3, 0,
	2, 2, 0, 0, 2, 2, 2, 0, 1, 3, 1, 0, 3, 3, 3, 0,
	1, 2, 0, 0, 2, 2, 2, 0, 1, 2, 1, 0, 3, 3, 3, 0,
	2, 2, 0, 0, 2, 2, 2, 0, 1, 3, 1, 0, 3, 3, 3, 0,
	2, 2, 0, 0, 2, 2, 2, 0, 1, 0, 1, 0, 3, 3, 3, 0,
	2, 2, 0, 0, 2, 2, 2, 0, 1, 3, 1, 0, 0, 3, 0, 0,
	2, 2, 2, 0, 2, 2, 2, 0, 1, 2, 1, 0, 3, 3, 3, 0,
	2, 2, 0, 0, 2, 2, 2, 0, 1, 3, 1, 0, 3, 3, 3, 0,
	2, 2, 0, 0, 2, 2, 2, 0, 1, 2, 1, 0, 3, 3, 3, 0,
	2, 2, 0, 0, 2, 2, 2, 0, 1, 3, 1, 0, 3, 3, 3, 0,
	2, 2, 0, 0, 2, 2, 2, 0, 1, 2, 1, 0, 3, 3, 3, 0,
	2, 2, 0, 0, 2, 2, 2, 0, 1, 3, 1, 0, 3, 3, 3, 0,
}

// instructionCycles indicates the number of cycles used by each instruction,
// not including conditional cycles
var instructionCycles = [256]byte{
	7, 6, 2, 8, 3, 3, 5, 5, 3, 2, 2, 2, 4, 4, 6, 6,
	2, 5, 2, 8, 4, 4, 6, 6, 2, 4, 2, 7, 4, 4, 7, 7,
	6, 6, 2, 8, 3, 3, 5, 5, 4, 2, 2, 2, 4, 4, 6, 6,
	2, 5, 2, 8, 4, 4, 6, 6, 2, 4, 2, 7, 4, 4, 7, 7,
	6, 6, 2, 8, 3, 3, 5, 5, 3, 2, 2, 2, 3, 4, 6, 6,
	2, 5, 2, 8, 4, 4, 6, 6, 2, 4, 2, 7, 4, 4, 7, 7,
	6, 6, 2, 8, 3, 3, 5, 5, 4, 2, 2, 2, 5, 4, 6, 6,
	2, 5, 2, 8, 4, 4, 6, 6, 2, 4, 2, 7, 4, 4, 7, 7,
	2, 6, 2, 6, 3, 3, 3, 3, 2, 2, 2, 2, 4, 4, 4, 4,
	2, 6, 2, 6, 4, 4, 4, 4, 2, 5, 2, 5, 5, 5, 5, 5,
	2, 6, 2, 6, 3, 3, 3, 3, 2, 2, 2, 2, 4, 4, 4, 4,
	2, 5, 2, 5, 4, 4, 4, 4, 2, 4, 2, 4, 4, 4, 4, 4,
	2, 6, 2, 8, 3, 3, 5, 5, 2, 2, 2, 2, 4, 4, 6, 6,
	2, 5, 2, 8, 4, 4, 6, 6, 2, 4, 2, 7, 4, 4, 7, 7,
	2, 6, 2, 8, 3, 3, 5, 5, 2, 2, 2, 2, 4, 4, 6, 6,
	2, 5, 2, 8, 4, 4, 6, 6, 2, 4, 2, 7, 4, 4, 7, 7,
}

// instructionPageCycles indicates the number of cycles used by each
// instruction when a page is crossed
var instructionPageCycles = [256]byte{
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	1, 1, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 1, 1, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	1, 1, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 1, 1, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	1, 1, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 1, 1, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	1, 1, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 1, 1, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	1, 1, 0, 1, 0, 0, 0, 0, 0, 1, 0, 1, 1, 1, 1, 1,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	1, 1, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 1, 1, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	1, 1, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 1, 1, 0, 0,
}

// instructionNames indicates the name of each instruction
var instructionNames = [256]string{
	"BRK", "ORA", "KIL", "SLO", "NOP", "ORA", "ASL", "SLO",
	"PHP", "ORA", "ASL", "ANC", "NOP", "ORA", "ASL", "SLO",
	"BPL", "ORA", "KIL", "SLO", "NOP", "ORA", "ASL", "SLO",
	"CLC", "ORA", "NOP", "SLO", "NOP", "ORA", "ASL", "SLO",
	"JSR", "AND", "KIL", "RLA", "BIT", "AND", "ROL", "RLA",
	"PLP", "AND", "ROL", "ANC", "BIT", "AND", "ROL", "RLA",
	"BMI", "AND", "KIL", "RLA", "NOP", "AND", "ROL", "RLA",
	"SEC", "AND", "NOP", "RLA", "NOP", "AND", "ROL", "RLA",
	"RTI", "EOR", "KIL", "SRE", "NOP", "EOR", "LSR", "SRE",
	"PHA", "EOR", "LSR", "ALR", "JMP", "EOR", "LSR", "SRE",
	"BVC", "EOR", "KIL", "SRE", "NOP", "EOR", "LSR", "SRE",
	"CLI", "EOR", "NOP", "SRE", "NOP", "EOR", "LSR", "SRE",
	"RTS", "ADC", "KIL", "RRA", "NOP", "ADC", "ROR", "RRA",
	"PLA", "ADC", "ROR", "ARR", "JMP", "ADC", "ROR", "RRA",
	"BVS", "ADC", "KIL", "RRA", "NOP", "ADC", "ROR", "RRA",
	"SEI", "ADC", "NOP", "RRA", "NOP", "ADC", "ROR", "RRA",
	"NOP", "STA", "NOP", "SAX", "STY", "STA", "STX", "SAX",
	"DEY", "NOP", "TXA", "XAA", "STY", "STA", "STX", "SAX",
	"BCC", "STA", "KIL", "AHX", "STY", "STA", "STX", "SAX",
	"TYA", "STA", "TXS", "TAS", "SHY", "STA", "SHX", "AHX",
	"LDY", "LDA", "LDX", "LAX", "LDY", "LDA", "LDX", "LAX",
	"TAY", "LDA", "TAX", "LAX", "LDY", "LDA", "LDX", "LAX",
	"BCS", "LDA", "KIL", "LAX", "LDY", "LDA", "LDX", "LAX",
	"CLV", "LDA", "TSX", "LAS", "LDY", "LDA", "LDX", "LAX",
	"CPY", "CMP", "NOP", "DCP", "CPY", "CMP", "DEC", "DCP",
	"INY", "CMP", "DEX", "AXS", "CPY", "CMP", "DEC", "DCP",
	"BNE", "CMP", "KIL", "DCP", "NOP", "CMP", "DEC", "DCP",
	"CLD", "CMP", "NOP", "DCP", "NOP", "CMP", "DEC", "DCP",
	"CPX", "SBC", "NOP", "ISC", "CPX", "SBC", "INC", "ISC",
	"INX", "SBC", "NOP", "SBC", "CPX", "SBC", "INC", "ISC",
	"BEQ", "SBC", "KIL", "ISC", "NOP", "SBC", "INC", "ISC",
	"SED", "SBC", "NOP", "ISC", "NOP", "SBC", "INC", "ISC",
}

type CPU struct {
	Memory        // memory interface
	Cycles uint64 // number of cycles
	PC     uint16 // program counter
	SP     byte   // stack pointer
	A      byte   // accumulator
	X      byte   // x register
	Y      byte   // y register
	C      byte   // carry flag
	Z      byte   // zero flag
	I      byte   // interrupt disable flag
	D      byte   // decimal mode flag
	B      byte   // break command flag
	U      byte   // unused flag
	V      byte   // overflow flag
	N      byte   // negative flag
	stall  int    // number of cycles to stall

	console *Console
	irqLine func() bool // level-triggered IRQ sources (APU)

	// interrupt lines, sampled every cycle (see endCycle)
	nmiPending  bool // NMI edge seen, not yet sampled
	needNMI     bool
	prevNeedNMI bool
	runIRQ      bool
	prevRunIRQ  bool
	mapperIRQ   bool // the mapper's IRQ line

	bus byte // last value on the CPU data bus (read for open bus)

	mapperCycle func() // called every CPU cycle for mappers that count them
	table       [256]func(*stepInfo)
}

// Instruction access kinds, which decide the dummy reads of indexed
// addressing modes.
const (
	kindRead = iota
	kindWrite
	kindRMW
)

var instructionKinds [256]byte

func init() {
	for op, name := range instructionNames {
		switch name {
		case "STA", "STX", "STY", "SAX", "SHX", "SHY", "AHX", "TAS":
			instructionKinds[op] = kindWrite
		case "ASL", "LSR", "ROL", "ROR", "INC", "DEC",
			"SLO", "RLA", "SRE", "RRA", "DCP", "ISC":
			instructionKinds[op] = kindRMW
		}
	}
}

func init() {
	// unofficial opcodes have no size in the table; derive it from the
	// addressing mode
	for op, size := range instructionSizes {
		if size != 0 {
			continue
		}
		switch instructionModes[op] {
		case modeImplied, modeAccumulator:
			instructionSizes[op] = 1
		case modeAbsolute, modeAbsoluteX, modeAbsoluteY, modeIndirect:
			instructionSizes[op] = 3
		default:
			instructionSizes[op] = 2
		}
	}
}

func NewCPU(console *Console) *CPU {
	cpu := CPU{Memory: NewCPUMemory(console), console: console}
	cpu.createTable()
	cpu.Reset()
	return &cpu
}

// createTable builds a function table for each instruction
func (c *CPU) createTable() {
	c.table = [256]func(*stepInfo){
		c.brk, c.ora, c.kil, c.slo, c.nop, c.ora, c.asl, c.slo,
		c.php, c.ora, c.asl, c.anc, c.nop, c.ora, c.asl, c.slo,
		c.bpl, c.ora, c.kil, c.slo, c.nop, c.ora, c.asl, c.slo,
		c.clc, c.ora, c.nop, c.slo, c.nop, c.ora, c.asl, c.slo,
		c.jsr, c.and, c.kil, c.rla, c.bit, c.and, c.rol, c.rla,
		c.plp, c.and, c.rol, c.anc, c.bit, c.and, c.rol, c.rla,
		c.bmi, c.and, c.kil, c.rla, c.nop, c.and, c.rol, c.rla,
		c.sec, c.and, c.nop, c.rla, c.nop, c.and, c.rol, c.rla,
		c.rti, c.eor, c.kil, c.sre, c.nop, c.eor, c.lsr, c.sre,
		c.pha, c.eor, c.lsr, c.alr, c.jmp, c.eor, c.lsr, c.sre,
		c.bvc, c.eor, c.kil, c.sre, c.nop, c.eor, c.lsr, c.sre,
		c.cli, c.eor, c.nop, c.sre, c.nop, c.eor, c.lsr, c.sre,
		c.rts, c.adc, c.kil, c.rra, c.nop, c.adc, c.ror, c.rra,
		c.pla, c.adc, c.ror, c.arr, c.jmp, c.adc, c.ror, c.rra,
		c.bvs, c.adc, c.kil, c.rra, c.nop, c.adc, c.ror, c.rra,
		c.sei, c.adc, c.nop, c.rra, c.nop, c.adc, c.ror, c.rra,
		c.nop, c.sta, c.nop, c.sax, c.sty, c.sta, c.stx, c.sax,
		c.dey, c.nop, c.txa, c.xaa, c.sty, c.sta, c.stx, c.sax,
		c.bcc, c.sta, c.kil, c.ahx, c.sty, c.sta, c.stx, c.sax,
		c.tya, c.sta, c.txs, c.tas, c.shy, c.sta, c.shx, c.ahx,
		c.ldy, c.lda, c.ldx, c.lax, c.ldy, c.lda, c.ldx, c.lax,
		c.tay, c.lda, c.tax, c.lax, c.ldy, c.lda, c.ldx, c.lax,
		c.bcs, c.lda, c.kil, c.lax, c.ldy, c.lda, c.ldx, c.lax,
		c.clv, c.lda, c.tsx, c.las, c.ldy, c.lda, c.ldx, c.lax,
		c.cpy, c.cmp, c.nop, c.dcp, c.cpy, c.cmp, c.dec, c.dcp,
		c.iny, c.cmp, c.dex, c.axs, c.cpy, c.cmp, c.dec, c.dcp,
		c.bne, c.cmp, c.kil, c.dcp, c.nop, c.cmp, c.dec, c.dcp,
		c.cld, c.cmp, c.nop, c.dcp, c.nop, c.cmp, c.dec, c.dcp,
		c.cpx, c.sbc, c.nop, c.isc, c.cpx, c.sbc, c.inc, c.isc,
		c.inx, c.sbc, c.nop, c.sbc, c.cpx, c.sbc, c.inc, c.isc,
		c.beq, c.sbc, c.kil, c.isc, c.nop, c.sbc, c.inc, c.isc,
		c.sed, c.sbc, c.nop, c.isc, c.nop, c.sbc, c.inc, c.isc,
	}
}

func (cpu *CPU) Save(encoder *gob.Encoder) error {
	encoder.Encode(cpu.Cycles)
	encoder.Encode(cpu.PC)
	encoder.Encode(cpu.SP)
	encoder.Encode(cpu.A)
	encoder.Encode(cpu.X)
	encoder.Encode(cpu.Y)
	encoder.Encode(cpu.C)
	encoder.Encode(cpu.Z)
	encoder.Encode(cpu.I)
	encoder.Encode(cpu.D)
	encoder.Encode(cpu.B)
	encoder.Encode(cpu.U)
	encoder.Encode(cpu.V)
	encoder.Encode(cpu.N)
	encoder.Encode(cpu.stall)
	encoder.Encode(cpu.nmiPending)
	encoder.Encode(cpu.needNMI)
	encoder.Encode(cpu.prevNeedNMI)
	encoder.Encode(cpu.runIRQ)
	encoder.Encode(cpu.prevRunIRQ)
	encoder.Encode(cpu.mapperIRQ)
	encoder.Encode(cpu.bus)
	return nil
}

func (cpu *CPU) Load(decoder *gob.Decoder) error {
	decoder.Decode(&cpu.Cycles)
	decoder.Decode(&cpu.PC)
	decoder.Decode(&cpu.SP)
	decoder.Decode(&cpu.A)
	decoder.Decode(&cpu.X)
	decoder.Decode(&cpu.Y)
	decoder.Decode(&cpu.C)
	decoder.Decode(&cpu.Z)
	decoder.Decode(&cpu.I)
	decoder.Decode(&cpu.D)
	decoder.Decode(&cpu.B)
	decoder.Decode(&cpu.U)
	decoder.Decode(&cpu.V)
	decoder.Decode(&cpu.N)
	decoder.Decode(&cpu.stall)
	decoder.Decode(&cpu.nmiPending)
	decoder.Decode(&cpu.needNMI)
	decoder.Decode(&cpu.prevNeedNMI)
	decoder.Decode(&cpu.runIRQ)
	decoder.Decode(&cpu.prevRunIRQ)
	decoder.Decode(&cpu.mapperIRQ)
	decoder.Decode(&cpu.bus)
	return nil
}

// Reset resets the CPU to its initial powerup state
func (cpu *CPU) Reset() {
	cpu.PC = cpu.Read16(0xFFFC)
	cpu.SP = 0xFD
	cpu.SetFlags(0x24)
}

// PrintInstruction prints the current CPU state
func (cpu *CPU) PrintInstruction() {
	opcode := cpu.Read(cpu.PC)
	bytes := instructionSizes[opcode]
	name := instructionNames[opcode]
	w0 := fmt.Sprintf("%02X", cpu.Read(cpu.PC+0))
	w1 := fmt.Sprintf("%02X", cpu.Read(cpu.PC+1))
	w2 := fmt.Sprintf("%02X", cpu.Read(cpu.PC+2))
	if bytes < 2 {
		w1 = "  "
	}
	if bytes < 3 {
		w2 = "  "
	}
	fmt.Printf(
		"%4X  %s %s %s  %s %28s"+
			"A:%02X X:%02X Y:%02X P:%02X SP:%02X CYC:%3d\n",
		cpu.PC, w0, w1, w2, name, "",
		cpu.A, cpu.X, cpu.Y, cpu.Flags(), cpu.SP, (cpu.Cycles*3)%341)
}

// pagesDiffer returns true if the two addresses reference different pages
func pagesDiffer(a, b uint16) bool {
	return a&0xFF00 != b&0xFF00
}

func (cpu *CPU) compare(a, b byte) {
	cpu.setZN(a - b)
	if a >= b {
		cpu.C = 1
	} else {
		cpu.C = 0
	}
}

// Read16 reads two bytes using Read to return a double-word value
func (cpu *CPU) Read16(address uint16) uint16 {
	lo := uint16(cpu.Read(address))
	hi := uint16(cpu.Read(address + 1))
	return hi<<8 | lo
}

// push pushes a byte onto the stack
func (cpu *CPU) push(value byte) {
	cpu.write(0x100|uint16(cpu.SP), value)
	cpu.SP--
}

// pull pops a byte from the stack
func (cpu *CPU) pull() byte {
	cpu.SP++
	return cpu.read(0x100 | uint16(cpu.SP))
}

// push16 pushes two bytes onto the stack
func (cpu *CPU) push16(value uint16) {
	hi := byte(value >> 8)
	lo := byte(value & 0xFF)
	cpu.push(hi)
	cpu.push(lo)
}

// pull16 pops two bytes from the stack
func (cpu *CPU) pull16() uint16 {
	lo := uint16(cpu.pull())
	hi := uint16(cpu.pull())
	return hi<<8 | lo
}

// Flags returns the processor status flags
func (cpu *CPU) Flags() byte {
	var flags byte
	flags |= cpu.C << 0
	flags |= cpu.Z << 1
	flags |= cpu.I << 2
	flags |= cpu.D << 3
	flags |= cpu.B << 4
	flags |= cpu.U << 5
	flags |= cpu.V << 6
	flags |= cpu.N << 7
	return flags
}

// SetFlags sets the processor status flags
func (cpu *CPU) SetFlags(flags byte) {
	cpu.C = (flags >> 0) & 1
	cpu.Z = (flags >> 1) & 1
	cpu.I = (flags >> 2) & 1
	cpu.D = (flags >> 3) & 1
	cpu.B = (flags >> 4) & 1
	cpu.U = (flags >> 5) & 1
	cpu.V = (flags >> 6) & 1
	cpu.N = (flags >> 7) & 1
}

// setZ sets the zero flag if the argument is zero
func (cpu *CPU) setZ(value byte) {
	if value == 0 {
		cpu.Z = 1
	} else {
		cpu.Z = 0
	}
}

// setN sets the negative flag if the argument is negative (high bit is set)
func (cpu *CPU) setN(value byte) {
	if value&0x80 != 0 {
		cpu.N = 1
	} else {
		cpu.N = 0
	}
}

// setZN sets the zero flag and the negative flag
func (cpu *CPU) setZN(value byte) {
	cpu.setZ(value)
	cpu.setN(value)
}

// triggerNMI is called by the PPU when its NMI output goes active.
func (cpu *CPU) triggerNMI() {
	cpu.nmiPending = true
}

// triggerIRQ asserts the mapper's IRQ line until clearIRQ is called.
func (cpu *CPU) triggerIRQ() {
	cpu.mapperIRQ = true
}

// clearIRQ releases the mapper's IRQ line (the mapper acknowledged it).
func (cpu *CPU) clearIRQ() {
	cpu.mapperIRQ = false
}

// mapperIRQDelayDots is how many PPU dots pass between a mapper raising
// its IRQ line and the CPU seeing it. Tuned against
// mmc3_test_2/4-scanline_timing, which passes only for this value.
const mapperIRQDelayDots = 2

// stepInfo contains information that the instruction functions use
type stepInfo struct {
	address uint16
	mode    byte
}

// Bus access. Every CPU cycle is a memory read or write: each one runs the
// PPU for 3 dots, performs the access, runs the APU for one cycle, and
// samples the interrupt lines, as the hardware does on every cycle.

func (cpu *CPU) read(address uint16) byte {
	cpu.console.runPPU(ppuDotsBeforeAccess)
	value := cpu.Memory.Read(address)
	if address != 0x4015 { // an internal APU read does not drive the bus
		cpu.bus = value
	}
	cpu.endCycle()
	return value
}

func (cpu *CPU) write(address uint16, value byte) {
	cpu.console.runPPU(ppuDotsBeforeAccess)
	cpu.bus = value
	cpu.Memory.Write(address, value)
	cpu.endCycle()
	if address == 0x4014 {
		// the writing instruction already polled for interrupts; the DMA
		// halts the CPU without changing that, so an interrupt raised
		// during it is taken after the next instruction
		nmi, irq := cpu.prevNeedNMI, cpu.prevRunIRQ
		cpu.oamDMA(value)
		cpu.prevNeedNMI, cpu.prevRunIRQ = nmi, irq
	}
}

func (cpu *CPU) endCycle() {
	// the CPU sees the mapper's IRQ line as it was mapperIRQDelayDots
	// dots before the sample
	cpu.console.runPPU(3 - ppuDotsBeforeAccess - mapperIRQDelayDots)
	mapperIRQ := cpu.mapperIRQ
	cpu.console.runPPU(mapperIRQDelayDots)
	cpu.Cycles++
	// interrupt lines are sampled every cycle; an instruction acts on what
	// was sampled one cycle before its end
	cpu.prevNeedNMI = cpu.needNMI
	if cpu.nmiPending {
		cpu.nmiPending = false
		cpu.needNMI = true
	}
	cpu.prevRunIRQ = cpu.runIRQ
	cpu.runIRQ = cpu.I == 0 && (mapperIRQ || (cpu.irqLine != nil && cpu.irqLine()))
	// the APU runs after the IRQ line is sampled, so an IRQ it raises in
	// this cycle is seen in the next one (tuned against cpu_interrupts_v2)
	cpu.console.APU.Step()
	if cpu.mapperCycle != nil {
		cpu.mapperCycle()
	}
}

// oamDMA copies a page of CPU memory to sprite memory: the CPU halts for
// one cycle, plus one more to align its reads with the APU's even
// ("get") cycles, then does 256 read/write pairs: 513 or 514 cycles.
func (cpu *CPU) oamDMA(page byte) {
	cpu.read(cpu.PC)
	if cpu.Cycles%2 == 0 {
		cpu.read(cpu.PC)
	}
	address := uint16(page) << 8
	for i := range 256 {
		value := cpu.read(address + uint16(i))
		cpu.write(0x2004, value)
	}
}

func (cpu *CPU) read16(address uint16) uint16 {
	lo := uint16(cpu.read(address))
	hi := uint16(cpu.read(address + 1))
	return hi<<8 | lo
}

// fetch reads the byte at PC and advances PC.
func (cpu *CPU) fetch() byte {
	value := cpu.read(cpu.PC)
	cpu.PC++
	return value
}

// Step executes a single CPU instruction (or interrupt sequence, or one
// stall cycle) and returns the number of CPU cycles it took.
func (cpu *CPU) Step() int {
	start := cpu.Cycles
	if cpu.stall > 0 {
		cpu.stall--
		cpu.read(cpu.PC)
		return int(cpu.Cycles - start)
	}
	if cpu.prevNeedNMI || cpu.prevRunIRQ {
		cpu.interruptSequence(false)
		return int(cpu.Cycles - start)
	}

	opcode := cpu.fetch()
	mode := instructionModes[opcode]
	kind := instructionKinds[opcode]

	var address uint16
	switch mode {
	case modeImplied, modeAccumulator:
		cpu.read(cpu.PC) // dummy read of the next byte
	case modeImmediate:
		address = cpu.PC
		cpu.PC++
	case modeZeroPage:
		address = uint16(cpu.fetch())
	case modeZeroPageX, modeZeroPageY:
		base := cpu.fetch()
		cpu.read(uint16(base)) // dummy read while adding the index
		index := cpu.X
		if mode == modeZeroPageY {
			index = cpu.Y
		}
		address = uint16(base + index)
	case modeAbsolute:
		if opcode == 0x20 { // JSR has its own cycle order
			cpu.jsrSequence()
			return int(cpu.Cycles - start)
		}
		lo := uint16(cpu.fetch())
		hi := uint16(cpu.fetch())
		address = hi<<8 | lo
	case modeAbsoluteX, modeAbsoluteY:
		lo := uint16(cpu.fetch())
		hi := uint16(cpu.fetch())
		index := uint16(cpu.X)
		if mode == modeAbsoluteY {
			index = uint16(cpu.Y)
		}
		base := hi<<8 | lo
		address = base + index
		if kind != kindRead || pagesDiffer(base, address) {
			// read from the address before the high byte is fixed up
			cpu.read(base&0xFF00 | address&0x00FF)
		}
	case modeIndexedIndirect:
		pointer := cpu.fetch()
		cpu.read(uint16(pointer)) // dummy read while adding X
		pointer += cpu.X
		lo := uint16(cpu.read(uint16(pointer)))
		hi := uint16(cpu.read(uint16(pointer + 1)))
		address = hi<<8 | lo
	case modeIndirectIndexed:
		pointer := cpu.fetch()
		lo := uint16(cpu.read(uint16(pointer)))
		hi := uint16(cpu.read(uint16(pointer + 1)))
		base := hi<<8 | lo
		address = base + uint16(cpu.Y)
		if kind != kindRead || pagesDiffer(base, address) {
			cpu.read(base&0xFF00 | address&0x00FF)
		}
	case modeIndirect:
		lo := uint16(cpu.fetch())
		hi := uint16(cpu.fetch())
		pointer := hi<<8 | lo
		// 6502 bug: the high byte is read without carrying into the page
		target := uint16(cpu.read(pointer))
		target |= uint16(cpu.read(pointer&0xFF00|uint16(byte(pointer)+1))) << 8
		address = target
	case modeRelative:
		offset := uint16(cpu.fetch())
		if offset < 0x80 {
			address = cpu.PC + offset
		} else {
			address = cpu.PC + offset - 0x100
		}
	}

	cpu.table[opcode](&stepInfo{address, mode})
	return int(cpu.Cycles - start)
}

// interruptSequence runs the 7-cycle interrupt sequence for NMI, IRQ or
// (brk) BRK. The vector is chosen when the status is pushed, so an NMI
// that arrives during the sequence takes it over ("hijacking").
func (cpu *CPU) interruptSequence(brk bool) {
	if brk {
		// Step's implied-mode dummy read already read the padding byte
		cpu.PC++
	} else {
		cpu.read(cpu.PC)
		cpu.read(cpu.PC)
	}
	cpu.push(byte(cpu.PC >> 8))
	cpu.push(byte(cpu.PC))
	vector := uint16(0xFFFE)
	if cpu.needNMI {
		cpu.needNMI = false
		vector = 0xFFFA
	}
	flags := cpu.Flags() | 0x20
	if brk {
		flags |= 0x10
	} else {
		flags &^= 0x10
	}
	cpu.push(flags)
	cpu.I = 1
	cpu.PC = cpu.read16(vector)
	// the first instruction of the handler always runs before another
	// interrupt is taken
	cpu.prevNeedNMI = false
}

// jsrSequence: fetch low byte, dummy stack read, push PC, fetch high byte.
func (cpu *CPU) jsrSequence() {
	lo := uint16(cpu.fetch())
	cpu.read(0x100 | uint16(cpu.SP))
	cpu.push(byte(cpu.PC >> 8))
	cpu.push(byte(cpu.PC))
	hi := uint16(cpu.read(cpu.PC))
	cpu.PC = hi<<8 | lo
}

// rmw performs a read-modify-write on memory: read, write the original
// value back (the 6502's dummy write), then write the result.
func (cpu *CPU) rmw(address uint16, f func(byte) byte) byte {
	value := cpu.read(address)
	cpu.write(address, value)
	value = f(value)
	cpu.write(address, value)
	return value
}

// branch takes a branch: one extra cycle, plus one more if the target is
// on another page.
func (cpu *CPU) branch(info *stepInfo) {
	// a taken branch that stays on the page does not poll for interrupts
	// on its last cycle, delaying an IRQ that just arrived
	if cpu.runIRQ && !cpu.prevRunIRQ {
		cpu.runIRQ = false
	}
	cpu.read(cpu.PC)
	if pagesDiffer(cpu.PC, info.address) {
		cpu.read(cpu.PC&0xFF00 | info.address&0x00FF)
	}
	cpu.PC = info.address
}

// ADC - Add with Carry
func (cpu *CPU) adc(info *stepInfo) {
	a := cpu.A
	b := cpu.read(info.address)
	c := cpu.C
	cpu.A = a + b + c
	cpu.setZN(cpu.A)
	if int(a)+int(b)+int(c) > 0xFF {
		cpu.C = 1
	} else {
		cpu.C = 0
	}
	if (a^b)&0x80 == 0 && (a^cpu.A)&0x80 != 0 {
		cpu.V = 1
	} else {
		cpu.V = 0
	}
}

// AND - Logical AND
func (cpu *CPU) and(info *stepInfo) {
	cpu.A = cpu.A & cpu.read(info.address)
	cpu.setZN(cpu.A)
}

// ASL - Arithmetic Shift Left
func (cpu *CPU) asl(info *stepInfo) {
	if info.mode == modeAccumulator {
		cpu.C = (cpu.A >> 7) & 1
		cpu.A <<= 1
		cpu.setZN(cpu.A)
		return
	}
	value := cpu.rmw(info.address, func(v byte) byte {
		cpu.C = (v >> 7) & 1
		return v << 1
	})
	cpu.setZN(value)
}

// BCC - Branch if Carry Clear
func (cpu *CPU) bcc(info *stepInfo) {
	if cpu.C == 0 {
		cpu.branch(info)
	}
}

// BCS - Branch if Carry Set
func (cpu *CPU) bcs(info *stepInfo) {
	if cpu.C != 0 {
		cpu.branch(info)
	}
}

// BEQ - Branch if Equal
func (cpu *CPU) beq(info *stepInfo) {
	if cpu.Z != 0 {
		cpu.branch(info)
	}
}

// BIT - Bit Test
func (cpu *CPU) bit(info *stepInfo) {
	value := cpu.read(info.address)
	cpu.V = (value >> 6) & 1
	cpu.setZ(value & cpu.A)
	cpu.setN(value)
}

// BMI - Branch if Minus
func (cpu *CPU) bmi(info *stepInfo) {
	if cpu.N != 0 {
		cpu.branch(info)
	}
}

// BNE - Branch if Not Equal
func (cpu *CPU) bne(info *stepInfo) {
	if cpu.Z == 0 {
		cpu.branch(info)
	}
}

// BPL - Branch if Positive
func (cpu *CPU) bpl(info *stepInfo) {
	if cpu.N == 0 {
		cpu.branch(info)
	}
}

// BRK - Force Interrupt
func (cpu *CPU) brk(info *stepInfo) {
	cpu.interruptSequence(true)
}

// BVC - Branch if Overflow Clear
func (cpu *CPU) bvc(info *stepInfo) {
	if cpu.V == 0 {
		cpu.branch(info)
	}
}

// BVS - Branch if Overflow Set
func (cpu *CPU) bvs(info *stepInfo) {
	if cpu.V != 0 {
		cpu.branch(info)
	}
}

// CLC - Clear Carry Flag
func (cpu *CPU) clc(info *stepInfo) {
	cpu.C = 0
}

// CLD - Clear Decimal Mode
func (cpu *CPU) cld(info *stepInfo) {
	cpu.D = 0
}

// CLI - Clear Interrupt Disable
func (cpu *CPU) cli(info *stepInfo) {
	cpu.I = 0
}

// CLV - Clear Overflow Flag
func (cpu *CPU) clv(info *stepInfo) {
	cpu.V = 0
}

// CMP - Compare
func (cpu *CPU) cmp(info *stepInfo) {
	value := cpu.read(info.address)
	cpu.compare(cpu.A, value)
}

// CPX - Compare X Register
func (cpu *CPU) cpx(info *stepInfo) {
	value := cpu.read(info.address)
	cpu.compare(cpu.X, value)
}

// CPY - Compare Y Register
func (cpu *CPU) cpy(info *stepInfo) {
	value := cpu.read(info.address)
	cpu.compare(cpu.Y, value)
}

// DEC - Decrement Memory
func (cpu *CPU) dec(info *stepInfo) {
	cpu.setZN(cpu.rmw(info.address, func(v byte) byte { return v - 1 }))
}

// DEX - Decrement X Register
func (cpu *CPU) dex(info *stepInfo) {
	cpu.X--
	cpu.setZN(cpu.X)
}

// DEY - Decrement Y Register
func (cpu *CPU) dey(info *stepInfo) {
	cpu.Y--
	cpu.setZN(cpu.Y)
}

// EOR - Exclusive OR
func (cpu *CPU) eor(info *stepInfo) {
	cpu.A = cpu.A ^ cpu.read(info.address)
	cpu.setZN(cpu.A)
}

// INC - Increment Memory
func (cpu *CPU) inc(info *stepInfo) {
	cpu.setZN(cpu.rmw(info.address, func(v byte) byte { return v + 1 }))
}

// INX - Increment X Register
func (cpu *CPU) inx(info *stepInfo) {
	cpu.X++
	cpu.setZN(cpu.X)
}

// INY - Increment Y Register
func (cpu *CPU) iny(info *stepInfo) {
	cpu.Y++
	cpu.setZN(cpu.Y)
}

// JMP - Jump
func (cpu *CPU) jmp(info *stepInfo) {
	cpu.PC = info.address
}

// JSR - Jump to Subroutine
func (cpu *CPU) jsr(info *stepInfo) {
	// handled by jsrSequence in Step
}

// LDA - Load Accumulator
func (cpu *CPU) lda(info *stepInfo) {
	cpu.A = cpu.read(info.address)
	cpu.setZN(cpu.A)
}

// LDX - Load X Register
func (cpu *CPU) ldx(info *stepInfo) {
	cpu.X = cpu.read(info.address)
	cpu.setZN(cpu.X)
}

// LDY - Load Y Register
func (cpu *CPU) ldy(info *stepInfo) {
	cpu.Y = cpu.read(info.address)
	cpu.setZN(cpu.Y)
}

// LSR - Logical Shift Right
func (cpu *CPU) lsr(info *stepInfo) {
	if info.mode == modeAccumulator {
		cpu.C = cpu.A & 1
		cpu.A >>= 1
		cpu.setZN(cpu.A)
		return
	}
	value := cpu.rmw(info.address, func(v byte) byte {
		cpu.C = v & 1
		return v >> 1
	})
	cpu.setZN(value)
}

// NOP - No Operation (the unofficial NOPs with an operand still read it)
func (cpu *CPU) nop(info *stepInfo) {
	if info.mode != modeImplied {
		cpu.read(info.address)
	}
}

// ORA - Logical Inclusive OR
func (cpu *CPU) ora(info *stepInfo) {
	cpu.A = cpu.A | cpu.read(info.address)
	cpu.setZN(cpu.A)
}

// PHA - Push Accumulator
func (cpu *CPU) pha(info *stepInfo) {
	cpu.push(cpu.A)
}

// PHP - Push Processor Status
func (cpu *CPU) php(info *stepInfo) {
	cpu.push(cpu.Flags() | 0x10)
}

// PLA - Pull Accumulator
func (cpu *CPU) pla(info *stepInfo) {
	cpu.read(0x100 | uint16(cpu.SP))
	cpu.A = cpu.pull()
	cpu.setZN(cpu.A)
}

// PLP - Pull Processor Status
func (cpu *CPU) plp(info *stepInfo) {
	cpu.read(0x100 | uint16(cpu.SP))
	cpu.SetFlags(cpu.pull()&0xEF | 0x20)
}

// ROL - Rotate Left
func (cpu *CPU) rol(info *stepInfo) {
	if info.mode == modeAccumulator {
		c := cpu.C
		cpu.C = (cpu.A >> 7) & 1
		cpu.A = (cpu.A << 1) | c
		cpu.setZN(cpu.A)
		return
	}
	value := cpu.rmw(info.address, func(v byte) byte {
		c := cpu.C
		cpu.C = (v >> 7) & 1
		return v<<1 | c
	})
	cpu.setZN(value)
}

// ROR - Rotate Right
func (cpu *CPU) ror(info *stepInfo) {
	if info.mode == modeAccumulator {
		c := cpu.C
		cpu.C = cpu.A & 1
		cpu.A = (cpu.A >> 1) | (c << 7)
		cpu.setZN(cpu.A)
		return
	}
	value := cpu.rmw(info.address, func(v byte) byte {
		c := cpu.C
		cpu.C = v & 1
		return v>>1 | c<<7
	})
	cpu.setZN(value)
}

// RTI - Return from Interrupt
func (cpu *CPU) rti(info *stepInfo) {
	cpu.read(0x100 | uint16(cpu.SP))
	cpu.SetFlags(cpu.pull()&0xEF | 0x20)
	lo := uint16(cpu.pull())
	hi := uint16(cpu.pull())
	cpu.PC = hi<<8 | lo
}

// RTS - Return from Subroutine
func (cpu *CPU) rts(info *stepInfo) {
	cpu.read(0x100 | uint16(cpu.SP))
	lo := uint16(cpu.pull())
	hi := uint16(cpu.pull())
	cpu.PC = hi<<8 | lo
	cpu.read(cpu.PC)
	cpu.PC++
}

// SBC - Subtract with Carry
func (cpu *CPU) sbc(info *stepInfo) {
	a := cpu.A
	b := cpu.read(info.address)
	c := cpu.C
	cpu.A = a - b - (1 - c)
	cpu.setZN(cpu.A)
	if int(a)-int(b)-int(1-c) >= 0 {
		cpu.C = 1
	} else {
		cpu.C = 0
	}
	if (a^b)&0x80 != 0 && (a^cpu.A)&0x80 != 0 {
		cpu.V = 1
	} else {
		cpu.V = 0
	}
}

// SEC - Set Carry Flag
func (cpu *CPU) sec(info *stepInfo) {
	cpu.C = 1
}

// SED - Set Decimal Flag
func (cpu *CPU) sed(info *stepInfo) {
	cpu.D = 1
}

// SEI - Set Interrupt Disable
func (cpu *CPU) sei(info *stepInfo) {
	cpu.I = 1
}

// STA - Store Accumulator
func (cpu *CPU) sta(info *stepInfo) {
	cpu.write(info.address, cpu.A)
}

// STX - Store X Register
func (cpu *CPU) stx(info *stepInfo) {
	cpu.write(info.address, cpu.X)
}

// STY - Store Y Register
func (cpu *CPU) sty(info *stepInfo) {
	cpu.write(info.address, cpu.Y)
}

// TAX - Transfer Accumulator to X
func (cpu *CPU) tax(info *stepInfo) {
	cpu.X = cpu.A
	cpu.setZN(cpu.X)
}

// TAY - Transfer Accumulator to Y
func (cpu *CPU) tay(info *stepInfo) {
	cpu.Y = cpu.A
	cpu.setZN(cpu.Y)
}

// TSX - Transfer Stack Pointer to X
func (cpu *CPU) tsx(info *stepInfo) {
	cpu.X = cpu.SP
	cpu.setZN(cpu.X)
}

// TXA - Transfer X to Accumulator
func (cpu *CPU) txa(info *stepInfo) {
	cpu.A = cpu.X
	cpu.setZN(cpu.A)
}

// TXS - Transfer X to Stack Pointer
func (cpu *CPU) txs(info *stepInfo) {
	cpu.SP = cpu.X
}

// TYA - Transfer Y to Accumulator
func (cpu *CPU) tya(info *stepInfo) {
	cpu.A = cpu.Y
	cpu.setZN(cpu.A)
}

// Unofficial ("illegal") opcodes. Most combine two official operations;
// the SH* group stores a value ANDed with the high byte of the address
// plus one. Behaviour follows the commonly documented NMOS 6502 results.

// adcValue adds value and carry to A, as ADC does.
func (cpu *CPU) adcValue(b byte) {
	a := cpu.A
	c := cpu.C
	cpu.A = a + b + c
	cpu.setZN(cpu.A)
	if int(a)+int(b)+int(c) > 0xFF {
		cpu.C = 1
	} else {
		cpu.C = 0
	}
	if (a^b)&0x80 == 0 && (a^cpu.A)&0x80 != 0 {
		cpu.V = 1
	} else {
		cpu.V = 0
	}
}

// ALR (ASR) - AND immediate, then LSR A
func (cpu *CPU) alr(info *stepInfo) {
	cpu.A &= cpu.read(info.address)
	cpu.C = cpu.A & 1
	cpu.A >>= 1
	cpu.setZN(cpu.A)
}

// ANC - AND immediate, copy N into C
func (cpu *CPU) anc(info *stepInfo) {
	cpu.A &= cpu.read(info.address)
	cpu.setZN(cpu.A)
	cpu.C = cpu.N
}

// ARR - AND immediate, then ROR A with odd flags
func (cpu *CPU) arr(info *stepInfo) {
	cpu.A &= cpu.read(info.address)
	cpu.A = cpu.A>>1 | cpu.C<<7
	cpu.setZN(cpu.A)
	cpu.C = (cpu.A >> 6) & 1
	cpu.V = ((cpu.A >> 6) ^ (cpu.A >> 5)) & 1
}

// AXS (SBX) - X = (A AND X) - immediate, without borrow
func (cpu *CPU) axs(info *stepInfo) {
	value := cpu.read(info.address)
	ax := cpu.A & cpu.X
	cpu.X = ax - value
	cpu.setZN(cpu.X)
	if ax >= value {
		cpu.C = 1
	} else {
		cpu.C = 0
	}
}

// DCP - DEC memory, then CMP
func (cpu *CPU) dcp(info *stepInfo) {
	value := cpu.rmw(info.address, func(v byte) byte { return v - 1 })
	cpu.compare(cpu.A, value)
}

// ISC (ISB) - INC memory, then SBC
func (cpu *CPU) isc(info *stepInfo) {
	value := cpu.rmw(info.address, func(v byte) byte { return v + 1 })
	cpu.adcValue(value ^ 0xFF)
}

// KIL (JAM) - halts the CPU: it keeps re-executing this opcode
func (cpu *CPU) kil(info *stepInfo) {
	cpu.PC--
}

// LAS - A, X and SP = memory AND SP
func (cpu *CPU) las(info *stepInfo) {
	value := cpu.read(info.address) & cpu.SP
	cpu.A, cpu.X, cpu.SP = value, value, value
	cpu.setZN(value)
}

// LAX - LDA and LDX at once. The immediate form (0xAB, ATX/LXA) is
// unstable on 6502s in general; on the NES's CPU it behaves as
// A = X = immediate, which is what blargg's instr_test expects.
func (cpu *CPU) lax(info *stepInfo) {
	value := cpu.read(info.address)
	cpu.A, cpu.X = value, value
	cpu.setZN(value)
}

// RLA - ROL memory, then AND
func (cpu *CPU) rla(info *stepInfo) {
	value := cpu.rmw(info.address, func(v byte) byte {
		c := cpu.C
		cpu.C = v >> 7
		return v<<1 | c
	})
	cpu.A &= value
	cpu.setZN(cpu.A)
}

// RRA - ROR memory, then ADC
func (cpu *CPU) rra(info *stepInfo) {
	value := cpu.rmw(info.address, func(v byte) byte {
		c := cpu.C
		cpu.C = v & 1
		return v>>1 | c<<7
	})
	cpu.adcValue(value)
}

// SAX - store A AND X
func (cpu *CPU) sax(info *stepInfo) {
	cpu.write(info.address, cpu.A&cpu.X)
}

// SLO - ASL memory, then ORA
func (cpu *CPU) slo(info *stepInfo) {
	value := cpu.rmw(info.address, func(v byte) byte {
		cpu.C = v >> 7
		return v << 1
	})
	cpu.A |= value
	cpu.setZN(cpu.A)
}

// SRE - LSR memory, then EOR
func (cpu *CPU) sre(info *stepInfo) {
	value := cpu.rmw(info.address, func(v byte) byte {
		cpu.C = v & 1
		return v >> 1
	})
	cpu.A ^= value
	cpu.setZN(cpu.A)
}

// storeHigh implements the SH* stores: value AND (high byte of the base
// address + 1). When indexing crosses a page, the stored value also
// replaces the high byte of the target address.
func (cpu *CPU) storeHigh(info *stepInfo, value byte, index byte) {
	base := info.address - uint16(index)
	value &= byte(base>>8) + 1
	address := info.address
	if pagesDiffer(base, address) {
		address = uint16(value)<<8 | address&0xFF
	}
	cpu.write(address, value)
}

// AHX (SHA) - store A AND X AND (H+1)
func (cpu *CPU) ahx(info *stepInfo) {
	cpu.storeHigh(info, cpu.A&cpu.X, cpu.Y)
}

// SHX - store X AND (H+1)
func (cpu *CPU) shx(info *stepInfo) {
	cpu.storeHigh(info, cpu.X, cpu.Y)
}

// SHY - store Y AND (H+1)
func (cpu *CPU) shy(info *stepInfo) {
	cpu.storeHigh(info, cpu.Y, cpu.X)
}

// TAS (SHS) - SP = A AND X, then store SP AND (H+1)
func (cpu *CPU) tas(info *stepInfo) {
	cpu.SP = cpu.A & cpu.X
	cpu.storeHigh(info, cpu.SP, cpu.Y)
}

// XAA (ANE) - unstable on hardware; the common model is
// A = (A | 0xEE) AND X AND immediate
func (cpu *CPU) xaa(info *stepInfo) {
	cpu.A = (cpu.A | 0xEE) & cpu.X & cpu.read(info.address)
	cpu.setZN(cpu.A)
}
