# Changelog

## 0.1.0 · Unreleased

- Keep blocked desktop reminders from being dismissed. Lock the guard's ordinary Pause and Quit controls until the apps that triggered a block exit. Preserve explicit disable and system shutdown.
- Add an opt-in macOS guard for OpenCode, Claude and ChatGPT. Share slots across recognized windows and tabs, intercept supported new-chat actions and leave unknown controls alone.
- Add browser setup buttons to the Mac window. Register Chrome, Chromium or Chrome for Testing locally, reveal the extension folder and open the Safari helper.
- Add optional Activity in the Mac window and CLI. Inspect attempts, overrides and idea saves during sessions. App and action details require separate consent. Export locally as JSON or CSV and erase retained history without touching ideas.
- Detect existing foreground Claude Code, Codex CLI and OpenCode terminal sessions on macOS and Linux. Respect explicit releases until the process exits. Disable automatic detection with `behavior.detect_running_agents = false`.
- Add an optional native Mac window for session status, focus mode, slot release and parked ideas. Open it with `singleflight ui`.
- Share a per-user session limit across Claude Code, OpenCode, Codex CLI and a Manifest V3 extension.
- Recognize the optional `opencode2` executable as another entry point to OpenCode.
- Add optional checks inside OpenCode, Claude Code and Codex CLI. Count distinct conversations, preserve the first slot across resumes, and allow a timed, one-use `singleflight override CODE`. Direct API calls remain unaffected.
- Start with one slot. Configure separate ceilings for terminals and browser chats.
- Track ChatGPT conversations across refreshes, duplicate tabs and same-document draft promotion. Include experimental Claude.ai and Gemini route adapters.
- Offer a delayed override, timed focus mode, explicit release and a local idea list.
- Add opt-in usage summaries, JSON and CSV output, diagnostic checks and reversible user-level native host registration.
- Add the optional macOS Safari menu bar helper with a per-user login setting, foreground-only reminders and the same local coordinator. Recognize CLI symlinks when verifying a native host.

This is a source distribution. No browser store listing, signed installer or hosted service is required.
