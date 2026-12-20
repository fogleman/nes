# Test ROMs

NES accuracy test ROMs, run by `romtest_test.go` (`go test ./nes`; skip
them with `go test -short ./nes`).

Copied from https://github.com/christopherpow/nes-test-roms (a collection of
community test ROMs, mostly by Shay Green "blargg", plus cpu_exec_space and
ppu_read_buffer by Joel Yliluoma "Bisqwit"). That repository has no license
file; the ROMs are widely redistributed for emulator testing. See each
author's documentation in the source repository for details.

Not included: `cpu_dummy_reads` (reports only on screen; the same check is
covered by `instr_misc/03-dummy_reads`).

`mmc3_test_2/` (blargg, same source) tests the MMC3 scanline counter and
IRQ. `6-MMC3_alt` tests the older revision A chip and is a known failure:
the emulator implements revision B, like most games' chips.

## Holy Mapperel

`holy_mapperel/` holds the test ROMs of Holy Mapperel v0.02 by Damian
Yerrick (https://github.com/pinobatch/holy-mapperel), a cartridge board
test that detects the mapper and memory sizes and checks the banking. It is
distributed under the zlib license, included as `holy_mapperel/LICENSE`.
The file names describe each board, and `TestHolyMapperel` in
`mapper_test.go` checks the results the ROM prints on screen against them.
