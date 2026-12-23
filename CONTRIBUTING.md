# Contributing

Start with the [architecture](docs/architecture.md), [threat model](docs/threat-model.md) and [interaction guide](docs/interaction.md). Small, independently verifiable changes are easiest to review. Discuss new permissions, storage fields or long-running processes before adding them.

## Local development

Use macOS or Linux with Go, Node.js, npm, Python 3, Make and zsh. See [building and testing](docs/build.md) for pinned versions and reproducibility checks.

```sh
npm ci --ignore-scripts --no-audit --no-fund
npx playwright install chromium
make verify
```

Use `make test` for the Go race suite, TypeScript build, route checks and CLI integration tests. `make browser` runs the real unpacked extension against local fixtures. All normal tests must work without provider accounts, live requests or paid inference. Never point them at a real profile. Some sandboxes block process metadata or Chromium itself. Run tests on a machine where the normal user is permitted to use those APIs.

## Changes

On macOS, `make test-safari` uses synthetic Apple event replies and a temporary home. Do not make the test suite request Automation permissions or inspect real Safari tabs. `make verify` also exercises Chromium and the Swift client against one isolated ledger.

- Keep `go fmt ./...` and `go vet ./...` clean. Compile TypeScript with strict checks. Update tests and docs in the same change.
- For a CLI, cover an interactive invocation, noninteractive utilities, arguments after `--`, exit status and TTY behavior. Add a named adapter, never browser-controlled execution.
- For an in-tool check, document which action can actually be denied. Cover repeated session IDs, forks, releases, unavailable hooks and changed configuration. Test with synthetic events first. [Optional compatibility checks](docs/build.md#optional-installed-tool-compatibility-tests) exercise specific installed versions without provider accounts.
- For a site, document its exact origins, route shapes, draft promotion signal, ambiguous cases and release behavior. Add local history, refresh and privacy fixtures. Keep page text, input values, network traffic, titles, queries and fragments out of the coordinator.
- State changes need concurrency and recovery tests. Protocol changes need negative tests. Use local data only, with analytics disabled by default.
- Include third-party license notices for new dependencies. Do not submit generated binaries, local data, environment files or real conversations.

Follow the [code of conduct](CODE_OF_CONDUCT.md). Contributions are offered under the [MIT license](LICENSE).
