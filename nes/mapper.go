package nes

import (
	"encoding/gob"
	"fmt"
)

type Mapper interface {
	// Read and Write handle PPU $0000-$1FFF and CPU $4020-$FFFF.
	Read(address uint16) byte
	Write(address uint16, value byte)
	// Step runs once per PPU dot.
	Step()
	Save(encoder *gob.Encoder) error
	Load(decoder *gob.Decoder) error
}

// chrPeeker is implemented by mappers whose pattern reads have side
// effects: peekCHR reads $0000-$1FFF without them.
type chrPeeker interface {
	peekCHR(address uint16) byte
}

// cpuCycleMapper is implemented by mappers that count CPU cycles (for
// cycle-based IRQs); cpuCycle runs at the end of every CPU cycle.
type cpuCycleMapper interface {
	cpuCycle()
}

// ppuBusMapper is implemented by mappers that watch the PPU address bus;
// ppuBus sees every address the PPU puts on it.
type ppuBusMapper interface {
	ppuBus(address uint16)
}

// nameTableMapper is implemented by mappers that supply the nametables
// themselves; they get every PPU access to $2000-$3EFF.
type nameTableMapper interface {
	readNameTable(address uint16) byte
	writeNameTable(address uint16, value byte)
}

// cpuWriteWatcher is implemented by mappers that listen to CPU writes the
// cartridge does not decode: $2000-$3FFF (the PPU registers and their
// mirrors) and $4014.
type cpuWriteWatcher interface {
	watchCPUWrite(address uint16, value byte)
}

func NewMapper(console *Console) (Mapper, error) {
	cartridge := console.Cartridge
	switch cartridge.Mapper {
	case 0:
		return NewMapper0(console), nil
	case 1:
		return NewMapper1(console), nil
	case 2:
		return NewMapper2(console), nil
	case 3:
		return NewMapper3(console), nil
	case 4:
		return NewMapper4(console, false), nil
	case 5:
		return NewMapper5(console), nil
	case 7:
		return NewMapper7(console), nil
	case 9:
		return NewMapper9(console, false), nil
	case 10:
		return NewMapper9(console, true), nil
	case 11:
		return NewMapper11(console), nil
	case 24:
		return NewMapper24(console, false), nil
	case 26:
		return NewMapper24(console, true), nil
	case 28:
		return NewMapper28(console), nil
	case 34:
		return NewMapper34(console), nil
	case 40:
		return NewMapper40(console), nil
	case 66:
		return NewMapper66(console), nil
	case 69:
		return NewMapper69(console), nil
	case 78:
		return NewMapper78(console), nil
	case 118:
		return NewMapper4(console, true), nil
	case 180:
		return NewMapper180(console), nil
	case 225:
		return NewMapper225(console), nil
	}
	err := fmt.Errorf("unsupported mapper: %d", cartridge.Mapper)
	return nil, err
}
