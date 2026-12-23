# Using singleflight

[Quick start](../README.md) · [Terminal](#terminal) · [Mac window](#mac-window) · [Desktop guard](desktop.md) · [Chromium](#chromium) · [Safari](#safari) · [Activity](#optional-local-usage) · [Commands](#commands) · [Configuration](#configuration) · [Recovery](#recovery) · [Uninstall](#uninstall)

## Install

Use a local filesystem and a normal user account. Choose a stable folder for the checkout or unpacked release. Check `command -v singleflight` first if you already use a command with this name.

**From source**, use Go 1.26.11 and Make. Building the optional extension also needs Node.js 22+ and npm.

```sh
make cli
npm ci --ignore-scripts --no-audit --no-fund
make extension
```

**From a built archive**, extract the archive for your OS and architecture. It already contains `bin/singleflight` and `dist/extension`. The local macOS build is unsigned by a distribution identity and has no notarization. If your system requires a trusted build, build from source where permitted. Follow your organization's security policies.

From the project or extracted folder, make the command available in this terminal and create the default config.

```sh
export PATH="$PWD/bin:$PATH"
singleflight init
singleflight status
```

This only changes the current shell's PATH. For ongoing use, put the binary in a directory already on your PATH **before** registering a browser. Neither `init` nor `uninstall` edits shell startup files. The binary and the extension directory must stay in place.

### Terminal

```sh
singleflight run -- claude
singleflight run -- opencode
singleflight run -- codex
```

To opt in for ordinary invocations in this interactive zsh, review `singleflight shell zsh` and run the following line. You can add it to your own `.zshrc` if you want it in future shells.

```sh
eval "$(singleflight shell zsh)"
```

The hook also covers `opencode2` when that executable is on your PATH at shell startup. Both names use the same `applications.opencode` setting. Existing agent aliases and functions are left alone. The hook skips pipes, redirected standard input/output and noninteractive shells. Help, version, authentication and common batch commands such as `claude -p`, `opencode run` and `codex exec` bypass admission. `singleflight run` is explicit and checks interactive *command shapes* even without a TTY. Unknown options can be ambiguous. See [adapter rules](architecture.md#terminal-adapters).

### Already-open terminals

Leave your agents running. On the same computer, `singleflight init`, `singleflight status`, the Mac window and new admission checks automatically look for supported interactive agents under your user account. If two are already open and your limit is one, both count. The next guarded launch or chat waits. Durations start at first detection. No agent gets restarted, signaled or sent a command.

**Upgrading an existing checkout?** Run these commands in the folder you cloned.

```sh
git pull --ff-only
make cli
./bin/singleflight status
```

If you installed a copy of the binary, update that copy too. Check `singleflight doctor` for the path in use. Rebuild and reopen any optional Mac apps you use with `make ui` or `make safari`, replacing any copies. The apps include their own coordinator. An old window can display sessions the CLI discovered, but its Release button cannot remember an exclusion. Use the updated CLI or window to release sessions.

Detection is best effort. It checks the foreground job on each pseudo-terminal, including terminals behind other windows. It can miss renamed executables, a generic `node` interpreter, restricted process information, suspended jobs and terminals outside the usual interactive input mode. A utility that takes over a terminal like an agent can look interactive. See [how matching works](architecture.md#discovering-existing-terminals). You can set `detect_running_agents = false` under `[behavior]` to stop new detection. Previously counted work stays listed until release or exit.

Keep the shell integration for new launches. Only a wrapped launch can be declined **before** it starts. An existing process counts as one session. In-tool conversation checks require a fresh wrapped launch when you're ready. Each computer keeps its own count. No work laptop data is synchronized.

### Conversations inside a running tool

The shell guard sees launches. For conversation changes inside an existing terminal, enable the adapters you want and start a fresh wrapped session.

```sh
singleflight sessions enable opencode   # Includes opencode2
singleflight sessions enable claude
singleflight sessions enable codex
singleflight sessions status
```

**Privacy first.** Claude Code and Codex send their local command hooks an event that can include the complete submitted prompt. singleflight decodes session metadata and skips the rest. It never logs, stores, echoes or forwards prompt text. If you prefer to keep prompts out of hook input entirely, use the launch guard alone for those tools. OpenCode supplies only a root ID to singleflight.

| Tool | What gets checked |
| --- | --- |
| OpenCode 2.5 TUI | The plugin checks `/new`, Ctrl-X N, `/clear` and `/fork` before dispatch. A direct tab or picker switch can display a different session. A blocked destination gets a reminder and an Enter guard. Use `/sessions` to return. |
| Claude Code | The wrapper adds a local `--settings` file. A new session ID triggers a check. If full, a warning appears and the hook rejects prompt submissions and supported prompt expansions in that session. An explicit `--settings` or `--bare` keeps launch-only behavior. |
| Codex CLI | **Open `/hooks` and review both singleflight commands** under `SessionStart` and `UserPromptSubmit`. Until trusted they are skipped. Local interactive launches use `--no-daemon` so each invocation has its own marker. Remote and `codex agents` launches keep the launch guard alone. |

Claude Code and Codex can create an empty conversation before notifying hooks. The submission check is the first reliable point for declining a new user turn. A hook cannot undo a built-in command or stop every background action. See [coverage and limits](architecture.md#conversation-checks).

The first conversation uses the launch slot. Returning to it is free. Other admitted conversations stay counted until release or process exit, even when hidden. To make an exception, wait for the displayed delay and use `singleflight override CODE` in another terminal. Retry the action yourself. Nothing is replayed. To remove one adapter, run `singleflight sessions disable opencode`, substituting the desired tool.

### Mac window

On macOS 13 or later, with Go and Apple Command Line Tools installed, run these commands from the checkout after initializing the CLI.

```sh
make ui
singleflight ui
```

You can also double-click **dist/singleflight.app** in Finder or copy it to **~/Applications**. The Mac archive includes this app. It is separate from the Safari helper and requests no browser access. Open it when you want to see what holds a slot, set a focus period, or manage ideas. Closing the window leaves active sessions and focus mode alone.

- **⌘N** puts the cursor in the idea field. Return saves one line locally. The circle marks an idea complete. Expand **Completed** to reopen it. The trash button asks before deletion.
- **Focus mode** offers 25, 60 or 90 minutes. Select the countdown to end it early. **Release** stops counting a session after confirmation and leaves the application running.
- **Browser extensions** prepares the [Chromium host](#chromium) or opens the [Safari helper](safari.md). **Mac apps** opens the separate [desktop guard](desktop.md) for OpenCode, Claude and ChatGPT. Building the helpers grants no permissions.
- **Activity** opens [local usage and privacy settings](#optional-local-usage). Simply viewing this sheet leaves recording off.
- The window checks for changes every five seconds while visible. **⌘R** refreshes immediately. An unsuccessful save preserves the draft. A first launch without an existing config asks you to run `singleflight init`.
- The app has no login agent or network listener. Launch from the CLI to pass a custom `SINGLEFLIGHT_HOME`. Opening it in Finder uses the GUI environment.

### Updating the Mac apps

In your local clone, save any unsaved idea and quit the old singleflight window and menu bar helpers. Leave your agents and conversations open. If the guard’s Quit option is locked, see [recovery](desktop.md#what-stays-open-after-a-block). To update the CLI, window, guard, Safari helper and browser files together, run the following commands.

```sh
git pull --ff-only
npm ci --ignore-scripts --no-audit --no-fund  # Skip if you don't use Chromium
make ui
./bin/singleflight status
./bin/singleflight ui
```

Replace any copies of the old CLI or apps installed elsewhere, including helpers in `~/Applications`. Reopen only the helpers you use. Review the macOS permissions and login items after replacing an app. Each includes its own coordinator. Old versions can reject the new desktop session names, Activity fields or `privacy.activity` setting. Update them before using these features. Check `singleflight doctor` to verify which binary is on your PATH.

### Chromium

1. On the Mac, choose **Browser extensions**, select the browser and click **Set up**. It registers the user-level host, reveals the folder in Finder and tries to open the extension manager. Use **Copy address** if the browser declines. The button expects a complete build in a stable checkout and the default data directory. From a terminal, run `singleflight init --browser chrome` instead, substituting `chromium` or `chrome-for-testing` as needed.
2. If permitted, open `chrome://extensions`, enable Developer mode, choose **Load unpacked** and select **`dist/extension`**. The expected extension ID is `pjlpcibldogagaeopckoekgkijklpfmi`. See [Chrome's unpacked extension guide](https://developer.chrome.com/docs/extensions/get-started/tutorial/hello-world).
3. Check `singleflight doctor` and open the extension's toolbar menu. The menu should show available slots. Already-open chat pages need a fresh load. Save drafts first.

Already installed from this folder? Leave the existing extension in place. Use **Reload** in the extension manager after changing its files, then refresh the relevant pages when your drafts are safe. There is no Web Store listing or silent install.

ChatGPT is the primary adapter. Claude.ai and Gemini are experimental. The package targets Chromium 120+ with default user data locations. Private windows, other profiles, other browsers, desktop apps and remote machines participate only where a supported integration is installed and connected. Do not bypass managed browser restrictions.

### Safari

On macOS 13+, run `make safari` from source or use the app in the macOS archive. Copy `dist/singleflight for Safari.app` to `~/Applications` and open it. Choose **Open at login** from its menu bar icon if you want it to start automatically.

**Read the [permission and setup guide](safari.md) before allowing Safari Automation.** macOS grants browser-wide access. While Safari is active the app briefly sees the front tab’s address, even on other sites and in private windows. It saves no addresses or page content. The helper uses the same limits and shows a native reminder without navigating or intercepting input. It cannot observe every background tab closure.

## How it feels

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/focus-dark.png">
  <img src="images/focus-light.png" width="720" alt="A focus screen shows ChatGPT in the only slot, offers to return or save an idea, and displays the remaining override delay.">
</picture>

| Action | What happens |
| --- | --- |
| Start an interactive agent | Its process keeps the slot while it runs, waits for a response or is suspended. Exit or crash frees the slot on the next transaction. |
| Open a supported chat | A new conversation needs a slot. Refreshing or opening the same identified conversation in the same browser profile shares the existing slot. |
| Send the first message | A same-page transition from a draft to its persistent ID usually keeps its original slot and start time. |
| Switch chats in one tab | The prior slot stays active. The new conversation must fit the limit. Back or the original tab returns to the admitted conversation. |
| Close a Chromium tab | Its claims are detached. Other tabs holding the same conversation continue. Hidden or abandoned claims expire after the configured timeout. |
| Open a supported Mac window | The guard counts it when you bring it forward. If it can identify the selected tab, a second tab also needs a slot. Check the [coverage limits](desktop.md#where-it-can-miss). |
| Override | Wait for the configured delay and deliberately confirm an extra session. Nothing is stopped. Normal limits still apply to later attempts. |
| Focus | Temporarily cap new admissions at one and suspend overrides. All previously admitted work continues. |

The Chromium intervention covers the page without replacing its DOM, clearing the composer, or forcing a redirect. It can focus an open original tab or offer to reopen a previously admitted chat in a **new** tab. When the active session is in a terminal, switch to it yourself. The extension has no OS window-control access. Safari uses a separate, dismissible panel. Return to the original Safari tab manually.

**This is voluntary friction.** A page can run before a check finishes. Route changes, links and draft promotion are heuristics. The site itself can replace a draft during navigation. An unwrapped launch can start before the next discovery check. Scripts, unsupported routes and unconnected clients can bypass the limit. singleflight does not inspect requests or model activity, prevent API calls, or stop an agent's own background tasks.

## Commands

```sh
singleflight status                 # Session IDs and elapsed time
singleflight status --json
singleflight ui                     # Optional macOS window
singleflight sessions status        # Inspect installed conversation adapters
singleflight override CODE          # Confirm one pending in-tool switch
singleflight release ID             # Stop counting this session, keep it running
singleflight focus 60m
singleflight focus off
singleflight park                   # Prompt without shell history
singleflight park "Investigate reward variance"
singleflight ideas
singleflight ideas done ID
singleflight ideas reopen ID
singleflight ideas delete ID
singleflight config                 # Effective TOML with defaults
singleflight config --path
singleflight stats
singleflight stats --json
singleflight stats --csv
singleflight stats --clear          # Delete existing analytics
singleflight activity               # See recent actions without changing consent
singleflight activity on            # Save app and action details plus summaries
singleflight activity summary       # Record only timing and counts
singleflight activity off           # Stop both, keep history until cleared
singleflight activity --json
singleflight activity --csv
singleflight doctor
singleflight disable                # Clear claims and pause enforcement
singleflight enable
singleflight uninstall              # Remove hosts and adapters, keep data
singleflight uninstall --purge      # Also delete known local data
```

Use the ID from `status` or `ideas`. A denied terminal launch exits with code **75** and writes the intervention to stderr. The agent takes over the launcher's PID on admission, so its exit status and terminal signals pass through. A command that cannot be executed returns 126 or 127.

The extension menu can release **this tab's** claims. `release ID` releases the whole counted session, including duplicate holders. Releasing never signals a process. A fresh navigation can request a new slot. Terminal discovery skips a released process until it exits. Any separately counted conversations in that same process retain their own slots.

## Configuration

Edit the path printed by `singleflight config --path`. See the complete [example TOML](../internal/coordinator/config.example.toml). Changes apply at the next coordinator operation. Limit increases affect future requests. Reducing a limit leaves previously admitted sessions running.

For example, allow one agent and one browser conversation at a time.

```toml
[limits]
total_sessions = 2
coding_agents = 1
browser_chats = 1
```

All three limits default to 1 and accept 1–100. Both the total and category limit must allow an admission. The OpenCode Mac app shares `coding_agents`. The Claude and ChatGPT apps share `browser_chats`. Disable individual adapters with `false` under `[applications]`. Overrides default to enabled with a 60-second delay (0–86,400). Browser and desktop inactivity default to 30 minutes (1–43,200), measured from the last visible check. Live terminal processes never expire by age.

## Privacy and ideas

The default directory is `~/.config/singleflight` (0700). Files are 0600. You can inspect them directly. Use the same home in both clients. `SINGLEFLIGHT_HOME` is an optional absolute, dedicated directory for isolated setups. Start with an empty one. A private `.singleflight-root` marker permits automatic purge there. Purge refuses an unrecognized custom directory. GUI apps may have different environment variables from a terminal.

| Local file | Contents |
| --- | --- |
| `config.toml` | User settings |
| `state.json` | Active process stamps, opaque conversation identifiers, focus and disable state, short-lived override tickets and optional usage events |
| `released.json` | Boot digest and PID/start stamps of explicitly released terminal jobs, pruned at the next discovery check after exit |
| `ideas.json` | Explicitly saved one-line ideas, creation times and completion flags |
| `hosts.json` | Which browser manifests and directories were created and where the binary lives |
| `integrations.json` | Paths, file checksums and installation receipts for enabled conversation adapters |
| `claude-hooks.json` | Optional local Claude command definitions. OpenCode and Codex registrations live in their [tool directories](architecture.md#conversation-checks). |
| `.created-config-parent` | Present only if singleflight created the default `~/.config` parent, so purge can remove it if empty |

The extension keeps random tab tokens and salted conversation fingerprints in memory via `chrome.storage.session`. No conversation link, title, prompt, output, credential, terminal argument or working directory goes into the ledger. A previous admitted pathname may live briefly inside the tab to enable **Open original chat**. The extension asks for access only to `chatgpt.com`, `claude.ai` and `gemini.google.com`. There is no external telemetry.

Ideas are plaintext. Type only what you want to keep. The `park` prompt, the terminal intervention and the extension's separate idea window avoid putting an idea in your shell history. Running `singleflight park "…"` directly may expose that argument in history or process listings. See the [threat model](threat-model.md).

### Optional local usage

Recording starts **off**. In the Mac window choose **Activity**, or use `singleflight activity` in a terminal. These controls edit only the two flags under `[privacy]` in `config.toml`. If you use quoted or dotted keys, set them by hand.

| Choice | CLI argument | What is recorded on this device |
| --- | --- | --- |
| Off | `off` | No new usage history. Live slots and explicit ideas continue to work. |
| Summaries only | `summary` | `analytics = true` and `activity = false`. Times, counts, session durations and event types. No app names in history. |
| Enable Activity | `on` | Both flags true. Also save fixed action and app labels, including which app was in flight during a blocked attempt or an idea save when there was exactly one. |

For example, you might see **Tried to launch OpenCode** during **Claude Code**. Activity only covers actions singleflight recognizes. It cannot reconstruct what you typed, what a task was about, unrelated browsing or the contents of a parked idea. The window shows up to 40 recent actions, plus counts over all retained history. Saving an idea counts only with Activity enabled and a session in flight.

`singleflight stats --json` and `--csv` export aggregate totals with daily and ISO-weekly UTC buckets, attempts, overrides, concurrency, focus time, completed session time and duration bins. `singleflight activity --json` and `--csv` export retained action details newest first. JSON action times are Unix milliseconds. CSV uses UTC. All exports go to stdout. Use a private destination when redirecting.

The ledger retains up to 10,000 events across both modes. Turning off recording keeps prior history. **Clear history** in the window or `singleflight stats --clear` erases it without touching active sessions or ideas. Delete any exports separately.

A blocked retry on the same pending ticket counts once. Durations are estimates, especially after a crash, sleep or browser lease expiry. The [measurement notes](architecture.md#measurement) explain how to read them. Session counts do not measure comprehension, productivity or the quality of your work.

## Recovery

- **Desktop guard misses a switch.** Check the guard menu with the app in front. “Window only” means the selected tab is hidden. The guard cannot block all switches in that case. Use a [supported terminal integration](#conversations-inside-a-running-tool) or Chromium where appropriate.
- **The guard won’t close.** [After a block](desktop.md#what-stays-open-after-a-block), Pause and Quit stay locked until each named app exits. To recover without closing any work, run `singleflight disable` and wait a few seconds. Restore limits with `singleflight enable`.
- **An open terminal is missing.** Check `singleflight doctor`, the enabled applications, and `[behavior]`. Return the agent to its interactive prompt and run `singleflight status` in another terminal. If OS metadata is unavailable, use the shell integration for subsequent launches and respect any system restrictions. If `released.json` is damaged, preserve it before moving it aside. Discovery pauses while it is unreadable. Removing it lets previously released agents count again.
- **Browser offline**. The intervention gives way to a dismissible notice. Keep the tab and draft open. Check `singleflight doctor`, the extension ID and the binary's location. Re-register the correct browser if needed, then click **Retry**. Existing leases can remain until release or expiry.
- **Stale slot**. Inspect `singleflight status`. Use `singleflight release ID` if a browser crashed, an application detached, or a process can no longer be identified. This only changes accounting.
- **Terminal unavailable**. A coordinator error prevents that wrapped launch. In an emergency, invoke the executable directly, for example `command claude` in zsh. Existing sessions are independent of the coordinator.
- If a conversation check fails during a running session, the tool can continue. Use `singleflight doctor` to inspect files and registrations. Check Codex trust in `/hooks`. After moving or upgrading the binary, disable and re-enable affected adapters. The installer refuses to replace existing files. Preserve user edits before making changes.
- **Bad config or damaged state**. Preserve the file before repairs. Stop new admissions, check file ownership and permissions, restore valid TOML, or move a damaged `state.json` aside in the same private directory and run `singleflight doctor`. A fresh ledger forgets existing claims and history. Ideas are separate. No stale lock file needs deleting. Do not use a shared network drive.
- **Moved binary or changed manifest**. A changed registration is left intact. Inspect the file reported by `doctor` before restoring or removing any manifest you own. Run `uninstall`, then register the stable binary and run `enable`. Never edit a managed registration.

## Uninstall

1. Finish any open idea entry. Quit the Mac window and remove any copy of singleflight.app you installed. Remove the unpacked extension in every browser profile. For each helper, turn off **Open at login**, quit, revoke its permission and remove the app. See [Accessibility and desktop guard removal](desktop.md#remove) and [Automation and Safari removal](safari.md#remove).
2. Remove only the hook or PATH line you added to your shell startup file. Existing shells can finish naturally. Open a new shell to drop temporary functions.
3. While the binary is still available, run `singleflight uninstall` to disable accounting and remove verified browser and conversation registrations. It keeps your config, ideas and usage data. For complete local removal, **`singleflight uninstall --purge` deletes those files**. Copy any wanted ideas first. Use the same profiles and data directory as installation. Close your tools normally when ready. Codex manages its own hook review records, which singleflight never changes.
4. Remove your binary and any symlink you added to it. Remove the unpacked folder or checkout when no longer needed. Delete any exports, backups or archived builds you made. Unknown files and modified manifests are left alone. No administrator changes or third-party binary patches need undoing.

If the executable is already gone, rebuild it or inspect the [native registration locations](architecture.md#registration-locations) and your private data folder. Remove only registrations you created and verified. Reinstalling with retained data may require `singleflight enable`.

## Development

See [build and test instructions](build.md), [architecture](architecture.md), [contributing](../CONTRIBUTING.md), [security](../SECURITY.md), [code of conduct](../CODE_OF_CONDUCT.md), [changes](../CHANGELOG.md) and [third-party notices](../THIRD_PARTY.md).
