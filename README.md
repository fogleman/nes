<p align="center"><img src="docs/icon.png" width="200" alt="go-nes icon"></p>

# go-nes

An NES emulator written in Go, with a native macOS app and a cross-platform
GLFW/OpenGL front end.

go-nes is a fork of Michael Fogleman's [fogleman/nes](https://github.com/fogleman/nes).
That project built the emulator core and the GLFW front end, and it is still
the base of everything here. This fork makes the core more accurate, adds
more mappers, and adds a native macOS app. It branches from fogleman/nes as of
September 2023 (`3880f34`).

![The macOS app's game library](docs/library.png)

## What's new since the fork

### Accuracy

- The CPU is now cycle-driven: every bus access advances the PPU and APU by
  one cycle. Unofficial 6502 opcodes are emulated, as are CPU open bus and
  read-only CHR-ROM.
- The PPU's register accesses are synced to the exact CPU cycle. VBL/NMI
  timing is fixed, and the PPU open bus latch, sprite overflow timing (with
  its evaluation bug) and the backdrop colour are emulated.
- The APU has a cycle-exact frame sequencer, IRQ flags and DMC fixes. IRQ
  timing around the APU and OAM DMA is correct.
- An accuracy test suite runs blargg's test ROMs and others (CPU, PPU, APU,
  timing, MMC3, mapper tests) with `go test ./nes`.
- Expansion audio: the sound chips of the Konami VRC6, the MMC5 and the
  Sunsoft 5B are emulated and mixed with the APU, as on a Famicom.
- Save states are complete. MMC5 state now loads correctly. The MMC3 IRQ
  watcher, the controller shift registers and some PPU sprite state are now
  saved too. Older save states still load.

### Mappers

Added: MMC5 (5), MMC2 (9), MMC4 (10), Color Dreams (11), Konami VRC6 (24,
26), Action 53 (28), BNROM/NINA-001 (34), GxROM (66), Sunsoft FME-7/5B (69),
Irem/Jaleco 78, TxSROM (118) and UNROM variant 180. NES 2.0 headers are read, and the mappers share
a common base. The MMC3's IRQ counter is clocked from PPU A12, as on the
hardware.

### Native macOS app (`macos/`)

A SwiftUI/AppKit and Metal front end, built on the Go core compiled as a C
library. It needs macOS 26 or later on Apple Silicon.

- **Library.** A grid of every ROM in a folder, with title-screen
  thumbnails. Thumbnails the old online collection no longer has are made by
  running the game until its title screen shows.
- **One window per game.** Several games can run at once. Window › Tile Game
  Windows arranges them in a grid.
- **Low latency.** Each game runs on its own thread, paced by
  `CAMetalDisplayLink`, at a steady 60 fps. Frames are drawn one refresh
  ahead, so a button press reaches the screen in about 50 ms.
- **Run ahead (optional).** Hides the games' own one-frame reaction delay.
- **Reduce sprite flicker (on by default).** Draws more than the NES's 8
  sprites per scanline.
- **Display effects.** Metal ports of the GLFW shaders: sharp or smooth
  scaling, scanlines, CRT, LCD and colorize, plus overscan cropping.
- **Game controllers.** Rebindable buttons. Joy-Cons and other pads are
  polled at 240 Hz.
- **Keyboard.** Two players, with rebindable keys.
- **Saves.** Autosave and resume, 10 save-state slots, and screenshots
  (⌘S). Saves and thumbnails are shared with the GLFW version.

### GLFW front end

- PortAudio is replaced by [Oto](https://github.com/ebitengine/oto), so no C
  audio library is needed. GLFW is upgraded to 3.3.
- An in-game menu (Esc) has display shaders, volume, save states and controls.
- Player 2 keyboard controls, rebindable keys, and the standard gamepad
  mapping.
- Frames are paced against the display's refresh by the clock, not vsync
  alone.
- Overscan crop setting. The game list refreshes from its folder while it is
  shown.

## Download

Get `Go-NES-<version>.dmg` from
[Releases](https://github.com/emmanuelay/go-nes/releases). It needs macOS 26
or later on an Apple Silicon Mac. Open the disk image and drag Go-NES to
Applications.

The app is self-signed, not notarized by Apple, so macOS blocks it the first
time you open it. To allow it, once:

1. Open Go-NES. macOS says it can't verify the app; click **Done**.
2. Open **System Settings › Privacy & Security**, scroll down to Security,
   and click **Open Anyway** next to the message about Go-NES.
3. Confirm with your password or Touch ID, then click **Open**.

After that it opens normally.

## Getting the code

You need Go 1.25 or later. The Go module path is still
`github.com/fogleman/nes`, so build from a clone rather than with
`go install`:

    git clone https://github.com/emmanuelay/go-nes.git
    cd go-nes

## Running the macOS app

You need macOS 26 on Apple Silicon, Xcode and
[XcodeGen](https://github.com/yonaskolb/XcodeGen) (`brew install xcodegen`).

    cd macos
    xcodegen generate
    open Go-NES.xcodeproj

Then press ⌘R in Xcode. See [macos/README.md](macos/README.md) for more.

## Running the GLFW version

The GLFW version runs on macOS, Linux and Windows. It uses cgo, so you also
need a C compiler and the OpenGL/windowing libraries:

- **macOS:** the Xcode command line tools (`xcode-select --install`).
- **Linux (Debian/Ubuntu):**
  `sudo apt install gcc libgl1-mesa-dev xorg-dev libasound2-dev`.
- **Windows:** a GCC toolchain such as [MSYS2](https://www.msys2.org/)
  MinGW-w64, on your `PATH`.

Run it straight from the clone, giving it a ROM or a folder of ROMs:

    go run . path/to/game.nes     # play one game
    go run . path/to/roms/        # choose from a menu of the games there

Or build a binary once and run that:

    go build -o nes-bin .
    ./nes-bin path/to/roms/

Without an argument, it shows the ROMs in the current directory. The first
build takes a minute while GLFW compiles; later ones are quick.

## GLFW controls

Two players can play on one keyboard. Both players' keys can be changed in
the in-game menu (Esc, then Controls). They are saved in
`~/.nes/settings.json`.

| Nintendo              | Player 1    | Player 2   |
| --------------------- | ----------- | ---------- |
| Up, Down, Left, Right | Arrow keys  | I, K, J, L |
| Start                 | Enter       | P          |
| Select                | Right Shift | O          |
| A                     | Z           | H          |
| B                     | X           | G          |
| A (Turbo)             | A           | U          |
| B (Turbo)             | S           | Y          |

These keys can't be rebound:
- Esc opens the menu.
- R resets.
- Space takes a screenshot.
- 0–9 load a save state, and Shift+0–9 save one.

Gamepads GLFW recognises use their standard layout. The first connected pad
is player 1, the second player 2. Holding both shoulder buttons opens the
menu.

## Mappers

| Mapper | Board |
| ------ | ----- |
| 0 | NROM |
| 1 | MMC1 |
| 2 | UxROM |
| 3 | CNROM |
| 4 | MMC3 |
| 5 | MMC5, with its sound |
| 7 | AxROM |
| 9, 10 | MMC2, MMC4 |
| 11 | Color Dreams |
| 24, 26 | Konami VRC6, with its sound |
| 28 | Action 53 |
| 34 | BNROM / NINA-001 |
| 40 | SMB2J bootleg |
| 66 | GxROM |
| 69 | Sunsoft FME-7, 5A, 5B (with its sound) |
| 78 | Irem / Jaleco 74161 |
| 118 | TxSROM |
| 180 | UNROM (Crazy Climber) |
| 225 | 52/64-in-1 multicart |

## Saves

Save states, battery RAM, settings and thumbnails are kept in `~/.nes`. They
are keyed by each ROM's MD5 and shared by both front ends.

## Documentation

Interested in writing your own emulator? Curious about the NES internals?

* [NESdev Wiki](https://www.nesdev.org/wiki/Nesdev_Wiki)
* [NES Documentation (PDF)](http://nesdev.com/NESDoc.pdf)
* [6502 CPU Reference](http://www.obelisk.me.uk/6502/reference.html)

## License

MIT; see [LICENSE.md](LICENSE.md). The original code is by Michael Fogleman.
