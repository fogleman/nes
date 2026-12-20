package nes

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// holyMapperelName decodes Holy Mapperel's ROM names, which describe the
// board: M<mapper>[.<submapper>]_P<PRG ROM>K[_C<CHR ROM>K|_CR<CHR RAM>K]
// [_S<battery RAM>K|_W<work RAM>K][_H|_V].
var holyMapperelName = regexp.MustCompile(`^M(\d+)(?:\.\d+)?_P(\d+)K(?:_(C|CR)(\d+)K)?(?:_[SW](\d+)K)?(?:_[HV])?\.nes$`)

// TestHolyMapperel runs Damian Yerrick's Holy Mapperel cartridge test on
// every board in testdata/holy_mapperel. It detects the mapper, the sizes
// of PRG ROM, CHR ROM/RAM and PRG RAM, tests the banking and prints the
// results on screen; the test reads the screen and checks it against the
// board described by the file name.
func TestHolyMapperel(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping test ROMs in short mode")
	}
	roms, _ := filepath.Glob("testdata/holy_mapperel/*.nes")
	if len(roms) == 0 {
		t.Fatal("no Holy Mapperel ROMs found")
	}
	for _, rom := range roms {
		name := filepath.Base(rom)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := holyMapperelName.FindStringSubmatch(name)
			if m == nil {
				t.Fatalf("unexpected ROM name %s", name)
			}
			mapper, _ := strconv.Atoi(m[1])
			want := []string{
				fmt.Sprintf("%03d ", mapper),
				m[2] + "K PRG ROM",
				"DETAILED TEST RESULT: 0000",
			}
			switch m[3] {
			case "C":
				want = append(want, m[4]+"K CHR ROM OK")
			case "CR":
				size := m[4] + "K"
				if mapper == 0 {
					size = "8K" // NROM cannot bank CHR, so only 8 KiB is visible
				}
				want = append(want, size+" CHR RAM OK")
			default:
				want = append(want, "8K CHR RAM OK")
			}
			if m[5] != "" {
				want = append(want, m[5]+"K PRG RAM OK")
			} else {
				want = append(want, "PRG RAM MISSING")
			}

			console, err := NewConsole(rom)
			if err != nil {
				t.Fatal(err)
			}
			screen := ""
			for frame := 0; frame < 1200 && !strings.Contains(screen, "DETAILED TEST RESULT"); frame++ {
				console.StepFrame()
				if frame%30 == 0 {
					screen = holyMapperelScreen(console)
				}
			}
			for _, w := range want {
				if !strings.Contains(screen, w) {
					t.Errorf("screen lacks %q:\n%s", w, screen)
				}
			}
		})
	}
}

// holyMapperelScreen returns the text in the first nametable. Holy
// Mapperel's font has digits and punctuation at their ASCII codes and
// letters at $01-$1A.
func holyMapperelScreen(console *Console) string {
	var b strings.Builder
	for row := range 30 {
		line := make([]byte, 32)
		for col := range 32 {
			v := console.PPU.Read(0x2000 + uint16(row*32+col))
			switch {
			case v >= 0x01 && v <= 0x1A:
				v += 0x40
			case v < 0x20 || v >= 0x7F:
				v = ' '
			}
			line[col] = v
		}
		b.WriteString(strings.TrimSpace(string(line)) + "\n")
	}
	return b.String()
}
