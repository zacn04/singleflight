.PHONY: all cli extension test browser verify safari test-safari ui test-ui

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

ui:
	sh tools/desktop.sh build

test-ui: cli ui
	sh tools/desktop.sh test

ifeq ($(shell uname -s),Darwin)
verify: export SF_WITH_SAFARI=1
verify: test test-ui test-safari browser
package reproducible: safari ui
else
verify: test browser
endif

.PHONY: package reproducible
package: all
	python3 tools/package.py

reproducible: all
	python3 tools/package.py --verify
