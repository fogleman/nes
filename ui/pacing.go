package ui

import (
	"math"

	"github.com/fogleman/nes/nes"
)

// nesFrameRate is the NTSC NES's frame rate: 341 x 262 PPU dots per frame,
// less the dot skipped on every other frame, at 3 dots per CPU cycle.
const nesFrameRate = nes.CPUFrequency * 3 / (341*262 - 0.5)

// lockTolerance is how close (relative) the display's refresh rate, or a
// whole fraction of it, must be to the NES frame rate for the emulation to
// follow the display instead. 60 Hz is 0.16% off.
const lockTolerance = 0.01

// maxFramesPerUpdate bounds the catch-up after a stall (a dragged window,
// a slow frame): beyond it the schedule restarts instead of racing.
const maxFramesPerUpdate = 4

// frameTimeFor returns the time between NES frames on a display with the
// given refresh rate, and the resulting emulation speed relative to a real
// NES. When the refresh rate is close to a multiple of the NES's (60, 120,
// 240 Hz) the emulation runs exactly one frame per that many refreshes, so
// frames do not drift against the display and each is shown equally long;
// otherwise it runs at the NES's own rate.
func frameTimeFor(refresh float64) (float64, float64) {
	if refresh > 0 {
		for k := 1; k <= 4; k++ {
			if math.Abs(refresh/float64(k)-nesFrameRate)/nesFrameRate < lockTolerance {
				frameTime := float64(k) / refresh
				return frameTime, (1 / nesFrameRate) / frameTime
			}
		}
	}
	return 1 / nesFrameRate, 1
}

// framePacer schedules NES frames on a fixed timeline: frame i is due at
// start + i * frameTime. Scheduling from the start, rather than adding up
// the time between wake-ups, keeps timer jitter from accumulating.
type framePacer struct {
	started   bool
	start     float64
	frameTime float64
	count     int // frames run since start
}

// frames returns how many frames are due at time t (in seconds) and when
// the next one will be.
func (p *framePacer) frames(t, frameTime float64) (int, float64) {
	if !p.started || frameTime != p.frameTime || t < p.start {
		p.restart(t, frameTime)
	}
	due := int((t-p.start)/frameTime) + 1
	n := max(due-p.count, 0)
	if n > maxFramesPerUpdate {
		// fell behind (or resumed after a pause): start a new timeline
		p.restart(t, frameTime)
		n = 1
	}
	p.count += n
	return n, p.start + float64(p.count)*frameTime
}

func (p *framePacer) restart(t, frameTime float64) {
	p.started, p.start, p.frameTime, p.count = true, t, frameTime, 0
}

// audioTarget is how many samples the audio queue should hold, about
// 23 ms: enough to ride out a late frame, little enough to keep sound in
// step with the picture.
const audioTarget = 1024

// maxRateCorrection bounds the adjustment of the audio sample rate that
// keeps the queue at audioTarget: 0.5% is far below what the ear notices
// as a change of pitch.
const maxRateCorrection = 0.005

// audioRate returns the sample rate the APU should produce, per emulated
// second, so that at the given emulation speed the audio queue holding
// queued samples settles at audioTarget.
func audioRate(speed float64, queued int) float64 {
	e := float64(audioTarget-queued) / audioTarget
	e = min(max(e, -1), 1)
	return audioSampleRate / speed * (1 + e*maxRateCorrection)
}
