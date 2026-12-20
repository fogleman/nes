package ui

import (
	"encoding/binary"
	"math"
	"time"

	"github.com/ebitengine/oto/v3"
)

const (
	audioSampleRate   = 44100
	audioBytesPerSamp = 4 // float32, mono
)

type Audio struct {
	context    *oto.Context
	player     *oto.Player
	sampleRate float64
	channel    chan float32
}

func NewAudio() *Audio {
	a := Audio{}
	a.channel = make(chan float32, audioSampleRate)
	return &a
}

func (a *Audio) Start() error {
	context, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate:   audioSampleRate,
		ChannelCount: 1,
		Format:       oto.FormatFloat32LE,
		BufferSize:   50 * time.Millisecond,
	})
	if err != nil {
		return err
	}
	<-ready
	if err := context.Err(); err != nil {
		return err
	}
	a.context = context
	a.sampleRate = audioSampleRate

	a.player = context.NewPlayer(a)
	// keep the player's read-ahead small so emulated sound stays in sync
	a.player.SetBufferSize(audioSampleRate / 20 * audioBytesPerSamp)
	a.player.Play()
	return nil
}

// SetVolume sets the output volume, from 0 (silent) to 1 (full).
func (a *Audio) SetVolume(volume float64) {
	if a.player != nil {
		a.player.SetVolume(volume)
	}
}

func (a *Audio) Stop() error {
	if a.player == nil {
		return nil
	}
	a.player.Pause()
	return nil
}

// Read implements io.Reader for the oto player. It drains samples produced
// by the APU and pads with silence when none are available, so playback
// never blocks the emulator.
func (a *Audio) Read(p []byte) (int, error) {
	n := len(p) / audioBytesPerSamp
	for i := range n {
		var sample float32
		select {
		case sample = <-a.channel:
		default:
		}
		binary.LittleEndian.PutUint32(p[i*audioBytesPerSamp:], math.Float32bits(sample))
	}
	return n * audioBytesPerSamp, nil
}
