#!/bin/sh
# Builds the Go emulator core as a C archive (build/libnes/libnes.a and
# libnes.h) for the Xcode project. Go's build cache keeps reruns fast.
set -e
export PATH="/opt/homebrew/bin:/usr/local/go/bin:/usr/local/bin:$HOME/go/bin:$PATH"
cd "$(dirname "$0")"
out="build/libnes"
mkdir -p "$out"
CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 \
	CGO_CFLAGS="-mmacosx-version-min=26.0" \
	CGO_LDFLAGS="-mmacosx-version-min=26.0" \
	go build -buildmode=c-archive -trimpath -o "$out/libnes.a" ./libnes
