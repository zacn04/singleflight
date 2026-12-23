#!/bin/sh
# This target builds the optional menu app without activating Accessibility.
set -eu
test "$(uname -s)" = Darwin || { echo 'The desktop guard requires macOS.' >&2; exit 1; }
export MACOSX_DEPLOYMENT_TARGET=13.0
out=bin/guard
app="dist/singleflight Guard.app"
target="$(uname -m)-apple-macosx$MACOSX_DEPLOYMENT_TARGET"
compile() {
    swiftc -swift-version 5 -target "$target" -warnings-as-errors -Osize -gnone \
        -whole-module-optimization -import-objc-header "$out/guard.h" \
        -file-prefix-map "$PWD"=. -Xlinker -S -Xlinker -x "$out/guard.a" \
        macos/Flight.swift macos/guard/Policy.swift "$@"
}
case "$1" in
    build)
        mkdir -p "$out" "$app/Contents/MacOS" "$app/Contents/Resources"
        CGO_ENABLED=1 go build -trimpath -buildvcs=false -buildmode=c-archive \
            -ldflags="-s -w -buildid=" -o "$out/guard.a" ./cmd/guard
        compile macos/Login.swift macos/Focus.swift macos/guard/Accessibility.swift macos/guard/Input.swift macos/guard/Guard.swift macos/guard/main.swift -o "$app/Contents/MacOS/SingleflightGuard"
        cp macos/guard/Info.plist "$app/Contents/"
        cp macos/Singleflight.icns "$app/Contents/Resources/"
        plutil -lint "$app/Contents/Info.plist"
        codesign --force --sign - --timestamp=none --options runtime "$app"
        codesign --verify --strict "$app"
        ;;
    test)
        compile macos/Focus.swift tests/GuardTests.swift -o "$out/tests"
        python3 tests/guard.py
        ;;
    *) exit 2 ;;
esac
