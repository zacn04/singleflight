# Threat model

## What is protected

The user wants a pause before a context switch, without sending private conversations to another service, losing drafts or allowing a browser to run terminal commands. The local user controls installation, limits, release and deletion. This tool is unsuitable for mandatory access control, employee monitoring or supervising an untrusted computer.

## Trust boundaries

| Boundary | Safeguards | Residual risk |
| --- | --- | --- |
| Web page → extension | Exact HTTPS site matches, top frame only, isolated content scripts, no external messaging, no page bridge, no page text or composer reads. | Pages can change routes, remove DOM, simulate navigation or infer from the presence of an intervention. A lookalike window could be misleading. |
| Intervention → idea entry | Closed shadow root, trusted button clicks and an extension-origin idea window. Only the explicit input is submitted. | Other privileged extensions, screen capture, accessibility tools or a compromised browser may observe it. Do not save secrets. |
| Extension → worker | Check extension ID, message action, origin and top-frame identity. Only the extension idea page can send a parked idea. No web-accessible resources. | A compromised extension has site access. Review source and extension ID before loading. |
| Worker → executable | Fixed native host, exact origin allowlist, repeated argument check, limited schema and frame sizes. No command, process launch, file path, general config, arbitrary PID or global release operation. | Origin checks rely on the browser. A local process can supply an argument itself. An unpacked extension's public ID is not authentication against the local user. |
| Optional Safari helper → Safari | Foreground PID only, fixed read-only Apple events, no JavaScript, no navigation, no background address list. Only a salted fingerprint and random tab token enter the ledger. | Automation grants broad control of Safari. The front address can contain private data even on unrelated sites or in private windows. A modified helper could misuse this permission. Skip this component if the scope is unsuitable. |
| Optional Mac window → coordinator | In-process library, no browser or network access. Only fixed actions. Release and delete require confirmation. The screenshot fixture uses synthetic data and an isolated home. | The window displays your parked ideas. Close it before screen sharing. Local processes running as your user can already access these files. |
| Executable → filesystem | Private directory, 0600 files, owner and type checks, bounded reads, no-follow final components, advisory lock, atomic replacement, verified registration receipts. | Same-user code, administrators, compromised parent directories, disk backups and filesystem snapshots can read or alter files. No at-rest encryption or secure erasure is promised. |
| CLI → agent | Launch only an explicit supported basename, resolve it via PATH and execute the supplied argument vector without shell interpolation. Browser code cannot reach this path. | Your PATH, shells, binaries and their own logs or network behavior are trusted independently. A malicious binary can disregard singleflight. |
| Existing terminal jobs → coordinator | Use own-user kernel process metadata and foreground group. For recognized names, check the terminal device and its input mode. No reading or altering terminal data, command lines or environments. A release exception uses a boot digest, PID and start stamp. | Other process names can appear transiently in memory. A name and terminal mode can be ambiguous. An enabled browser adapter can learn the app name and time since detection through the same status view as a wrapped session. Set `behavior.detect_running_agents = false` to turn off discovery. |
| Opt-in terminal hooks → coordinator | A process-bound marker, fixed executable, typed event metadata and bounded input. OpenCode supplies a root ID only. Claude Code and Codex supply full local events, which can include prompts. The decoder skips unneeded fields. No request is replayed or sent to an external service. | The tools control which events fire, what goes to their own histories, which descendants inherit environment variables, and which hooks they trust. The event can be present briefly in pipe and process memory. Same-user processes can imitate a hook. |

## Data minimization

No account, server, tracking SDK, remote font or network client is used at runtime. Provider pages and agents continue their own normal network activity. Chromium supplies document metadata to extensions as part of its API. singleflight uses sender origin, frame and tab identity and matches local path shapes. The site, browser and shell may independently retain history.

- No prompt, network payload, generated output, raw page URL, title, API key, cookie, agent argument vector or project directory is written to the singleflight ledger.
- In-tool admission uses a short, launch-specific pseudonym. A longer digest can appear on a pending ticket. The fresh salt stays with the running process. The Codex command is fixed when installed. No hook field or browser input becomes shell code. singleflight never changes trust decisions. Decline the optional adapters if local event delivery is inappropriate for your work.
- Process identity is PID plus an OS start stamp. The boot ID is digested. Active browser keys are short salted identifiers. Tab bindings and the salt live in browser session memory or the optional Safari helper’s process memory. An admitted Chromium pathname can remain inside the current document for an explicitly requested return. A fingerprint is pseudonymous and can still disclose repeated use within the same session.
- A local settings file, installation receipt and host manifest can disclose a home path. Live claims disclose application names and timing. Short-lived pending requests reveal that a limit was encountered. Stale metadata is swept on the next coordinator transaction. With analytics off, no completed session history is intentionally retained.
- Ideas are **user-entered plaintext**. There is no extraction from the page or CLI prompt. Shell arguments and redirected stats can have independent copies elsewhere. A user can inspect, complete, delete or purge ideas. An interrupted file swap may leave a private temporary file. Review leftover files before deleting them.
- Analytics is opt-in and local. Clearing it deletes the usage events from the current snapshot. It cannot erase previous exports or filesystem snapshots.

## Failure and recovery

The browser fails open with a notice if communication fails. An uncertain native write can commit even if no response arrives. A wrapped CLI launch reports an error instead of silently claiming success. Existing processes continue independently. Kill signals are never used for enforcement or release. A zero-signal OS existence check may be used to distinguish a vanished PID.

Blocked UI can appear after the site has loaded. Browser content scripts cannot veto all SPA transitions or restore a draft discarded by the site. Browser sleep, update or crash can leave stale claims. Manual release and bounded browser leases provide recovery. See [recovery and uninstall](guide.md#recovery).

The host registration is user-level only. singleflight never edits managed settings or agent binaries. If developer mode or native messaging is prohibited, leave the browser component uninstalled and use the CLI within applicable policy. See [security reporting](../SECURITY.md).
