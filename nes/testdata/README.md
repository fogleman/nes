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
