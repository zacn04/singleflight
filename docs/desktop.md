# Mac desktop guard

The optional **singleflight Guard** menu bar app shares the same local slots as your terminal, Chromium and Safari. It checks supported windows in OpenCode, ChatGPT and Claude on macOS 13 or later. It is experimental. A desktop client can accept a second prompt if it hides the change from macOS.

## Before you enable it

[Accessibility](https://support.apple.com/guide/mac-help/allow-accessibility-apps-to-access-your-mac-mh43185/mac) grants broad control of your Mac. Only grant it to a build you trust and where permitted. On a managed Mac, follow your organization's rules. You can use the CLI, Chromium extension and local window without this permission.

The guard examines the frontmost supported app's window, tab selection, control roles and fixed identifiers. A filter attached to that app can see key-down and left-click events. It checks shortcut modifiers, numeric key codes and the control under a click. It never converts typing to text, records keys or clicks, reads messages or titles, takes screenshots, sends input, or inspects API requests. It has no network service. [Local Activity](guide.md#optional-local-usage) is a separate opt-in.

## Set up

1. [Initialize the CLI](guide.md#install). If upgrading, [rebuild and reopen your helpers](guide.md#updating-the-mac-apps) as a set. Run `make ui` from the checkout, or `make guard` for this helper alone.
2. Run `./bin/singleflight ui` and choose **Mac apps → Open desktop guard**. Alternatively, open `dist/singleflight Guard.app`. For a permanent location, copy it to `~/Applications` first and open that copy.
3. Read the prompt and choose **Request access** if appropriate. Review **System Settings → Privacy & Security → Accessibility**. Only the Guard app needs this permission. The regular window and Safari helper do not.
4. Look for a window icon in the menu bar. **Open at login** is optional. Leave the app in a stable location if enabled. A rebuild can change its ad hoc signature and require another review.

## Check coverage without sending a prompt

Start with a free slot. Bring a supported chat window to the front, wait a moment, and inspect `singleflight status` in a separate terminal. Return to the app and check the guard menu.

| Menu state | What to expect |
| --- | --- |
| **Selected tab** | The app exposed a selected tab. Try switching to a different empty tab, then back. The second tab should show a reminder when full. |
| **Window only** | Distinct standard windows count. The guard cannot tell two conversations in this window apart. Recognized new-chat shortcuts can still be intercepted. |
| **Reminders only** | macOS did not allow input filtering. The guard can show a reminder but the application may receive your action. |
| **Waiting** or **Offline** | The guard could not check a supported window. Work remains usable. Check the app, permission, menu and `singleflight doctor`. |

With one slot in use, try **⌘T in OpenCode**. The guard checks **⌘N** in all three clients and **⌘⇧O** in the chat clients too. It can suppress a recognized new-chat shortcut or button before creation. The original session stays usable. If you already selected a blocked window or tab, it checks **Return** in a recognized composer and recognized Send buttons. Ordinary typing and Shift-Return pass through. A reminder never closes the window, navigates, clears a field or replays an action.

To make an exception, wait for **Override once**. If creation was intercepted, repeat it yourself within 20 seconds. The reservation can attach to the next newly seen surface in the same process. An unused reservation expires. **Check again** retries normally. Focus mode disables overrides. You can release a slot in the main window or with `singleflight release ID`.

## What stays open after a block

**The guard stays on while the app that triggered a block is running.** The blocked panel has no close button and ignores Close and Escape. Switching to an unrelated app moves it out of your way. Returning to a still-blocked window or tab brings it back. If a shortcut was stopped before it created a new chat, **Keep current session** cancels that request and returns to your allowed session. It cannot dismiss an existing blocked tab.

The menu names the apps keeping **Pause** and **Quit singleflight Guard** locked. Closing a window, hiding the app, switching tabs or allowing a one-time override leaves this restriction in effect. Quit each named app normally when ready. On macOS a window can close while its app keeps running. The restriction only applies to the desktop guard. The main singleflight window and the Safari reminder can still close normally.

If you need to recover without quitting an app, `singleflight disable` pauses limits across all clients. The guard checks for this even in the background. Wait a few seconds, then use its menu. Run `singleflight enable` when ready. Revoking Accessibility, disabling the relevant adapter or losing the coordinator also permits recovery. The guard leaves macOS Force Quit, logout, restart, shutdown and system administration alone. It never relaunches itself to defeat a quit.

## Where it can miss

- The guard samples about once per second while your session is awake and a supported app is in front. Fast actions can get through. It learns about an already-open window when you bring it forward. It never scans messages or lists conversations in the background.
- The guard follows tab elements and has no access to the provider’s conversation IDs. A sidebar switch inside one tab, a custom canvas or an unlabelled control can escape detection. Settings, file tabs or rebuilt accessibility elements can also look like new sessions. A remapped shortcut or keyboard layout can be ambiguous. Check the menu before relying on a specific app version.
- Returning to the same recognized tab preserves its slot. Closing an observed window, a confirmed departure from the same complete tab strip, quitting the app, pausing or quitting the guard releases its claims. An unseen close can take until the next foreground check or the configured idle timeout. A guard crash frees its slots on the next coordinator check.
- OpenCode uses `applications.opencode` and the coding-agent limit. ChatGPT and Claude use `applications.chatgpt` and `applications.claude_web` and the chat limit. The guard recognizes the classic and unified ChatGPT bundle IDs, so other views in the unified app can also count.
- If an action is caught incorrectly, use the [recovery option](#what-stays-open-after-a-block). Use **Check again** to rejoin after an explicit release. Disable the relevant adapter in `config.toml` to exclude it. For the strongest OpenCode coverage use a [wrapped terminal with its session plugin](guide.md#conversations-inside-a-running-tool).

The [implementation](../macos/guard/Accessibility.swift) uses Apple's [Accessibility API](https://developer.apple.com/documentation/applicationservices/axuielement) and [process-specific event taps](../macos/guard/Input.swift). The [OpenCode menus](https://github.com/anomalyco/opencode/blob/c9577fb771818fcf19041092a67ab1da553fcbe9/packages/desktop/apps/desktop/src/shell/menus/menubar.rs) and [AccessKit tab representation](https://github.com/AccessKit/accesskit/blob/e3d1bcfb7e71853f182666d8bd9d8c4cdc0bad63/adapters/macos/src/node.rs) inform these checks. Synthetic tests cover admission, filter decisions and lifecycle. They cannot guarantee how an installed client exposes its UI.

## Remove

Turn off **Open at login**. If Quit is locked, run `singleflight disable` and wait for the menu to update. Choose **Quit singleflight Guard**, check **System Settings → General → Login Items & Extensions**, and revoke the guard's Accessibility access. Remove any installed copy of **singleflight Guard.app**. Follow the [uninstall guide](guide.md#uninstall) for the other components and optional history.
