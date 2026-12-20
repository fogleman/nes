package ui

import (
	"math"
	"math/rand"
	"testing"
)

func TestFrameTimeFor(t *testing.T) {
	for _, c := range []struct {
		refresh  float64
		perFrame int // refreshes per frame, 0 for the NES's own rate
	}{{60, 1}, {59.94, 1}, {120, 2}, {119.88, 2}, {240, 4}, {50, 0}, {75, 0}, {144, 0}, {0, 0}} {
		frameTime, speed := frameTimeFor(c.refresh)
		want := 1 / nesFrameRate
		if c.perFrame > 0 {
			want = float64(c.perFrame) / c.refresh
		}
		if math.Abs(frameTime-want) > 1e-12 {
			t.Errorf("%v Hz: frame time %v, want %v", c.refresh, frameTime, want)
		}
		if got := speed * frameTime * nesFrameRate; math.Abs(got-1) > 1e-12 {
			t.Errorf("%v Hz: speed %v does not match frame time", c.refresh, speed)
		}
	}
}

// TestPacerRunsOneFramePerWake wakes the pacer when it says the next frame
// is due, a little late or early (timer jitter), and checks that every
// wake-up runs at most one frame and the frames keep their rate.
func TestPacerRunsOneFramePerWake(t *testing.T) {
	var p framePacer
	r := rand.New(rand.NewSource(1))
	frameTime := 1.0 / 60
	now, frames := 10.0, 0
	for range 6000 {
		n, next := p.frames(now, frameTime)
		if n > 1 {
			t.Fatalf("ran %d frames at %v", n, now)
		}
		frames += n
		now = next + (r.Float64()*2-1)*0.0015 // up to 1.5 ms off
	}
	elapsed := now - 10
	if got := float64(frames) / elapsed; math.Abs(got-60) > 0.05 {
		t.Errorf("%.3f frames per second, want 60", got)
	}
}

func TestPacerRestartsAfterAStall(t *testing.T) {
	var p framePacer
	frameTime := 1.0 / 60
	now := 0.0
	for range 100 {
		_, now = p.frames(now, frameTime)
	}
	n, next := p.frames(now+0.5, frameTime)
	if n != 1 {
		t.Errorf("ran %d frames after a stall, want 1", n)
	}
	if math.Abs(next-(now+0.5+frameTime)) > 1e-9 {
		t.Errorf("next frame at %v, want one frame after the stall", next)
	}
}

func TestAudioRate(t *testing.T) {
	if got := audioRate(1, audioTarget); got != audioSampleRate {
		t.Errorf("at the target fill: %v, want %v", got, float64(audioSampleRate))
	}
	if got := audioRate(1, 0); got <= audioSampleRate || got > audioSampleRate*1.006 {
		t.Errorf("empty queue: %v, want a little above %v", got, float64(audioSampleRate))
	}
	// at 99.84% speed (60 Hz display) more samples per emulated second
	if got := audioRate(60/nesFrameRate, audioTarget); math.Abs(got-audioSampleRate*nesFrameRate/60) > 0.01 {
		t.Errorf("at 60 Hz: %v", got)
	}
}
