# Security

Please report vulnerabilities privately. On a GitHub repository with [private reporting enabled](https://docs.github.com/en/code-security/security-advisories/guidance-on-reporting-and-writing-information-about-vulnerabilities/privately-reporting-a-security-vulnerability), use **Security → Report a vulnerability**. If that option is missing, ask a maintainer privately for a secure channel. A public request for contact should contain no vulnerability details.

Include the version or commit, OS, browser family, impact and a minimal reproduction using mock processes, fake IDs and an isolated home. Never attach shell history, real prompts, conversation URLs, config directories, ideas, credentials, production logs or browser profiles.

The default branch is the supported development line until a release is published. Maintainers should confirm the report, coordinate a fix and disclosure with the reporter, and publish mitigation steps when available.

## Boundaries

singleflight is a voluntary local aid. Anyone able to run code as your user can bypass it. Use only a build and unpacked extension you trust. Never weaken a browser or company policy to install it.

- Read the [threat model](docs/threat-model.md) before extending the native protocol.
- The host accepts one exact extension origin and a short list of typed operations. It must never evaluate commands or forward arbitrary application arguments.
- Opt-in CLI adapters must ignore prompt contents, use fixed local commands and respect host trust controls. Never attach real hook input to reports. If your workflow disallows local prompt events, leave Claude Code and Codex in launch-only mode.
- The [Safari helper](docs/safari.md) requires browser-wide Automation permission. It must only request the front tab address and numeric window and tab identifiers while Safari is active. Do not add script execution, navigation or page-content access.
- The [desktop guard](docs/desktop.md) requires broad Accessibility permission. Keep filtering scoped to one supported foreground PID. Never read fields, titles or message text, record keystrokes or inject input. A numeric toggle check requires a confirmed tab button.
- Activity history must remain local, separately opt-in and limited to timestamps, counts, durations and fixed app and action labels. Omit activity exports and screenshots of real sessions from reports.
- The browser may be unguarded while a coordinator is unavailable. Keep your draft open and follow [recovery](docs/guide.md#recovery).
