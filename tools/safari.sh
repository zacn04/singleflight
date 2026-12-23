#!/bin/sh
# Build the local app without starting it, granting permissions or editing
# login items. The fixture executable contains no real permission requests.
set -eu
test "$(uname -s)" = Darwin || { echo 'Safari requires macOS.' >&2; exit 1; }
export MACOSX_DEPLOYMENT_TARGET=13.0
out=bin/safari
app="dist/singleflight for Safari.app"
target="$(uname -m)-apple-macosx$MACOSX_DEPLOYMENT_TARGET"
compile() {
    swiftc -swift-version 5 -target "$target" -warnings-as-errors -Osize -gnone \
        -whole-module-optimization -import-objc-header "$out/flight.h" \
        -file-prefix-map "$PWD"=. -Xlinker -S -Xlinker -x "$out/flight.a" "$@"
}
case "$1" in
    build)
        mkdir -p "$out" "$app/Contents/MacOS" "$app/Contents/Resources"
        CGO_ENABLED=1 go build -trimpath -buildvcs=false -buildmode=c-archive \
            -ldflags="-s -w -buildid=" -o "$out/flight.a" ./cmd/safari
        compile macos/*.swift -o "$app/Contents/MacOS/SingleflightSafari"
        cp macos/Info.plist "$app/Contents/"
        cp macos/Singleflight.icns "$app/Contents/Resources/"
        plutil -lint "$app/Contents/Info.plist" macos/Safari.entitlements
        codesign --force --sign - --timestamp=none --options runtime --entitlements macos/Safari.entitlements "$app"
        codesign --verify --strict "$app"
        ;;
    test)
        compile macos/Flight.swift macos/Safari.swift tests/SafariTests.swift -o "$out/tests"
        python3 tests/safari.py
        ;;
    icons)
        dir="$out/Singleflight.iconset"
        mkdir -p "$dir"
        for size in 16 32 128 256 512; do
            rsvg-convert -w "$size" -h "$size" -o "$dir/icon_${size}x${size}.png" extension/icons/singleflight.svg
            rsvg-convert -w "$((2*size))" -h "$((2*size))" -o "$dir/icon_${size}x${size}@2x.png" extension/icons/singleflight.svg
        done
        iconutil -c icns -o macos/Singleflight.icns "$dir"
        ;;
    *) exit 2 ;;
esac
