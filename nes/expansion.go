package nes

import "math"

// Expansion audio: sound chips on the cartridge. A Famicom mixes the
// cartridge's audio with its own; an NES only does so with a modification.
// The chips here are written from the NESdev wiki's descriptions:
// https://www.nesdev.org/wiki/VRC6_audio
// https://www.nesdev.org/wiki/MMC5_audio
// https://www.nesdev.org/wiki/Sunsoft_5B_audio

// expansionAudio is implemented by mappers with a sound chip. The mapper
// clocks the chip itself (every CPU cycle); audioOutput gives the chip's
// current output, which the APU adds to its own.
type expansionAudio interface {
	audioOutput() float32
}

// Mixing levels, relative to the APU's mixer, whose single pulse channel
// at full volume gives pulseTable[15] (about 0.149).
const (
	// The VRC6's pulses at full volume are about as loud as the APU's;
	// its 6-bit DAC is linear.
	vrc6Level = 0.149 / 15
	// The MMC5's PCM channel matches the APU's DMC for the same value
	// (whose first steps are about 0.0067 each), but its DAC is linear
	// and 8 bits wide, so it is scaled down to stay in range.
	mmc5PCMLevel = 0.0045
	// One Sunsoft 5B channel at full volume. The 5B is louder than the
	// other expansion chips; this makes one channel about as loud as an
	// APU pulse, so that three of them do not overwhelm the mix.
	sunsoftLevel = 0.15
)

// ---- Konami VRC6: two pulse channels with 16-step duty and a sawtooth

type vrc6Pulse struct {
	Mode    bool   // $x000 bit 7: ignore the duty, output the volume
	Duty    byte   // $x000 bits 4-6: high for Duty+1 of 16 steps
	Volume  byte   // $x000 bits 0-3
	Period  uint16 // 12 bits
	Enabled bool   // $x002 bit 7
	Timer   uint16
	Step    byte // duty position, counting down from 15
}

func (p *vrc6Pulse) write(register uint16, value byte) {
	switch register {
	case 0:
		p.Mode = value&0x80 != 0
		p.Duty = value >> 4 & 7
		p.Volume = value & 0x0F
	case 1:
		p.Period = p.Period&0x0F00 | uint16(value)
	case 2:
		p.Period = p.Period&0x00FF | uint16(value&0x0F)<<8
		p.Enabled = value&0x80 != 0
		if !p.Enabled {
			p.Step = 15 // reset; it starts over when enabled again
		}
	}
}

func (p *vrc6Pulse) clock(shift uint) {
	if !p.Enabled {
		return
	}
	if p.Timer == 0 {
		p.Timer = p.Period >> shift
		p.Step = (p.Step - 1) & 15
	} else {
		p.Timer--
	}
}

func (p *vrc6Pulse) output() byte {
	if p.Enabled && (p.Mode || p.Step <= p.Duty) {
		return p.Volume
	}
	return 0
}

type vrc6Saw struct {
	Rate    byte // $B000 bits 0-5: added to the accumulator
	Period  uint16
	Enabled bool
	Timer   uint16
	Step    byte // 0-13
	Acc     byte
}

func (s *vrc6Saw) write(register uint16, value byte) {
	switch register {
	case 0:
		s.Rate = value & 0x3F
	case 1:
		s.Period = s.Period&0x0F00 | uint16(value)
	case 2:
		s.Period = s.Period&0x00FF | uint16(value&0x0F)<<8
		s.Enabled = value&0x80 != 0
		if !s.Enabled {
			s.Acc, s.Step = 0, 0
		}
	}
}

// clock runs the divider; every time it expires the step advances. The
// rate is added on every second step, and the 14th step clears the
// accumulator, so the saw rises 6 times and falls once.
func (s *vrc6Saw) clock(shift uint) {
	if s.Timer > 0 {
		s.Timer--
		return
	}
	s.Timer = s.Period >> shift
	if !s.Enabled {
		return
	}
	s.Step++
	switch {
	case s.Step == 14:
		s.Step, s.Acc = 0, 0
	case s.Step&1 == 0:
		s.Acc += s.Rate
	}
}

func (s *vrc6Saw) output() byte {
	return s.Acc >> 3
}

type vrc6Audio struct {
	Pulse1, Pulse2 vrc6Pulse
	Saw            vrc6Saw
	Control        byte // $9003: bit 0 halts, bit 1 shifts periods by 4, bit 2 by 8
}

// write handles $9000-$9003, $A000-$A002 and $B000-$B002 (register is
// the address's low 2 bits, after any line swap).
func (a *vrc6Audio) write(address uint16, register uint16, value byte) {
	switch address & 0xF000 {
	case 0x9000:
		if register == 3 {
			a.Control = value
		} else {
			a.Pulse1.write(register, value)
		}
	case 0xA000:
		a.Pulse2.write(register, value)
	case 0xB000:
		a.Saw.write(register, value)
	}
}

func (a *vrc6Audio) clock() {
	if a.Control&1 != 0 {
		return // halted
	}
	var shift uint
	switch {
	case a.Control&4 != 0:
		shift = 8
	case a.Control&2 != 0:
		shift = 4
	}
	a.Pulse1.clock(shift)
	a.Pulse2.clock(shift)
	a.Saw.clock(shift)
}

func (a *vrc6Audio) output() float32 {
	return float32(a.Pulse1.output()+a.Pulse2.output()+a.Saw.output()) * vrc6Level
}

// ---- Nintendo MMC5: two APU-style pulse channels and an 8-bit PCM DAC

// mmc5FramePeriod is how often (in CPU cycles) the MMC5 clocks its
// pulses' envelopes and length counters: about 240 Hz. It has no frame
// sequencer of its own like the APU's $4017.
const mmc5FramePeriod = 7457

type mmc5Audio struct {
	pulse1, pulse2 Pulse
	pcm            byte // DAC value
	pcmRead        bool // $5010 bit 0: PCM from CPU reads of $8000-$BFFF
	frameCycle     int
	odd            bool // the pulse timers run every other CPU cycle
}

func (a *mmc5Audio) write(address uint16, value byte) {
	switch address {
	case 0x5000:
		a.pulse1.writeControl(value)
	case 0x5002:
		a.pulse1.writeTimerLow(value)
	case 0x5003:
		a.pulse1.writeTimerHigh(value)
	case 0x5004:
		a.pulse2.writeControl(value)
	case 0x5006:
		a.pulse2.writeTimerLow(value)
	case 0x5007:
		a.pulse2.writeTimerHigh(value)
	case 0x5010:
		// bit 7 enables an IRQ on a 0 sample, which no game is known to
		// use; it is not emulated
		a.pcmRead = value&1 != 0
	case 0x5011:
		if !a.pcmRead {
			a.setPCM(value)
		}
	case 0x5015:
		a.pulse1.enabled = value&1 != 0
		a.pulse2.enabled = value&2 != 0
		if !a.pulse1.enabled {
			a.pulse1.lengthValue = 0
		}
		if !a.pulse2.enabled {
			a.pulse2.lengthValue = 0
		}
	}
	// $5001 and $5005 would be sweep units, which the MMC5 does not have
}

// setPCM sets the DAC; 0 is not a sample (it would raise the IRQ).
func (a *mmc5Audio) setPCM(value byte) {
	if value != 0 {
		a.pcm = value
	}
}

// readStatus is $5015: whether each pulse's length counter is running.
func (a *mmc5Audio) readStatus() byte {
	var status byte
	if a.pulse1.lengthValue > 0 {
		status |= 1
	}
	if a.pulse2.lengthValue > 0 {
		status |= 2
	}
	return status
}

func (a *mmc5Audio) clock() {
	if a.odd {
		a.pulse1.stepTimer()
		a.pulse2.stepTimer()
	}
	a.odd = !a.odd
	a.frameCycle++
	if a.frameCycle >= mmc5FramePeriod {
		a.frameCycle = 0
		a.pulse1.stepEnvelope()
		a.pulse2.stepEnvelope()
		a.pulse1.stepLength()
		a.pulse2.stepLength()
	}
}

// mmc5PulseOutput is Pulse.output without the APU's silencing of periods
// below 8: the MMC5's pulses can play ultrasonic frequencies.
func mmc5PulseOutput(p *Pulse) byte {
	if !p.enabled || p.lengthValue == 0 || dutyTable[p.dutyMode][p.dutyValue] == 0 {
		return 0
	}
	if p.envelopeEnabled {
		return p.envelopeVolume
	}
	return p.constantVolume
}

func (a *mmc5Audio) output() float32 {
	pulses := pulseTable[mmc5PulseOutput(&a.pulse1)+mmc5PulseOutput(&a.pulse2)]
	return pulses + float32(a.pcm)*mmc5PCMLevel
}

// mmc5AudioState is mmc5Audio for save states.
type mmc5AudioState struct {
	PCM        byte
	PCMRead    bool
	FrameCycle int
	Odd        bool
}

// ---- Sunsoft 5B: a YM2149F with three square channels, noise and an
// envelope

// sunsoftVolume maps the 5-bit DAC level to an amplitude: 1.5 dB a step,
// with levels 0 and 1 silent.
var sunsoftVolume [32]float32

func init() {
	for i := 2; i < 32; i++ {
		sunsoftVolume[i] = float32(math.Pow(10, -1.5*float64(31-i)/20)) * sunsoftLevel
	}
}

type sunsoftAudio struct {
	Select    byte     // $C000: register number; writes are ignored if bits 4-7 are set
	Regs      [16]byte // the chip's registers
	Prescaler byte     // CPU cycles, 0-15: the chip's counters run every 16
	Tone      [3]uint16
	ToneHigh  [3]bool
	Noise     uint16
	LFSR      uint32 // 17 bits
	Env       uint16
	EnvStep   byte // 0-31 within the current ramp
	EnvAttack bool // the ramp rises
	EnvHold   bool // the envelope stopped
}

func newSunsoftAudio() sunsoftAudio {
	return sunsoftAudio{LFSR: 1}
}

// write handles $C000-$FFFF.
func (a *sunsoftAudio) write(address uint16, value byte) {
	if address < 0xE000 {
		a.Select = value
		return
	}
	if a.Select&0xF0 != 0 {
		return
	}
	r := a.Select & 0x0F
	a.Regs[r] = value
	if r == 0x0D { // a new envelope shape restarts the envelope
		a.EnvStep, a.Env, a.EnvHold = 0, 0, false
		a.EnvAttack = value&4 != 0
	}
}

// period returns a 12- or 16-bit period from two registers; 0 acts as 1.
func (a *sunsoftAudio) period(low, high byte, mask uint16) uint16 {
	p := (uint16(a.Regs[high])<<8 | uint16(a.Regs[low])) & mask
	if p == 0 {
		return 1
	}
	return p
}

func (a *sunsoftAudio) clock() {
	a.Prescaler++
	if a.Prescaler < 16 {
		return
	}
	a.Prescaler = 0
	// each tone flips every period ticks: Clock / (32 * period) Hz
	for i := range a.Tone {
		a.Tone[i]++
		if a.Tone[i] >= a.period(byte(2*i), byte(2*i+1), 0x0FFF) {
			a.Tone[i] = 0
			a.ToneHigh[i] = !a.ToneHigh[i]
		}
	}
	// the noise makes a new bit every 2 * period ticks
	noise := uint16(a.Regs[6] & 0x1F)
	if noise == 0 {
		noise = 1
	}
	a.Noise++
	if a.Noise >= 2*noise {
		a.Noise = 0
		bit := (a.LFSR ^ a.LFSR>>3) & 1
		a.LFSR = a.LFSR>>1 | bit<<16
	}
	// the envelope takes a step every period ticks
	a.Env++
	if a.Env >= a.period(0x0B, 0x0C, 0xFFFF) {
		a.Env = 0
		a.stepEnvelope()
	}
}

// stepEnvelope advances the envelope by one of its 32 steps. At the end of
// a ramp the shape register ($0D: continue, attack, alternate, hold)
// decides what happens.
func (a *sunsoftAudio) stepEnvelope() {
	if a.EnvHold {
		return
	}
	a.EnvStep++
	if a.EnvStep < 32 {
		return
	}
	shape := a.Regs[0x0D]
	cont, alternate, hold := shape&8 != 0, shape&2 != 0, shape&1 != 0
	switch {
	case !cont: // one ramp, then silence
		a.EnvHold, a.EnvAttack, a.EnvStep = true, false, 31
	case hold: // stop at the end of the ramp, or flipped
		a.EnvHold, a.EnvStep = true, 31
		if alternate {
			a.EnvAttack = !a.EnvAttack
		}
	default: // repeat, reversing direction if alternating
		a.EnvStep = 0
		if alternate {
			a.EnvAttack = !a.EnvAttack
		}
	}
}

func (a *sunsoftAudio) envelopeLevel() byte {
	if a.EnvAttack {
		return a.EnvStep
	}
	return 31 - a.EnvStep
}

func (a *sunsoftAudio) output() float32 {
	mixer := a.Regs[7]
	noise := a.LFSR&1 != 0
	var out float32
	for i := 0; i < 3; i++ {
		toneOff := mixer>>i&1 != 0
		noiseOff := mixer>>(i+3)&1 != 0
		if !(toneOff || a.ToneHigh[i]) || !(noiseOff || noise) {
			continue
		}
		v := a.Regs[8+i]
		level := 2*(v&0x0F) + 1 // a fixed volume uses the odd levels
		if v&0x10 != 0 {
			level = a.envelopeLevel()
		}
		out += sunsoftVolume[level]
	}
	return out
}
