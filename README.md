<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/singleflight-dark.svg">
  <img width="100%" src="docs/images/singleflight-light.svg" alt="singleflight — One AI session at a time.">
</picture>

<p align="center">
  <a href="#quick-start">Quick start</a> &nbsp;·&nbsp;
  <a href="#mac-app">Mac app</a> &nbsp;·&nbsp;
  <a href="docs/guide.md">Guide</a> &nbsp;·&nbsp;
  <a href="CONTRIBUTING.md">Contribute</a>
</p>

You start Claude Code. While it’s working, you open ChatGPT to explore a second idea.

**singleflight gives you a moment to decide.** Return to the first task, save the idea for later, or wait 60 seconds to make an exception. Your agent keeps running.

One [configurable limit](docs/guide.md#configuration) covers interactive agents, connected browser chats and supported Mac windows on the same computer. singleflight runs locally, with no account, telemetry, or background coordinator.

## Quick start

With Go 1.26.11 and Make, run this in an interactive zsh terminal on macOS or Linux.

```sh
git clone https://github.com/zacn04/singleflight.git
cd singleflight
make cli
export PATH="$PWD/bin:$PATH"
singleflight init
eval "$(singleflight shell zsh)"
```

Use `claude`, `opencode`, or `codex` as usual. [Already have a terminal agent open?](docs/guide.md#already-open-terminals) Run `singleflight status` to see what it picked up. A waiting agent keeps its slot until you exit or release it.

The shell integration lasts for this terminal. [Set it up for future shells](docs/guide.md#terminal) or run a single tool with `singleflight run -- claude`.

```sh
singleflight status
singleflight park "Investigate reward variance"
singleflight ideas
singleflight focus 60m
```

## Mac app

See what’s in flight, start a focus period, or collect ideas without switching tasks. Press **⌘N** to write an idea and **Return** to save it.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/desk-dark.png">
    <img src="docs/images/desk-light.png" width="480" alt="The local Mac window with one Claude Code session, parked ideas, Activity, and setup controls for browsers and Mac apps.">
  </picture>
</p>

```sh
npm ci --ignore-scripts  # Optional, for Chromium setup
make ui
singleflight ui
```

The [window](docs/guide.md#mac-window) requires macOS 13+ and Apple Command Line Tools. You can close it at any time. [Upgrading an existing install?](docs/guide.md#updating-the-mac-apps)

- **Browser extensions** prepares the Chromium host and reveals the folder for **Load unpacked**. You can also open the Safari helper here.
- **Mac apps** opens the optional desktop guard. After a block, [Pause and Quit stay locked](docs/desktop.md#what-stays-open-after-a-block) while the app that triggered it is running.
- **Activity** lets you opt into local summaries or see which tool you tried to open during a session. Both start off.

## Connect your tools

| Where you work | What singleflight checks |
| --- | --- |
| [Claude Code, OpenCode and Codex CLI](docs/guide.md#terminal) | Interactive launches, including `opencode2`, and recognizable sessions already running on this computer. Batch commands and direct API requests stay outside the launch guard. |
| [Inside a running agent](docs/guide.md#conversations-inside-a-running-tool) | Optional OpenCode commands and Claude Code or Codex hooks. A tool can create an empty thread before a hook can reject the next prompt. |
| [Chrome and Chromium](docs/guide.md#chromium) | ChatGPT conversations across tabs, refreshes and in-page navigation. Claude.ai and Gemini support is experimental. |
| [Safari](docs/safari.md) | A separate menu bar helper checks the front tab and shows a reminder. It requires macOS Automation access. |
| [OpenCode, ChatGPT and Claude for Mac](docs/desktop.md) | Experimental Accessibility guard for recognized windows, tabs, new-chat shortcuts and send controls. Custom tabs or same-window switches can get through. |

This is voluntary. singleflight never kills an agent or intercepts model traffic. Use `singleflight release ID` to free a slot, or `singleflight disable` to pause enforcement. [See the limits of each adapter.](docs/architecture.md)

## Privacy

No prompt history, model output, conversation titles or raw URLs go into singleflight’s files. The optional Claude Code and Codex hooks receive local events containing prompts and skip that text. Parked ideas are plaintext you enter explicitly. [Local usage summaries](docs/guide.md#optional-local-usage) are off by default.

[Inspect or delete your data](docs/guide.md#privacy-and-ideas) · [Uninstall](docs/guide.md#uninstall) · [Threat model](docs/threat-model.md)

## Development

[Build and test](docs/build.md) · [Architecture](docs/architecture.md) · [Security](SECURITY.md) · [Code of conduct](CODE_OF_CONDUCT.md) · [Changelog](CHANGELOG.md) · [MIT license](LICENSE) · [Third-party notices](THIRD_PARTY.md)
