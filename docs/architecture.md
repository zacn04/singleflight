# Architecture

## One binary, no resident coordinator

```text
zsh / singleflight run ──────┐
                             ├─ Go admission policy ── private directory lock
MV3 content → worker → stdio ┘                          └─ atomic state.json swap
```

The same executable handles CLI commands and Chromium native messages. Browser policy stays in Go. No listener, login item, shared secret server or database service is necessary for these two clients. Each request takes an exclusive advisory lock on a private directory for one read, decision and commit. No lock spans a countdown, user input, network call or agent lifetime.

The optional [Safari app](safari.md) runs in the menu bar. It links the same Go coordinator as a static C archive. A bounded in-process call accepts the same browser messages, with no exposed endpoint or child processes. macOS Automation provides front-tab observations. The only Safari events are read-only `core/getd` requests to the running Safari PID for its front window’s selected tab address, window ID and tab index. The helper does not launch Safari. A serial queue orders sampling, ticket confirmation and release. Returning to a previously selected tab can require rechecking the route. This is a separate adapter with [different lifecycle limits](safari.md#what-it-can-miss).

A small, local, single-writer ledger keeps Go dependencies and installation simple. Its cost is rewriting a bounded snapshot when anything changes. This is a good fit for a few simultaneous sessions on a local disk. A database becomes more attractive if usage history or write frequency grows. Avoid network mounts, sync folders and multiple computers sharing the same state.

### Local Mac window

`singleflight ui` opens the optional [Mac app](guide.md#mac-window) using Launch Services. The CLI checks the adjacent distribution directory, then the user's Applications folder and /Applications. A custom `SINGLEFLIGHT_HOME` requests a separate instance. The app has no browser permissions, background service or server. The SwiftUI window calls an in-process Go library for status, focus, release, ideas and local Activity. Neither browser client can use this interface or change recording preferences.

The browser setup button accepts three fixed selectors. It checks the CLI's absolute path, binary type, permissions and Go build metadata, checks for a complete extension directory and reuses the CLI's per-user native registration and receipt checks. This requires a trusted local installation. It never executes a browser-supplied command. Launch Services opens the selected browser or a known companion app only on request. The user finishes installation in the browser.

While visible, the app refreshes every five seconds. Elapsed time updates locally. The latest status and the list of ideas come from separate short transactions. A write result is independent of the subsequent refresh, so a saved idea stays saved if status becomes unavailable. The app only clears text matching a successful save. Closing with an unsaved draft asks for a decision. The app leaves the state directory alone after a purge.

### Desktop guard

The separate [menu bar guard](desktop.md) links a private, in-process adapter. It handles only status, desktop slot operations and explicit idea saves. A serial observer samples the supported front app. Accessibility element identity distinguishes windows and, where available, selected tabs. The first identified tab takes over the provisional window slot. A complete enumeration of the same tab group can release closed tabs. Incomplete information falls back to explicit release or idle expiry.

Each surface has a random in-memory token. A digest binds the app, token and the guard process instance to a slot and a pending ticket. The same directory lock covers terminal discovery, category limits and browser ownership. A renewal cannot undo a manual release. The guard handles idle cleanup and normal quit. The next transaction reaps claims after a guard crash or reboot.

A front-process event tap uses the latest decision without waiting for file I/O. A blocked new-chat command has a separate ticket, so it leaves the first session usable. Confirming it reserves one slot for a manual retry within 20 seconds. The next new surface observed in that app can use the reservation. Nothing replays the original event. If a second tab already exists, the guard can filter recognized send controls while showing the reminder. Sampling, app-specific accessibility semantics and input routing make this best effort.

After a denial, the guard remembers the specific running application instance in memory. The reminder rejects user close requests. Its owner withdraws it when the selection or foreground changes. A blocked creation can be cancelled without admitting a second surface. Pause and ordinary Quit stay disabled across focus changes, slot releases and overrides until all affected processes exit. The guard checks permission and coordinator health even when those apps are in the background, so explicit disable or loss of access permits recovery. The [AppKit termination delegate](https://developer.apple.com/documentation/appkit/nsapplicationdelegate/applicationshouldterminate%28_%3A%29) allows system termination. There is no restart watcher or OS-level enforcement.

## Transactions

1. Open the user-owned directory without following a final symlink. Acquire `flock` with a 1.5-second timeout. Recheck the directory identity so a concurrent purge cannot swap the inode unnoticed.
2. Validate TOML and the versioned ledger. Check a digest of the OS boot identifier. On a new boot, discard stale sessions and tickets. Reap expired leases, ended processes and completed focus periods. Reconcile [existing terminal jobs](#discovering-existing-terminals) before status or admission.
3. Attach a known conversation or promote its draft **before** testing capacity. Otherwise require one free total slot and one free slot of the applicable kind. Focus mode reduces the effective total to one and suppresses overrides. Decreasing a limit leaves current sessions intact.
4. If full, deny or validate a bound override. An opaque ticket is tied to a process instance or a tab and destination. Delay is checked by Go on confirmation. Normal retries never confirm. Tickets are single-use and expire ten minutes after the delay. At most 128 pending tickets are retained. The coordinator discards browser tickets on tab departure. An override adds a normal counted session marked as extra.
5. Serialize changes to a private temporary file in the same directory, sync it, rename it over the snapshot and sync the directory. The stable directory lock protects the entire decision. A second process sees the previous complete snapshot or its committed successor. An error after rename can leave a committed operation whose reply was lost. Check status or ideas before retrying an uncertain write.

On process death the OS drops the lock. Damaged JSON and unknown versions are preserved for recovery. The store is intentionally human-readable. Treat it as private data and edit the config between operations. Explicit ideas use a separate atomic file under the same lock so users can still park an idea with a broken ledger.

## Terminal adapters

The optional [zsh functions](../internal/agent/integration.zsh) use the shell's [external command modifier](https://zsh.sourceforge.io/Doc/Release/Shell-Grammar.html) to avoid recursion. Only interactive shells with terminal stdin and stdout opt in. The CLI recognizes three basenames and classifies command shapes, including known value-taking flags and `--`.

| CLI | Participate | Common bypasses |
| --- | --- | --- |
| [Claude Code](https://code.claude.com/docs/en/cli-reference) | Plain, initial query, continue, resume, attach | `-p`, `--print`, auth, install, MCP management |
| [OpenCode](https://opencode.ai/docs/cli/commands) (`opencode` or `opencode2`) | TUI, project, attach, mini | `run`, models, service, web, serve |
| [Codex CLI](https://developers.openai.com/codex/cli/reference/) | Plain, initial prompt, resume, fork | `exec` / `e`, review, login, completion |

These are best-effort classifications. CLI version changes, ambiguous positional arguments or unusual flag combinations can misclassify a command. Add regression cases when updating [the table in code](../internal/agent/agent.go). An explicit wrapper counts an interactive command shape even with redirected I/O. No takeover is offered without an interactive input and stderr.

One terminal invocation can make many model requests, sometimes through a shared service or [local model](https://opencode.ai/docs/models). A waiting session can make none. The foreground process is the common point of admission. singleflight never proxies a provider request or filters API traffic.

After acquisition, `exec` replaces singleflight with the resolved binary. Stdin, stdout, stderr, process group, PID, user arguments, environment and working directory are inherited. The optional adapters below supply extra options and a reserved `SINGLEFLIGHT_RUN` variable, which the wrapper clears on nested launches. No terminal proxy or signal forwarding is needed. Failed exec attempts release the reservation.

The ledger checks the PID plus the kernel's process start stamp, using `kern.proc.pid` on macOS and field 22 of `/proc/PID/stat` on Linux. Zombies and missing processes are collected. A reused PID with a new stamp cannot inherit a slot. If process information is inaccessible, the old claim is retained conservatively, with manual release as the escape hatch.

An interactive process sleeping, waiting for a response or stopped by job control still owns its slot. Detached jobs and descendants that outlive their launcher are outside this model.

### Discovering existing terminals

During status, statistics and admission checks, [discovery](../internal/coordinator/discovery.go) runs under the same directory lock as the decision. It includes jobs started before installation or from shells without the wrapper. The Mac window and browser host use this same path. There is no separate resident scanner. A launch outside the wrapper can start between observations.

- On macOS, [sysctl](https://developer.apple.com/library/archive/documentation/System/Conceptual/ManPages_iPhoneOS/man3/sysctl.3.html) returns kernel process records for the effective user. Linux checks same-user [procfs stat fields](https://man7.org/linux/man-pages/man5/proc_pid_stat.5.html). The process group must own the foreground of a pseudo-terminal. A native Claude version name also needs a matching executable under `~/.local/share/claude/versions`.
- For a recognized name, open the corresponding terminal device read-only, without acquiring a controlling terminal. Check ownership and device number, query [terminal attributes](https://developer.apple.com/library/archive/documentation/System/Conceptual/ManPages_iPhoneOS/man3/tcgetattr.3.html) and close it. Both canonical line input and echo must be off. This heuristic avoids ordinary shell and batch jobs. There is no read of terminal text, command arguments, process environments or project files.
- A foreground group contributes at most one discovery. A wrapper or an already-counted member takes precedence, including a launcher with a native child. Recheck the PID and start stamp before recording the job. Existing jobs can exceed a limit. The first observation starts timing without an override. Subsequent mode changes do not evict the process.
- A terminal release first saves an exception in `released.json` under the same lock, then commits the updated session snapshot. Each file is replaced atomically. If the second write fails before rename, the original claim still counts. This keeps `state.json` readable by older helpers. A new boot, confirmed exit or changed start stamp invalidates the exception. A damaged exception file pauses discovery while preserving existing claims and launch checks.

The test harness sets `SINGLEFLIGHT_NO_DISCOVERY=1` when a temporary profile should ignore real terminals. This affects the invoking process only. For all clients use `behavior.detect_running_agents` in TOML.

## Conversation checks

The shell cannot observe what happens inside a running terminal UI. `singleflight sessions enable TOOL` opts in per tool. It records the installed path, binary, checksum and newly created directory count. Creation is exclusive. Existing hooks and user settings are never merged or replaced. A changed file or profile stops removal. The marker is supplied only for supported wrapped launches with a verified integration. `sessions status` verifies the files, but cannot certify host policy or runtime trust.

1. A successful launch creates an ordinary process reservation. The local marker contains the tool, initial reservation ID, a fresh salt and a fingerprint of the PID and process start stamp. It is absent from JSON status, the ledger and native messaging.
2. A hook converts a tool session ID into a per-launch SHA-256 digest. Its first 12 hex digits become the public slot ID. This replaces the provisional ID just once at binding, preserving elapsed time, override state and analytics. Always use the current ID from `status`. The design uses the existing ledger format so a running Safari helper can keep coordinating.
3. A known destination always reattaches before capacity is checked. Additional roots compete for total and coding-agent slots under the same lock. A blank OpenCode reservation is promoted on the next unseen ID. A canceled fork can leave that reservation held until manual release or process exit. Short IDs have a small collision risk and provide no authentication.
4. A rejected request gets a timed ticket if allowed. `singleflight override CODE` accepts a unique 12-character prefix of a pending in-tool ticket, checks the original process claim and delay, and reserves that destination once. An OpenCode new-session code covers the next blank destination. Codes cannot admit a browser or launch another process. The user retries manually.
5. The user can release one slot, including an unused reservation. Releasing the last slot detaches that launch. Disabling or uninstalling clears claims. Exiting or crashing reaps all claims on the next check. Late callbacks cannot re-create an absent launch. There is no idle timeout for process claims.

### Host behavior

- [OpenCode TUI plugins](https://opencode.ai/docs/build/plugins/cli) load from `$XDG_CONFIG_HOME/opencode/plugins/singleflight/tui.ts` (default `~/.config/opencode/plugins/singleflight/tui.ts`). A high-priority keymap checks new, clear and fork commands. It delegates allowed commands to OpenCode. A reactive route check uses the session family root, keeping child-agent navigation together. On a blocked direct switch, the plugin leaves the route intact and checks Enter again before forwarding submission. No service plugin, prompt read or polling loop is involved. Other plugins, custom input modes, nonstandard keybindings, mini clients and direct server operations can bypass these controls.
- [Claude Code hooks](https://code.claude.com/docs/en/hooks) use exec-form commands in `claude-hooks.json` under the singleflight data directory, supplied through [`--settings`](https://code.claude.com/docs/en/cli-reference). Explicit settings and bare mode take precedence. `UserPromptExpansion` covers expandable slash commands. Built-in commands can run without expanding a prompt.
- [Codex hooks](https://developers.openai.com/codex/hooks/) use `$CODEX_HOME/hooks.json` (default `~/.codex/hooks.json`). A fixed shell condition checks for the marker before starting the local executable. Codex can discover the registration in other clients. They remain outside admission without the matching marker. Review both commands in `/hooks`. [`--no-daemon`](https://developers.openai.com/codex/cli/reference/) avoids reusing another invocation's environment. `--remote` and `agents` are incompatible with that option.

Claude Code and Codex can already have created a thread when `SessionStart` runs. singleflight issues a user-facing warning there and returns a blocking decision on `UserPromptSubmit` for an unadmitted root. Compaction is ignored. A different ID on a fork, clear or resume requests a slot. If the host reuses an ID, omits events, starts work without a submission, strips the marker, disables hooks or never loads them, the launch guard still applies. A missing coordinator during a running tool fails open. The tool retains control over its own history, drafts, retries and model calls.

## Browser identity and lifetime

[Manifest V3 content scripts](https://developer.chrome.com/docs/extensions/develop/concepts/content-scripts) run only on the three supported HTTPS origins, in an isolated world in the top frame. Routes match the following path shapes. Query strings, fragments and page content do not participate.

| Site | Draft | Identified |
| --- | --- | --- |
| chatgpt.com | `/`, `/g/slug` | `/c/id`, `/g/slug/c/id` |
| claude.ai | `/new` | `/chat/id` |
| gemini.google.com | `/app`, `/u/N/app` | `/app/id`, `/u/N/app/id` |

The first adapter is primary. The other two are experimental. Routes are observations and fixture assumptions, not stable provider API contracts. A signed-out landing page or a temporary chat can look like a draft. Shared links, project listing pages, unrecognized routes and site-internal conversations that do not change the URL may fall outside this scheme.

**Identity.** The content script digests a normalized identifier. The worker derives a 128-bit token from this digest, a random per-browser-session salt and site name. Drafts include a random per-tab token. A persistent conversation can therefore attach across tabs in one profile. Profiles and browser restarts use unrelated salts. A duplicate tab that still holds a conversation keeps it alive when another copy closes. A tab may hold several conversations if the user has multiple slots.

**Navigation.** [Navigation API changes](https://developer.mozilla.org/en-US/docs/Web/API/Navigation/currententrychange_event), history traversal, page restoration and visibility changes trigger checks. The script also has a path-polling fallback if the Navigation API is absent. A draft becoming an ID through a same-document push or replace can atomically rename its slot. A recent trusted link click or history traversal disqualifies promotion. The coordinator verifies that the requester owns the draft and that the app matches. A full reload into a different ID is a new request. A button-driven history chooser can resemble a first send. Route changes faster than a native response are handled with revision numbers and serialized worker operations.

**Switches.** A new destination is checked while earlier claims remain. The focus screen is a modal in a closed shadow root. It never removes, replaces or reads the composer. Return can focus the current holder using [tab APIs](https://developer.chrome.com/docs/extensions/reference/api/tabs), or explicitly open the last admitted identified chat in a fresh tab. The latter uses only this document's in-memory pathname. There is no automatic navigation, browser history permission or URL database. A draft cannot be reconstructed. A separate extension-origin window receives explicitly parked text.

**Leases.** Visible admitted tabs renew every 25 seconds. The browser does not inspect whether the model is responding. Hidden and previously visited chats remain counted until the last check plus the idle timeout. Refresh does not release the slot. A completed navigation away, tab removal, or toolbar release detaches the tab's holds. A heartbeat alone cannot reclaim an explicitly released slot. Browser shutdown, missed events, extension updates, discarded tabs and clock changes can leave leases until timeout. Sleep ages browser leases and focus periods, never a confirmed live PID. After sleep, rejoin an expired visible tab using its notice. A browser restarted with a fresh salt can require releasing an old lease.

**Failure.** If the host is unreachable or a request takes over 2.5 seconds, a nonmodal notice leaves the page usable. A timed-out write might still complete. Check `singleflight status` or `ideas` before retrying. The extension has no network-level enforcement, no way to guarantee intervention before site scripts run, and no power over a page or user deliberately bypassing it.

## Native boundary

The [native host](https://developer.chrome.com/docs/extensions/develop/concepts/native-messaging) manifest contains the absolute executable path, `stdio` and one allowed extension origin. A checked-in [public manifest key](https://developer.chrome.com/docs/extensions/reference/manifest/key) fixes the unpacked ID. A private signing key is not distributed or needed. The CLI checks the origin argument again.

`chrome.runtime.sendNativeMessage` starts a host for one message. Frames use a native-endian 32-bit length followed by UTF-8 JSON. singleflight limits requests to 16 KiB and replies to 1 MiB. Unknown fields and unrecognized operations are rejected. Browser failures return a generic state without echoing OS errors or inputs.

| Operation | Meaning |
| --- | --- |
| `acquire` | Check a supported browser app, opaque owner and key. Optional owned draft or override ticket. |
| `renew` | Extend an existing holder without adding a slot. |
| `leave` | Detach this owner, optionally for a specific key. |
| `park` | Save a single explicit idea. No idea listing or deletion through this protocol. |
| `status` | Return display metadata, without PIDs, fingerprints, config paths or conversation data. |

Chrome can [stop the worker](https://developer.chrome.com/docs/extensions/develop/concepts/service-workers/lifecycle) between events. A short in-worker queue orders changes to [in-memory session storage](https://developer.chrome.com/docs/extensions/reference/api/storage). The Go transaction is the authority across workers and CLIs. No keep-alive port is required.

## Registration locations

The per-user manifest is named `org.singleflight.host.json`. These paths assume a default browser user data directory. On Linux, an absolute `XDG_CONFIG_HOME` replaces `~/.config` for the browser registration. singleflight itself uses its own [documented data folder](guide.md#privacy-and-ideas).

| Browser selector | macOS manifest directory | Linux manifest directory |
| --- | --- | --- |
| `chrome` | `~/Library/Application Support/Google/Chrome/NativeMessagingHosts` | `~/.config/google-chrome/NativeMessagingHosts` |
| `chromium` | `~/Library/Application Support/Chromium/NativeMessagingHosts` | `~/.config/chromium/NativeMessagingHosts` |
| `chrome-for-testing` | `~/Library/Application Support/Google/ChromeForTesting/NativeMessagingHosts` | `~/.config/google-chrome-for-testing/NativeMessagingHosts` |

Chrome for Testing before version 146 used the Chrome location. See the [official locations and protocol](https://developer.chrome.com/docs/extensions/develop/concepts/native-messaging). Check the manifest's binary path, name and allowed origin before manual removal. Never delete an entire browser profile. Normal uninstall verifies the receipt, preserves changed files and only prunes empty directories it created.

## Measurement

Analytics starts disabled. Summary mode records UTC millisecond times, event kind, concurrent count and elapsed milliseconds for completed sessions and focus intervals. It omits app names. Neither mode records tab IDs, PIDs or session IDs in history. The limit is 10,000 events, so summaries cover retained data only.

The additional `privacy.activity` flag takes effect only with `privacy.analytics` enabled. It adds fixed application and action labels to history. A switch or idea save can include the one app currently occupying a slot. When several are active, the history records their count without guessing which one the user was working in. A park event is best effort after an idea was saved successfully. It carries no text or idea ID. Normal `stats` exports always omit action details. The [Activity exports](guide.md#optional-local-usage) are separate.

- A start increments admissions. Overrides have a separate counter. A rejected target counts once per pending ticket. With overrides off or focus active, each denied check counts. Neither measure equates to a distinct human intention.
- Session duration ends at explicit release, final holder departure, lease expiry or observed process exit. Completed durations are assigned to the exit day. Bins are under 5 minutes, 5 to under 30, 30 to under 60, and 60 or more.
- With analytics enabled only, a terminal launch starts a detached observer that checks process existence about once per second until exit. Its environment contains only the data directory. If it cannot start or misses the exit, the next transaction can overestimate elapsed time. Machine restart drops unknown prior durations.
- Focus time includes a currently running measured interval and is split at UTC midnights. Weekly buckets follow ISO weeks. Concurrency is a snapshot at event times, not a time-weighted average. No idle inference or productivity score is computed.
- Disabling analytics stops new recording at the next operation. Clearing events also stops measurement for active intervals to prevent backfill. Existing explicitly entered ideas are independent of analytics.
