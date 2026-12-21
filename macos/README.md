# NES for macOS

A native macOS front end for the emulator: SwiftUI/AppKit and Metal on top
of the Go core, which is built as a C library (`libnes/`).

Requires macOS 26 or later on Apple Silicon, Xcode, Go and
[XcodeGen](https://github.com/yonaskolb/XcodeGen) (`brew install xcodegen`).

## Build

    cd macos
    xcodegen generate     # creates NES.xcodeproj from project.yml
    open NES.xcodeproj    # or: xcodebuild -scheme NES build

The Xcode build runs `build-libnes.sh`, which compiles the Go core into
`build/libnes/`. Regenerate the project after adding or removing source files.

## Use

Open a ROM with File › Open (⌘O), by dropping a `.nes` file on the Dock icon,
or with Open With in Finder. Each game plays in its own window, so several can
run at once; only the active window's game is heard, and the Console menu acts
on it. Dropping a ROM on a window replaces that window's game. Opening a game
that is already open brings its window to the front.

A game resumes where it was left; its state is saved when you close its
window or quit. Saves are kept in `~/.nes`, shared with the GLFW version.

Keys are the GLFW version's defaults (see the main README): arrows, Z/X for
A/B, A/S for turbo, Return for Start, right Shift for Select; player 2 on
I/J/K/L, H/G, U/Y, P, O. 0-9 load a save state, Shift+0-9 save one. The
Console menu has Pause (⌘P), Reset (⌘R) and the save state slots.

`NES_TIMING=1` makes the app print frame timing for each game once a second.
