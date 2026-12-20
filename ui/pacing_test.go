package ui

import (
	"math"
	"math/rand"
	"testing"
)

// runPacer feeds the pacer refreshes at the given rate, with timer jitter
// of up to jitter seconds, and returns the frames run on each refresh
// after it has settled, with the final speed.
func runPacer(rate, jitter float64, refreshes int) ([]int, float64) {
	var p framePacer
	r := rand.New(rand.NewSource(1))
	var counts []int
	var speed float64
	prev := 0.0
	for i := 0; i < refreshes+100; i++ {
		t := float64(i+1)/rate + (r.Float64()*2-1)*jitter
		n, s := p.frames(t - prev)
		prev = t
		if i >= 100 {
			counts = append(counts, n)
			speed = s
		}
	}
	return counts, speed
}

func TestPacerLocksToMultiplesOf60Hz(t *testing.T) {
	for _, c := range []struct {
		rate float64
		k    int // refreshes per frame
	}{{60, 1}, {59.94, 1}, {120, 2}, {119.88, 2}, {240, 4}} {
		counts, speed := runPacer(c.rate, 0.15/c.rate, 1200)
		for i, n := range counts {
			want := 0
			if i%c.k == c.k-1 || c.k == 1 {
				want = 1
			}
			if c.k > 1 {
				// the phase is arbitrary: compare with the first frame
				first := 0
				for counts[first] == 0 {
					first++
				}
				want = 0
				if (i-first)%c.k == 0 {
					want = 1
				}
			}
			if n != want {
				t.Fatalf("%v Hz: refresh %d ran %d frames, want %d (one per %d refreshes)", c.rate, i, n, want, c.k)
			}
		}
		if want := c.rate / float64(c.k) / nesFrameRate; math.Abs(speed-want) > 1e-3 {
			t.Errorf("%v Hz: speed %.5f, want %.5f", c.rate, speed, want)
		}
	}
}

func TestPacerFollowsTheClockOtherwise(t *testing.T) {
	for _, rate := range []float64{50, 75, 144} {
		counts, speed := runPacer(rate, 0.001, int(rate*20))
		total := 0
		for _, n := range counts {
			total += n
		}
		got := float64(total) / 20
		if math.Abs(got-nesFrameRate) > 0.2 {
			t.Errorf("%v Hz: %.2f frames per second, want %.2f", rate, got, nesFrameRate)
		}
		if speed != 1 {
			t.Errorf("%v Hz: speed %v, want 1", rate, speed)
		}
	}
}

func TestPacerCatchUpIsBounded(t *testing.T) {
	var p framePacer
	for range 100 {
		p.frames(1.0 / 60)
	}
	if n, _ := p.frames(0.2); n > maxFramesPerUpdate {
		t.Errorf("ran %d frames after a stall, want at most %d", n, maxFramesPerUpdate)
	}
	if n, _ := p.frames(1.0 / 60); n != 1 {
		t.Errorf("ran %d frames on the refresh after a stall, want 1", n)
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
