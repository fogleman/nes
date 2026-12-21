// Command libnes builds the emulator core as a C library for the macOS app:
//
//	go build -buildmode=c-archive -o libnes.a ./macos/libnes
//
// It exposes a console through an opaque handle. All calls on one handle
// must come from one thread at a time.
//
// Save states and battery RAM are kept in ~/.nes, keyed by the ROM's MD5,
// in the same files the GLFW frontend uses, so both share saves.
package main

/*
#include <stdbool.h>
#include <stdint.h>
*/
import "C"

import (
	"crypto/md5"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"runtime/cgo"
	"unsafe"

	"github.com/fogleman/nes/nes"
)

const (
	frameWidth  = 256
	frameHeight = 240
)

type session struct {
	console  *nes.Console
	hash     string
	audio    chan float32
	runAhead int // frames shown ahead of the game
}

func main() {}

func get(h C.uintptr_t) *session {
	return cgo.Handle(h).Value().(*session)
}

// writeError copies msg into buf (NUL-terminated, truncated to size).
func writeError(buf *C.char, size C.int, msg string) {
	if buf == nil || size <= 0 {
		return
	}
	dst := unsafe.Slice((*byte)(unsafe.Pointer(buf)), int(size))
	n := copy(dst[:len(dst)-1], msg)
	dst[n] = 0
}

// nes_open loads the ROM at path and resumes it where it was last left.
// It returns 0 and writes a message to errbuf if the ROM cannot be loaded.
//
//export nes_open
func nes_open(path *C.char, errbuf *C.char, errsize C.int) C.uintptr_t {
	p := C.GoString(path)
	data, err := os.ReadFile(p)
	if err != nil {
		writeError(errbuf, errsize, err.Error())
		return 0
	}
	console, err := nes.NewConsole(p)
	if err != nil {
		writeError(errbuf, errsize, err.Error())
		return 0
	}
	s := &session{
		console: console,
		hash:    fmt.Sprintf("%x", md5.Sum(data)),
		audio:   make(chan float32, 48000),
	}
	console.SetAudioChannel(s.audio)
	s.load(-1)
	return C.uintptr_t(cgo.NewHandle(s))
}

// nes_close saves the game's state, to resume it next time, and frees it.
//
//export nes_close
func nes_close(h C.uintptr_t) {
	s := get(h)
	s.save(-1)
	cgo.Handle(h).Delete()
}

//export nes_reset
func nes_reset(h C.uintptr_t) {
	get(h).console.Reset()
}

// nes_step_frame runs the console until the PPU finishes a frame. With
// run-ahead, the frame it leaves to copy is the one that many frames on.
//
//export nes_step_frame
func nes_step_frame(h C.uintptr_t) {
	s := get(h)
	s.console.StepFrame()
	if s.runAhead > 0 {
		s.console.RunAhead(s.runAhead)
	}
}

// nes_set_run_ahead sets how many frames ahead of the game to show (0:
// none). Each one costs about another frame of emulation.
//
//export nes_set_run_ahead
func nes_set_run_ahead(h C.uintptr_t, frames C.int) {
	get(h).runAhead = max(int(frames), 0)
}

// nes_set_sprite_limit sets whether at most 8 sprites are drawn on a
// scanline, as on the hardware (games flicker sprites to work around
// it), or all of them.
//
//export nes_set_sprite_limit
func nes_set_sprite_limit(h C.uintptr_t, on C.bool) {
	get(h).console.PPU.NoSpriteLimit = !bool(on)
}

// nes_frame_count returns how many frames the PPU has produced.
//
//export nes_frame_count
func nes_frame_count(h C.uintptr_t) C.uint64_t {
	return C.uint64_t(get(h).console.PPU.Frame)
}

// nes_copy_frame copies the last finished 256x240 frame, as RGBA bytes
// (256*240*4 of them), to dst.
//
//export nes_copy_frame
func nes_copy_frame(h C.uintptr_t, dst *C.uint8_t) {
	pix := get(h).console.Buffer().Pix
	copy(unsafe.Slice((*byte)(unsafe.Pointer(dst)), frameWidth*frameHeight*4), pix)
}

// nes_set_buttons sets the buttons held on controller player (0 or 1).
// Bit i of mask is button i: A, B, Select, Start, Up, Down, Left, Right.
//
//export nes_set_buttons
func nes_set_buttons(h C.uintptr_t, player C.int, mask C.uint8_t) {
	var buttons [8]bool
	for i := range buttons {
		buttons[i] = mask&(1<<i) != 0
	}
	if player == 0 {
		get(h).console.SetButtons1(buttons)
	} else {
		get(h).console.SetButtons2(buttons)
	}
}

// nes_set_sample_rate sets the audio sample rate and resets the filters;
// 0 turns audio off.
//
//export nes_set_sample_rate
func nes_set_sample_rate(h C.uintptr_t, rate C.double) {
	get(h).console.SetAudioSampleRate(float64(rate))
}

// nes_adjust_sample_rate changes how many samples per emulated second are
// produced without resetting the filters, to keep the output fed.
//
//export nes_adjust_sample_rate
func nes_adjust_sample_rate(h C.uintptr_t, rate C.double) {
	get(h).console.AdjustAudioSampleRate(float64(rate))
}

// nes_read_audio moves up to max mono samples produced so far to dst and
// returns how many it moved.
//
//export nes_read_audio
func nes_read_audio(h C.uintptr_t, dst *C.float, max C.int) C.int {
	out := unsafe.Slice((*float32)(unsafe.Pointer(dst)), int(max))
	ch := get(h).audio
	n := 0
	for n < len(out) {
		select {
		case v := <-ch:
			out[n] = v
			n++
		default:
			return C.int(n)
		}
	}
	return C.int(n)
}

// nes_save_slot saves the game to slot 0-9; it returns 0 on success.
//
//export nes_save_slot
func nes_save_slot(h C.uintptr_t, slot C.int) C.int {
	if get(h).save(int(slot)) != nil {
		return -1
	}
	return 0
}

// nes_load_slot loads the game from slot 0-9; it returns 0 on success and
// leaves the game as it was if the slot is empty or unreadable.
//
//export nes_load_slot
func nes_load_slot(h C.uintptr_t, slot C.int) C.int {
	if get(h).console.LoadState(savePath(get(h).hash, int(slot))) != nil {
		return -1
	}
	return 0
}

// nes_render_title runs the ROM at path from power-on, without sound and
// without touching its saves, until it shows a title screen, and copies
// that frame (256x240 RGBA) to dst. A title screen is taken to be the
// first picture, from minFrames on, with some colour that has barely
// changed for a second (intros keep moving; title screens wait); failing
// that, the frame at maxFrames. Returns 0, or -1 if the ROM cannot be
// loaded or run. Safe to call from several threads at once.
//
//export nes_render_title
func nes_render_title(path *C.char, minFrames, maxFrames C.int, dst *C.uint8_t) (result C.int) {
	// a ROM the core can't run must not take the app down with it
	defer func() {
		if recover() != nil {
			result = -1
		}
	}()
	console, err := nes.NewConsole(C.GoString(path))
	if err != nil {
		return -1
	}
	console.Reset()
	var previous []byte
	still := 0 // half-second steps without change
	for frame := 1; frame <= int(maxFrames); frame++ {
		console.StepFrame()
		if frame%30 != 0 {
			continue
		}
		pix := append([]byte(nil), console.Buffer().Pix...)
		if previous != nil && colorful(pix) && changedFraction(previous, pix) < 0.03 {
			still++
		} else {
			still = 0
		}
		previous = pix
		if frame >= int(minFrames) && still >= 2 {
			break
		}
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(dst)), frameWidth*frameHeight*4), console.Buffer().Pix)
	return 0
}

// colorful reports whether an RGBA picture has at least 4 distinct colours,
// sampling every 4th pixel of every 4th row.
func colorful(pix []byte) bool {
	seen := map[uint32]bool{}
	for y := 0; y < frameHeight; y += 4 {
		for x := 0; x < frameWidth; x += 4 {
			i := (y*frameWidth + x) * 4
			seen[uint32(pix[i])<<16|uint32(pix[i+1])<<8|uint32(pix[i+2])] = true
			if len(seen) >= 4 {
				return true
			}
		}
	}
	return false
}

// changedFraction returns the fraction of pixels (every other one of every
// other row) that differ between two RGBA pictures.
func changedFraction(a, b []byte) float64 {
	n, changed := 0, 0
	for y := 0; y < frameHeight; y += 2 {
		for x := 0; x < frameWidth; x += 2 {
			i := (y*frameWidth + x) * 4
			n++
			if a[i] != b[i] || a[i+1] != b[i+1] || a[i+2] != b[i+2] {
				changed++
			}
		}
	}
	return float64(changed) / float64(n)
}

// load resumes the given snapshot (-1: the automatic one), or failing
// that resets the console and restores its battery RAM.
func (s *session) load(snapshot int) {
	if err := s.console.LoadState(savePath(s.hash, snapshot)); err == nil {
		return
	}
	s.console.Reset()
	cartridge := s.console.Cartridge
	if cartridge.Battery != 0 {
		if sram, err := readSRAM(sramPath(s.hash, snapshot), len(cartridge.SRAM)); err == nil {
			cartridge.SRAM = sram
		}
	}
}

func (s *session) save(snapshot int) error {
	cartridge := s.console.Cartridge
	if cartridge.Battery != 0 {
		writeSRAM(sramPath(s.hash, snapshot), cartridge.SRAM)
	}
	return s.console.SaveState(savePath(s.hash, snapshot))
}

func nesDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".nes")
}

func savePath(hash string, snapshot int) string {
	if snapshot >= 0 {
		return filepath.Join(nesDir(), "save", fmt.Sprintf("%s-%d.dat", hash, snapshot))
	}
	return filepath.Join(nesDir(), "save", hash+".dat")
}

func sramPath(hash string, snapshot int) string {
	if snapshot >= 0 {
		return filepath.Join(nesDir(), "sram", fmt.Sprintf("%s-%d.dat", hash, snapshot))
	}
	return filepath.Join(nesDir(), "sram", hash+".dat")
}

func writeSRAM(filename string, sram []byte) error {
	if err := os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
		return err
	}
	return os.WriteFile(filename, sram, 0644)
}

func readSRAM(filename string, size int) ([]byte, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	sram := make([]byte, size)
	if err := binary.Read(file, binary.LittleEndian, sram); err != nil {
		return nil, err
	}
	return sram, nil
}
