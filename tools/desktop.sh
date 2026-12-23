#!/bin/sh
# Local window. No entitlements, browser APIs or login service.
set -eu
test "$(uname -s)" = Darwin || { echo 'The desktop window requires macOS.' >&2; exit 1; }
export MACOSX_DEPLOYMENT_TARGET=13.0
out=bin/desktop
app="dist/singleflight.app/Contents"
target="$(uname -m)-apple-macosx$MACOSX_DEPLOYMENT_TARGET"
compile() {
    swiftc -swift-version 5 -target "$target" -warnings-as-errors -Osize -gnone \
        -whole-module-optimization -import-objc-header "$out/desk.h" \
        -file-prefix-map "$PWD"=. -Xlinker -S -Xlinker -x "$out/desk.a" \
        macos/desktop/Desk.swift macos/desktop/Window.swift macos/desktop/Setup.swift macos/desktop/Activity.swift "$@"
}
case "$1" in
    build)
        mkdir -p "$out" "$app/MacOS" "$app/Resources"
        CGO_ENABLED=1 go build -trimpath -buildvcs=false -buildmode=c-archive \
            -ldflags="-s -w -buildid=" -o "$out/desk.a" ./cmd/desktop
        compile macos/desktop/App.swift -o "$app/MacOS/Singleflight"
        cp macos/desktop/Info.plist "$app/"
        cp macos/Singleflight.icns "$app/Resources/"
        plutil -lint "$app/Info.plist"
        codesign --force --sign - --timestamp=none --options runtime "$(dirname "$app")"
        codesign --verify --strict "$(dirname "$app")"
        ;;
    test)
        compile tests/DesktopTests.swift -o "$out/tests"
        python3 tests/desktop.py
        ;;
    *) exit 2 ;;
esac
