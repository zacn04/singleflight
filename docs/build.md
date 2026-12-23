# Build, verify and package

The runtime is one Go executable plus an optional unpacked extension, a local Mac window, a desktop guard and a Safari companion. Building uses Go, Make, Node.js and npm. Integration tests also use Python 3.10+, zsh and Playwright's Chromium. macOS is the primary platform. The Linux implementation uses procfs. Windows is unsupported.

## Build from a clean checkout

Use Go 1.26.11 to match the pinned reference toolchain. A compatible Go launcher can [select the requested toolchain](https://go.dev/doc/toolchain) from `go.mod`. Node.js 22+ is required for the scripts. TypeScript 5.9.3 and Playwright 1.61.1 are pinned in the npm lockfile. Run from the repository root.

```sh
go version
node --version
npm --version
go mod download
go mod verify
npm ci --ignore-scripts --no-audit --no-fund
make all
```

`make cli` builds just `bin/singleflight`. `make extension` compiles TypeScript in strict mode and assembles local scripts, static CSS and extension pages in `dist/extension`. No bundler or third-party runtime JavaScript is included. The manifest contains a public key to keep the unpacked extension ID stable.

On macOS, `make ui` builds `bin/singleflight`, `dist/singleflight.app`, `dist/singleflight Guard.app` and `dist/singleflight for Safari.app`. If the project's TypeScript compiler is installed it also prepares the extension folder. `make guard` and `make safari` build individual helpers. The apps use Apple Command Line Tools, Swift, cgo and the macOS SDK. All three target macOS 13 and later, link the Go coordinator directly and use a local ad hoc signature. Building does not launch apps, request access or register anything. See the [Mac window](guide.md#mac-window), [desktop guard](desktop.md) and [Safari installation](safari.md) guides.

For normal use follow [installation](guide.md#install). Tests never require activating the shell hook in your own shell or installing a browser host on your real profile.

## Test

```sh
npx playwright install chromium
make verify
```

The Go race detector needs a supported C toolchain. On Linux, install Playwright's system libraries using your platform's approved process. The [headless extension tests](https://playwright.dev/docs/chrome-extensions) use the full Chromium channel. The headless shell alone is insufficient.

| Command | Checks |
| --- | --- |
| `go vet ./...` | Static checks |
| `go test -race ./...` | Coordinator, time, crash recovery, privacy, file safety, host protocol and adapter classification |
| `npm test` | TypeScript build, route semantics, OpenCode keymap fixtures, fixed extension identity and narrow permissions |
| `make cli && python3 tests/terminal.py` | Parallel subprocess race, interactive zsh, existing terminal discovery, PTYs, signals, status, utilities, synthetic hook events, privacy, ideas, stats, installation and removal |
| `make browser` | Browser fixtures plus the actual Go native host and mock CLI agents |
| `make test-ui` | Local desktop state, unsaved input, Activity consent and clearing, Chrome-family host setup and removal in a temporary home |
| `make test-guard` | Synthetic windows and tabs, shortcut filters, multi-app Pause and Quit restrictions, system exit, recovery, overrides, privacy and mock CLI interaction |
| `SF_GUARD_FIXTURE=1 bin/guard/tests panels` | After `make test-guard` on a Mac with WindowServer, exercise Close, Escape and owner withdrawal on hidden AppKit panels. No Accessibility access needed. |
| `make test-safari` | On macOS, build and verify the app, test its read-only event descriptors with synthetic replies, then check the actual Go ledger against mock CLI sessions |
| `SF_EXTENDED=1 node tests/browser.mjs` | Also wait for a visible heartbeat and a browser worker idle interval after the normal build |
| `make verify` | Standard suites excluding the longer idle interval. On macOS the real Chromium extension also coordinates with synthetic Safari and desktop guard clients in both directions |

The CLI tests point HOME, PATH and ZDOTDIR at disposable fixtures. The discovery tests use `cc` to build small echo programs on private pseudo-terminals. They check only their own process IDs, even when other agents are open. Other integration tests disable discovery in their temporary profiles. Browser tests use a temporary HOME and profile, route page loads to local HTML, block other HTTP resources and disable DNS resolution for external sites. They never contact an AI provider for inference. Fixture screenshots go to the ignored `test-results/` folder. The tests intentionally stop only their own mock child processes. A restrictive sandbox may prevent OS process metadata reads, PTYs or a headless browser launch.

Tests do not establish that a provider's current production UI follows the same routes, that vendor flags have no exceptions, or that a managed installation can load an unpacked extension. The Swift fixtures never launch target apps or request Automation or Accessibility. Live Apple event replies, event taps, accessible tab roles, panel positioning, login persistence and privacy grants need separate [Safari](safari.md#try-it-without-inference) and [desktop](desktop.md#check-coverage-without-sending-a-prompt) checks. Validate changes against official provider documentation. Use synthetic examples when reporting differences.

### Optional installed-tool compatibility tests

```sh
make cli
python3 tests/harnesses.py claude codex opencode opencode2
```

Choose just the names installed locally. These checks are separate from CI. They use disposable home directories, a minimal environment and no model turns. Claude Code runs `--init-only`. Codex uses [`hooks/list`](https://developers.openai.com/codex/app-server/) over stdio to verify discovery without granting trust. OpenCode runs a temporary standalone server and TUI. A fixture plugin creates two empty local conversations. The test checks command interception, direct navigation, Enter, return, an override with zero delay, an unsent draft and process cleanup. These checks run vendor executables, which can have their own network behavior. Run them only where permitted.

To exercise Claude Code's real submission path, run `python3 tests/harnesses.py claude --mock-submission`. An isolated front end pre-binds one synthetic ID, supplies a dummy credential and points Claude Code to a loopback HTTP fixture. It rejects all requests, logs no content and has no upstream. Only the original ID should reach the mock. Codex testing stops at discovery and synthetic hook inputs because hook trust belongs to the user.

Reference versions are Claude Code 2.1.357, Codex CLI 0.179.0 and OpenCode 2.5.0.

## Reproduce a release

```sh
make reproducible
cd dist
shasum -a 256 -c SHA256SUMS
```

The target builds once, extracts the source archive to a temporary directory and rebuilds offline with a fresh Go build cache. It compares both archive hashes. Keep the npm and Go module download caches populated from the initial install. `make package` performs a single pass. It emits `singleflight-VERSION-source.zip`, `singleflight-VERSION-OS-ARCH.zip` and `SHA256SUMS`. Each archive has one parent directory. The source archive excludes installed packages, browser profiles, test output and binaries. The platform archive includes `bin/singleflight`, `dist/extension`, the example config, notices and documentation.

Use the same Go toolchain, target architecture and GOAMD64/GOARM64 level for byte comparison. Keep GOFLAGS, instrumentation, build tags and custom compiler flags unset. The CLI uses `CGO_ENABLED=0`, `-trimpath`, `-buildvcs=false`, stripped debug information and an empty linker build ID. The macOS archive also includes the three apps built with cgo, Swift and timestamp-free ad hoc signatures. Use matching Apple toolchains and SDKs to compare it. The reference Mac used Swift 6.3.3, macOS SDK 26.5 and an arm64 target.

Archives use sorted paths, fixed timestamps and modes, and uncompressed entries. Verify in a separate directory by extracting the source archive, installing the locked dependencies and running `make package` again. Compare the resulting checksums with a trusted copy. Identical local checksums alone do not authenticate a download.

## Visual assets

The README uses original vector covers in `docs/images` and real SwiftUI views with synthetic sessions and ideas. After `make test-ui` on a Mac with a WindowServer session, run `python3 tests/desktop.py --preview` for offscreen renders in `test-results`. Copy the two `desk-active-*.png` results into `docs/images/desk-light.png` and `docs/images/desk-dark.png` after visual review. Never use a real profile for screenshots.

The original mark lives in `extension/icons/singleflight.svg`. PNGs are checked in for Chromium. Regeneration is only needed when changing the mark. The reference rasterizer is librsvg 2.63.2.

```sh
for size in 16 32 48 128; do
  rsvg-convert -w "$size" -h "$size" -o "extension/icons/$size.png" extension/icons/singleflight.svg
done
# On macOS only, regenerate the checked-in Safari app icon.
sh tools/safari.sh icons
```

## Maintainer checklist

Check version agreement in `cmd/singleflight/main.go`, `package.json`, `package-lock.json`, `macos/Info.plist` and the manifest. Inspect the source archive for unintended files, review all changes to extension permissions and run the full suites before distributing anything. Keep third-party notices current. The included CI only builds and tests. It has read-only repository permissions and no publication step.
