package nes

import (
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// Accuracy tests: run the test ROMs in testdata/ and read the result each
// ROM reports about itself.
//
// Most ROMs use blargg's protocol: $6001-$6003 hold DE B0 61 once the
// test is running, $6000 holds the status (0x80 running, 0x81 reset
// requested, below 0x80 the result code, 0 = pass) and a text report
// starts at $6004. Older ROMs write their result code to $F8 (1 = pass).
// One ROM only reports on screen; it is checked against the CRC of its
// "passed" screen.
//
// Tests listed in knownFailures are skipped. A known failure that starts
// passing, or a failure with a different result, fails the test so the
// list stays accurate.

const testFrameLimit = 60 * 60 // one emulated minute

// knownFailures maps a test ROM path to the result it currently gives.
var knownFailures = map[string]string{
	"apu_test/rom_singles/1-len_ctr.nes":                    "fail 7",
	"apu_test/rom_singles/2-len_table.nes":                  "fail 1",
	"apu_test/rom_singles/3-irq_flag.nes":                   "fail 4",
	"apu_test/rom_singles/4-jitter.nes":                     "fail 3",
	"apu_test/rom_singles/5-len_timing.nes":                 "fail 2",
	"apu_test/rom_singles/6-irq_flag_timing.nes":            "fail 3",
	"apu_test/rom_singles/7-dmc_basics.nes":                 "fail 9",
	"apu_test/rom_singles/8-dmc_rates.nes":                  "fail 3",
	"cpu_exec_space/test_cpu_exec_space_apu.nes":            "fail 2",
	"cpu_exec_space/test_cpu_exec_space_ppuio.nes":          "fail 3",
	"cpu_interrupts_v2/rom_singles/1-cli_latency.nes":       "fail 3",
	"cpu_interrupts_v2/rom_singles/2-nmi_and_brk.nes":       "fail 1",
	"cpu_interrupts_v2/rom_singles/3-nmi_and_irq.nes":       "fail 1",
	"cpu_interrupts_v2/rom_singles/4-irq_and_dma.nes":       "fail 1",
	"cpu_interrupts_v2/rom_singles/5-branch_delays_irq.nes": "timeout",
	"instr_misc/rom_singles/03-dummy_reads.nes":             "fail 3",
	"instr_misc/rom_singles/04-dummy_reads_apu.nes":         "fail 2",
	// 03-09 also exercise unofficial opcodes, which are stubs
	"instr_test-v5/rom_singles/03-immediate.nes":     "timeout",
	"instr_test-v5/rom_singles/04-zero_page.nes":     "timeout",
	"instr_test-v5/rom_singles/05-zp_xy.nes":         "timeout",
	"instr_test-v5/rom_singles/06-absolute.nes":      "timeout",
	"instr_test-v5/rom_singles/07-abs_xy.nes":        "timeout",
	"instr_test-v5/rom_singles/08-ind_x.nes":         "timeout",
	"instr_test-v5/rom_singles/09-ind_y.nes":         "timeout",
	"instr_timing/rom_singles/1-instr_timing.nes":    "timeout",
	"ppu_open_bus/ppu_open_bus.nes":                  "fail 2",
	"ppu_read_buffer/test_ppu_read_buffer.nes":       "fail 17",
	"ppu_vbl_nmi/rom_singles/02-vbl_set_time.nes":    "fail 1",
	"ppu_vbl_nmi/rom_singles/05-nmi_timing.nes":      "fail 1",
	"ppu_vbl_nmi/rom_singles/06-suppression.nes":     "fail 1",
	"ppu_vbl_nmi/rom_singles/07-nmi_on_timing.nes":   "fail 1",
	"ppu_vbl_nmi/rom_singles/08-nmi_off_timing.nes":  "fail 1",
	"ppu_vbl_nmi/rom_singles/10-even_odd_timing.nes": "fail 3",
	"sprite_overflow_tests/3.Timing.nes":             "fail 5",
	"sprite_overflow_tests/4.Obscure.nes":            "fail 2",
}

// screenPassCRC holds, for ROMs that only report on screen, the CRC-32 of
// the screen they show when they pass.
var screenPassCRC = map[string]uint32{
	"cpu_timing_test6/cpu_timing_test.nes": 0x92a91615,
}

func TestROMs(t *testing.T) {
	var roms []string
	filepath.Walk("testdata", func(path string, info os.FileInfo, err error) error {
		if err == nil && strings.HasSuffix(path, ".nes") {
			rel, _ := filepath.Rel("testdata", path)
			roms = append(roms, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(roms)
	if len(roms) == 0 {
		t.Fatal("no test ROMs found in testdata")
	}
	for path := range knownFailures {
		if _, err := os.Stat(filepath.Join("testdata", path)); err != nil {
			t.Errorf("knownFailures lists missing ROM %s", path)
		}
	}
	for _, rom := range roms {
		t.Run(rom, func(t *testing.T) {
			t.Parallel()
			if testing.Short() {
				t.Skip("skipping test ROMs in short mode")
			}
			result, report := runTestROM(t, rom)
			want, known := knownFailures[rom]
			switch {
			case result == "pass" && known:
				t.Fatalf("now passes; remove it from knownFailures (was %q)", want)
			case result == "pass":
			case known && result == want:
				t.Skipf("known failure: %s %s", result, report)
			case known:
				t.Fatalf("result changed from %q to %q: %s", want, result, report)
			default:
				t.Fatalf("%s: %s", result, report)
			}
		})
	}
}

// runTestROM runs a test ROM to completion and returns its result
// ("pass", "fail N" or "timeout") and its text report.
func runTestROM(t *testing.T, rom string) (string, string) {
	console, err := NewConsole(filepath.Join("testdata", rom))
	if err != nil {
		t.Fatal(err)
	}
	if want, ok := screenPassCRC[rom]; ok {
		return runScreenROM(console, want)
	}
	resetAt := -1
	var lastF8 byte
	f8Stable := 0
	for frame := range testFrameLimit {
		console.StepFrame()
		mem := console.CPU.Memory
		if mem.Read(0x6001) == 0xDE && mem.Read(0x6002) == 0xB0 && mem.Read(0x6003) == 0x61 {
			status := mem.Read(0x6000)
			switch {
			case status == 0x81 && resetAt == -1:
				// the ROM asks for a reset; give it a moment first
				resetAt = frame + 10
			case frame == resetAt:
				console.Reset()
				resetAt = -2
			case status < 0x80:
				report := readReport(mem)
				if status == 0 {
					return "pass", report
				}
				return fmt.Sprintf("fail %d", status), report
			}
			continue
		}
		// older ROMs: a stable non-zero result code at $F8
		f8 := mem.Read(0xF8)
		if f8 != 0 && f8 == lastF8 {
			f8Stable++
		} else {
			f8Stable = 0
		}
		lastF8 = f8
		if f8Stable >= 60 {
			if f8 == 1 {
				return "pass", ""
			}
			return fmt.Sprintf("fail %d", f8), ""
		}
	}
	return "timeout", ""
}

func runScreenROM(console *Console, want uint32) (string, string) {
	for range testFrameLimit {
		console.StepFrame()
		got := crc32.ChecksumIEEE(console.Buffer().Pix)
		if got == want {
			return "pass", ""
		}
	}
	got := crc32.ChecksumIEEE(console.Buffer().Pix)
	return "timeout", fmt.Sprintf("final screen CRC %08x", got)
}

// readReport returns the text a blargg test ROM wrote from $6004, without
// terminal colour codes and with whitespace collapsed.
func readReport(mem Memory) string {
	var sb strings.Builder
	for addr := uint16(0x6004); addr < 0x7000; addr++ {
		b := mem.Read(addr)
		if b == 0 {
			break
		}
		sb.WriteByte(b)
	}
	text := sb.String()
	for {
		i := strings.Index(text, "\x1b[")
		if i < 0 {
			break
		}
		j := strings.IndexByte(text[i:], 'm')
		if j < 0 {
			break
		}
		text = text[:i] + text[i+j+1:]
	}
	return strings.Join(strings.Fields(text), " ")
}
