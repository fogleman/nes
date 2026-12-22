# Go-NES for macOS

A native macOS front end for the emulator: SwiftUI/AppKit and Metal on top
of the Go core, which is built as a C library (`libnes/`).

Requires macOS 26 or later on Apple Silicon, Xcode, Go and
[XcodeGen](https://github.com/yonaskolb/XcodeGen) (`brew install xcodegen`).

## Build

    cd macos
    xcodegen generate     # creates Go-NES.xcodeproj from project.yml
    open Go-NES.xcodeproj # or: xcodebuild -scheme Go-NES build

The Xcode build runs `build-libnes.sh`, which compiles the Go core into
`build/libnes/`. Regenerate the project after adding or removing source files.

## Release

    ./release.sh --adhoc     # self-signed, as the published releases are

This builds Release and writes `build/release/Go-NES-<version>.dmg`, with the
version from `MARKETING_VERSION` in `project.yml`. With a Developer ID
certificate and notarization credentials (`xcrun notarytool
store-credentials go-nes`), `./release.sh` signs with Developer ID and
notarizes and staples both the app and the disk image instead, so macOS
opens it without asking.

## Use

Console › **Take Screenshot** (⌘S) saves the picture as a PNG, 4× with
sharp pixels, where macOS saves screenshots (normally the Desktop).

Window › **Tile Game Windows** (⌥⌘T) arranges the open games in a grid
on the active window's screen, as large as they fit.

Settings › Controls › **Run ahead** shows each frame one frame early, so
games react to buttons 17 ms sooner. Settings › Display › **Reduce sprite
flicker** draws every sprite on a line instead of the NES's 8.

The Library (⌘L, shown at launch) has every ROM in a folder you choose,
subfolders included, with a thumbnail of each; double-click one to play.
Until you choose a folder, it is the folder of the last ROM you opened.
Thumbnails are shared with the GLFW version in `~/.nes/thumbnail`. A missing
one is downloaded from that version's thumbnail site, which sends it the
ROM's MD5; the site has few of them now, so otherwise the ROM is run without
sound until its title screen shows, and that frame is used. Delete a
thumbnail to make it again.

Open a ROM with File › Open (⌘O), by dropping a `.nes` file on the Dock icon,
or with Open With in Finder. Each game plays in its own window, so several can
run at once; only the active window's game is heard, and the Console menu acts
on it. Dropping a ROM on a window replaces that window's game. Opening a game
that is already open brings its window to the front.

A game resumes where it was left; its state is saved when you close its
window or quit. Saves are kept in `~/.nes`, shared with the GLFW version.

Keys default to the GLFW version's (see the main README): arrows, Z/X for
A/B, A/S for turbo, Return for Start, right Shift for Select; player 2 on
I/J/K/L, H/G, U/Y, P, O. 0-9 load a save state, Shift+0-9 save one.

Settings (⌘,) has the GLFW version's display options (sharp or smooth
upscaling, scanline, CRT and LCD effects, colorize, overscan crop), the
volume, and both players' keys: click a key and press the new one; a key
already in use swaps with it. Settings are kept in the app's defaults, not
in `~/.nes/settings.json`. The
Console menu has Pause (⌘P), Reset (⌘R) and the save state slots.

Game controllers play the active window's game: the first connected one is
player 1, the second player 2, alongside the keyboard. Buttons are mapped by
position, like on a NES pad: the right face button is A, the bottom one B, the
top and left ones turbo A and B; + / Menu is Start and − / Back / Share is
Select. Holding both shoulder buttons pauses. A single Joy-Con held sideways
works too: its stick is the D-pad and SL/SR are the shoulders; Home stays
with macOS, so bind Select to another button. Buttons can be rebound in
Settings › Controls (one mapping for every controller); remapping in
System Settings › Game Controllers applies too.

`NES_TIMING=1` makes the app print frame timing for each game once a second;
`NES_PADS=1` logs controllers and button changes.
