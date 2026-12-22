#!/bin/bash
# Builds a signed, notarized Go-NES.dmg for direct download.
#
#   ./release.sh                 # Developer ID signed and notarized
#   ./release.sh --no-notarize   # Developer ID signed, not notarized
#   ./release.sh --adhoc         # self-signed: no Apple account needed, but
#                                # macOS asks users to allow it once
#
# Output: build/release/Go-NES-<version>.dmg. Developer ID releases need, once:
#   - a "Developer ID Application" certificate in the keychain
#   - notarization credentials stored as a keychain profile:
#       xcrun notarytool store-credentials go-nes
# Override with SIGN_IDENTITY, TEAM_ID and NOTARY_PROFILE.
set -euo pipefail
cd "$(dirname "$0")"

NOTARIZE=1 ADHOC=0
case "${1:-}" in
    --no-notarize) NOTARIZE=0 ;;
    --adhoc) NOTARIZE=0 ADHOC=1 ;;
    "") ;;
    *) echo "usage: $0 [--no-notarize | --adhoc]" >&2; exit 2 ;;
esac

SIGN_IDENTITY="${SIGN_IDENTITY:-Developer ID Application}"
NOTARY_PROFILE="${NOTARY_PROFILE:-go-nes}"
if (( ADHOC )); then
    SIGN_IDENTITY="-" TEAM_ID="" TIMESTAMP=""
else
    TIMESTAMP="--timestamp"
fi
if (( !ADHOC )) && [[ -z "${TEAM_ID:-}" ]]; then
    # the team of the first matching certificate, e.g. "... (ABCDE12345)"
    TEAM_ID=$(security find-identity -v -p codesigning | grep "$SIGN_IDENTITY" | head -1 | sed -E 's/.*\(([A-Z0-9]{10})\)".*/\1/')
fi
(( ADHOC )) || [[ -n "$TEAM_ID" ]] || { echo "No \"$SIGN_IDENTITY\" certificate found." >&2; exit 1; }

VERSION=$(sed -nE 's/^ *MARKETING_VERSION: "?([^"]+)"?/\1/p' project.yml)
OUT=build/release
APP="$OUT/Go-NES.app"
DMG="$OUT/Go-NES-$VERSION.dmg"
rm -rf "$OUT"
mkdir -p "$OUT"

step() { printf '\n== %s\n' "$*"; }

step "Building Go-NES $VERSION ($( (( ADHOC )) && echo self-signed || echo "team $TEAM_ID"))"
xcodegen generate >/dev/null
xcodebuild -project Go-NES.xcodeproj -scheme Go-NES -configuration Release \
    -derivedDataPath build/DerivedDataRelease \
    CODE_SIGN_IDENTITY="$SIGN_IDENTITY" DEVELOPMENT_TEAM="$TEAM_ID" \
    CODE_SIGN_STYLE=Manual ENABLE_HARDENED_RUNTIME=YES \
    OTHER_CODE_SIGN_FLAGS="$TIMESTAMP" CODE_SIGN_INJECT_BASE_ENTITLEMENTS=NO \
    clean build -quiet
ditto build/DerivedDataRelease/Build/Products/Release/Go-NES.app "$APP"

step "Checking the signature"
codesign --verify --strict --deep --verbose=2 "$APP"
codesign -dvv "$APP" 2>&1 | grep -E "^(Authority|TeamIdentifier|Timestamp|Runtime)" || true

notarize() {
    xcrun notarytool submit "$1" --keychain-profile "$NOTARY_PROFILE" --wait --timeout 30m
}

if (( NOTARIZE )); then
    step "Notarizing the app"
    ditto -c -k --keepParent "$APP" "$OUT/Go-NES.zip"
    notarize "$OUT/Go-NES.zip"
    xcrun stapler staple "$APP"
    rm "$OUT/Go-NES.zip"
fi

step "Making the disk image"
STAGE="$OUT/dmg"
mkdir -p "$STAGE"
ditto "$APP" "$STAGE/Go-NES.app"
ln -s /Applications "$STAGE/Applications"
hdiutil create -volname "Go-NES" -srcfolder "$STAGE" -fs APFS -format ULFO -ov "$DMG" -quiet
rm -rf "$STAGE"
# A self-signed disk image would itself be checked, and refused, when
# opened after a download; an unsigned one isn't, and macOS checks the app
# when it starts instead. Only a Developer ID image is signed.
(( ADHOC )) || codesign --sign "$SIGN_IDENTITY" $TIMESTAMP "$DMG"

if (( NOTARIZE )); then
    step "Notarizing the disk image"
    notarize "$DMG"
    xcrun stapler staple "$DMG"
    step "Gatekeeper"
    spctl --assess --type execute --verbose "$APP"
    spctl --assess --type open --context context:primary-signature --verbose "$DMG"
fi

step "Done: $DMG"
