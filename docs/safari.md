# Safari on macOS

singleflight for Safari is an optional menu bar app for macOS 13 and later. Open it once, enable **Open at login**, and use Safari normally. It counts the front chat against the same limits as the Chrome extension and zsh. A second conversation brings up a reminder. No page is redirected, closed or edited.

## Decide whether to use it

**Automation is a browser-wide macOS permission.** It cannot be restricted to three websites. When Safari is frontmost the app requests the address of its current tab, including on unrelated sites and in private windows. The address is transient. The app matches exact HTTPS origins and supported conversation paths, ignores the query and fragment, and keeps only a salted fingerprint for supported chats. It never requests page text, tab titles, source, cookies, browsing history or background tab addresses.

If that permission is too broad for you, skip this component. The Chromium extension has site-specific permissions. This helper needs no Accessibility, Screen Recording, Full Disk Access, JavaScript from Apple Events, or unsigned-extension setting. Follow organizational policy.

A regular [Safari web extension](https://developer.apple.com/documentation/safariservices/running-your-safari-web-extension) normally needs an Apple signing identity to stay enabled across restarts. Safari routes [native messages](https://developer.apple.com/documentation/safariservices/messaging-between-the-app-and-javascript-in-a-safari-web-extension) to an app extension of its own. Loading the Chromium folder alone cannot connect Safari to this coordinator.

## Set up

1. Install the [CLI](guide.md#install) first. Run `singleflight init` using the default `~/.config/singleflight`. The app and CLI must share a data directory. Shell-only environment overrides do not normally reach login items.
2. From a source checkout, run `make safari` with Go and Apple Command Line Tools. A built macOS archive already includes the app in `dist`.
3. In Finder, copy **singleflight for Safari.app** from `dist` to **Applications** in your home folder. Use a stable location. The build is locally signed with an ad hoc signature and is not notarized. Build from source if a downloaded copy is disallowed. Do not bypass Gatekeeper or managed settings.
4. Open that copy. Click the half-filled circle in the menu bar and select **Open at login**. If macOS asks, approve the login item in **System Settings → General → Login Items & Extensions**. The [login item](https://developer.apple.com/documentation/servicemanagement/smappservice/mainapp) is optional.
5. Bring Safari forward. Choose **Allow** on the macOS Automation request if you accept the scope above. You can change this in **System Settings → Privacy & Security → Automation → singleflight for Safari → Safari**. The app can be running before it has access.

The following commands work with the per-user install path. The check reports the app process, local coordinator and login status. Check permission using the running app's menu while Safari is in front.

```sh
helper="$HOME/Applications/singleflight for Safari.app/Contents/MacOS/SingleflightSafari"
"$helper" --enable-login
"$helper" --check
```

## Try it without inference

Start with an available slot and open `https://chatgpt.com/` in Safari. Give the helper a moment to sample. Look for **Safari chat counted** in its menu or **ChatGPT** in `singleflight status`. Open a second blank chat in another tab. The pause symbol and a nonactivating panel should appear. No prompt or account is required for a matching route. An already-active terminal or Chromium session can trigger the reminder on your first Safari chat.

Switch back manually, save an explicit idea locally, or deliberately override after the delay. **Check again** retries the current page. **Release Safari slots** detaches claims owned by this copy of the helper. Other clients continue. Closing the reminder leaves the page usable. Open the menu to check again.

## What it can miss

- The app samples Safari's selected tab about once per second while Safari is active. A site can start work before the reminder appears. The panel does not intercept keystrokes, block requests, or enforce navigation. No tab addresses are requested while other apps are active.
- The same [route shapes](architecture.md#browser-identity-and-lifetime) are recognized. Safari supplies a window ID and tab index. It does not supply a stable tab ID or a reason for navigation. A draft turning into a conversation in one position is treated as a first send. Opening history from a draft can look the same. Rapid switches, tab reordering, rearranged windows and multiple profiles can be ambiguous.
- Only the foreground Safari chat renews a lease. Switching away keeps the old claim until a detected departure, explicit release or the configured browser timeout. A background tab closing can go unnoticed. Safari quit and normal helper quit detach this helper's claims. A crash or sleep can leave an expired lease for the next transaction to collect.
- An offline coordinator or denied permission leaves Safari usable. Check the menu, run `singleflight doctor` and inspect `singleflight status`. Use `singleflight release ID` for a stale slot. `singleflight disable` pauses admissions and the helper's address checks on the next status poll. Quit the menu app to stop immediately.
- A local rebuild can change the ad hoc code signature. macOS may ask for permission again. Verify access and the login item after replacing the app.

## Remove

Finish saving any open idea. Turn off **Open at login** in the menu, then choose **Quit singleflight for Safari**. Alternatively run `"$helper" --disable-login` before quitting. Confirm the entry is off in Login Items, revoke its Safari access in Automation, and move the app to the Trash. If you created additional copies, remove them too. macOS maintains its own app and permission records.

The CLI never removes apps or edits macOS privacy settings. Follow [full uninstall](guide.md#uninstall) to remove the Chrome extension, shell hook, native registration and optional local data.
