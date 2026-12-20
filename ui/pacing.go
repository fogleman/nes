package ui

import (
	"math"

	"github.com/fogleman/nes/nes"
)

// nesFrameRate is the NTSC NES's frame rate: 341 x 262 PPU dots per frame,
// less the dot skipped on every other frame, at 3 dots per CPU cycle.
const nesFrameRate = nes.CPUFrequency * 3 / (341*262 - 0.5)

// lockTolerance is how close (relative) the display's refresh rate, or a
// whole fraction of it, must be to the NES frame rate to run one NES frame
// per that many refreshes. 60 Hz is 0.16% off.
const lockTolerance = 0.01

// maxFramesPerUpdate bounds the catch-up after a stall (a dragged window,
// a slow frame), so the emulation skips ahead instead of racing.
const maxFramesPerUpdate = 4

// framePacer decides how many whole NES frames to run on each display
// refresh. When the refresh rate is a multiple of about 60 Hz (60, 120,
// 240 Hz) it runs exactly one frame every refreshes-per-frame refreshes, so
// every frame is shown for the same time; the emulation then runs at the
// display's pace, a fraction of a percent off the NES's, which the audio
// rate absorbs. Otherwise it runs frames against the clock.
type framePacer struct {
	period  float64 // measured time between refreshes (moving average)
	samples int     // refreshes measured
	acc     float64 // time owed to the emulation
}

// frames returns how many NES frames to run for a refresh dt seconds after
// the previous one, and the emulation speed relative to a real NES.
func (p *framePacer) frames(dt float64) (int, float64) {
	if dt <= 0 || dt > 0.25 {
		// first refresh, or back from a pause: start over
		p.acc = 0
		return 1, 1
	}
	if p.samples < 1000 {
		p.samples++
	}
	alpha := 1 / float64(min(p.samples, 60))
	if p.period == 0 {
		p.period = dt
	} else if dt < p.period*3 { // ignore stalls
		p.period += (dt - p.period) * alpha
	}

	frameTime, speed := 1/nesFrameRate, 1.0
	if p.samples >= 30 {
		refresh := 1 / p.period
		for k := 1; k <= 4; k++ {
			if math.Abs(refresh/float64(k)-nesFrameRate)/nesFrameRate < lockTolerance {
				// whole refreshes: count dt in refresh periods so timer
				// jitter does not move frames between refreshes
				dt = math.Round(dt/p.period) * p.period
				frameTime = float64(k) * p.period
				speed = (1 / nesFrameRate) / frameTime
				break
			}
		}
	}

	p.acc += dt
	n := 0
	// a little slack, so a refresh that is a hair early still gets its frame
	for p.acc >= frameTime*0.98 && n < maxFramesPerUpdate {
		p.acc -= frameTime
		n++
	}
	if n == maxFramesPerUpdate {
		p.acc = 0
	}
	return n, speed
}

// audioTarget is how many samples the audio queue should hold, about
// 23 ms: enough to ride out a late refresh, little enough to keep sound
// in step with the picture.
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
