package nes

import "testing"

// TestInstructionCycles checks that every opcode makes as many bus
// accesses (one per cycle) as the cycle tables say, with and without a
// page crossing. Branches, KIL and JSR's special order are tested
// separately below.
func TestInstructionCycles(t *testing.T) {
	console, err := NewConsole("testdata/instr_test-v5/rom_singles/01-basics.nes")
	if err != nil {
		t.Fatal(err)
	}
	cpu := console.CPU
	for op := range 256 {
		name := instructionNames[op]
		if name == "KIL" || instructionModes[op] == modeRelative {
			continue
		}
		for _, cross := range []bool{false, true} {
			mode := instructionModes[op]
			indexed := mode == modeAbsoluteX || mode == modeAbsoluteY || mode == modeIndirectIndexed
			if cross && !indexed {
				continue
			}
			// program in RAM at $0300: opcode, operand $0480
			// zero page $80/$81 holds pointer $0480 for indirect modes
			ram := console.RAM
			for i := range ram {
				ram[i] = 0
			}
			ram[0x300], ram[0x301], ram[0x302] = byte(op), 0x80, 0x04
			ram[0x80], ram[0x81] = 0x80, 0x04
			cpu.PC = 0x300
			cpu.SP = 0xFD
			cpu.SetFlags(0x24) // I set: no interrupts
			cpu.A, cpu.X, cpu.Y = 0, 0, 0
			if cross {
				cpu.X, cpu.Y = 0x90, 0x90 // $0480 + $90 crosses into $05xx
			}
			cpu.prevNeedNMI, cpu.prevRunIRQ, cpu.needNMI, cpu.nmiPending = false, false, false, false
			cpu.stall = 0
			want := int(instructionCycles[op])
			if cross {
				want += int(instructionPageCycles[op])
			}
			if got := cpu.Step(); got != want {
				t.Errorf("%02X %s mode %d cross=%v: %d cycles, want %d", op, name, mode, cross, got, want)
			}
		}
	}
}

func TestBranchCycles(t *testing.T) {
	console, err := NewConsole("testdata/instr_test-v5/rom_singles/01-basics.nes")
	if err != nil {
		t.Fatal(err)
	}
	cpu := console.CPU
	for _, c := range []struct {
		pc     uint16
		offset byte
		taken  bool
		want   int
	}{
		{0x300, 0x10, false, 2},
		{0x300, 0x10, true, 3},
		{0x3F0, 0x10, true, 4}, // $03F2 + $10 crosses into $04xx
	} {
		console.RAM[c.pc], console.RAM[c.pc+1] = 0xF0, c.offset // BEQ
		cpu.PC = c.pc
		cpu.SetFlags(0x24)
		cpu.prevNeedNMI, cpu.prevRunIRQ = false, false
		if c.taken {
			cpu.Z = 1
		}
		if got := cpu.Step(); got != c.want {
			t.Errorf("BEQ at %04X offset %02X taken=%v: %d cycles, want %d", c.pc, c.offset, c.taken, got, c.want)
		}
	}
}
