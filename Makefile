.PHONY: all cli extension test browser verify safari test-safari guard test-guard ui test-ui

all: cli extension

cli:
	CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags="-s -w -buildid=" -o bin/singleflight ./cmd/singleflight

extension:
	npm run build

test: cli
	go vet ./...
	go test -race ./...
	npm test
	python3 tests/terminal.py

browser: cli
	npm run test:browser

safari:
	sh tools/safari.sh build

test-safari: cli safari
	sh tools/safari.sh test

guard:
	sh tools/guard.sh build

test-guard: cli guard
	sh tools/guard.sh test

# Build the local companions without opening them or requesting permissions.
# Keep the window available to users who do not use Chromium or Node.
ifneq ($(wildcard node_modules/.bin/tsc),)
ui: extension
endif
ui: cli safari guard
	@if ! test -x node_modules/.bin/tsc; then echo 'For Chromium setup, run npm ci --ignore-scripts && make extension.'; fi
	sh tools/desktop.sh build

test-ui: ui extension
	sh tools/desktop.sh test

ifeq ($(shell uname -s),Darwin)
verify: export SF_WITH_SAFARI=1
verify: test test-ui test-guard test-safari browser
package reproducible: ui
else
verify: test browser
endif

.PHONY: package reproducible
# The browser fixtures share the build directory and use the Swift fixtures.
.NOTPARALLEL:
package: all
	python3 tools/package.py

reproducible: all
	python3 tools/package.py --verify
