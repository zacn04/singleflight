import AppKit
import ServiceManagement

private struct Reading {
    let message: String
    var result: GuardResult?
}

// AX requests and ledger I/O are confined to this queue, away from input.
private final class Observer: @unchecked Sendable {
    let reader = SurfaceReader()
    let policy = WindowPolicy()
    private var lastCheck = Date.distantPast
    private var lastApp: MacClient?
    private var status = "unavailable"

    func read(_ app: NSRunningApplication, action: GuardAction, expected: Surface?) -> Reading {
        let now = Date()
        guard let client = MacClient(bundleID: app.bundleIdentifier) else { return Reading(message: "Waiting for a supported app") }
        if lastApp != client || !(0..<3).contains(now.timeIntervalSince(lastCheck)) {
            status = Decision.ask(["op":"status","app":client.rawValue]).state
            lastCheck = now
            lastApp = client
        }
        guard status == "ready" else {
            if status == "disabled" { policy.expired(now: now) { $0.client == client } }
            return Reading(message: status == "disabled" ? "Limits paused for \(client.name)" : "Offline · Run singleflight doctor")
        }
        let (target, closed, missing) = reader.read(app)
        policy.expired(now: now) { closed.contains($0.window) || ($0.window == target?.window && missing.contains($0.tab)) }
        guard let target else { return Reading(message: "Waiting for an accessible window") }
        let check = expected == nil || target == expected ? action : .observe
        let r = policy.visit(target, check, now: now)
        switch r.decision.state {
        case "blocked": return Reading(message: "Another session is active", result: r)
        case "allowed":
            let scope = reader.seesTab ? "selected tab" : "window only"
            return Reading(message: r.permission == nil ? "\(target.client.name) · \(scope)" : "Repeat the action once", result: r)
        case "released": return Reading(message: "Slot released · Check again to rejoin", result: r)
        case "disabled": return Reading(message: "This app is off in config.toml")
        default: return Reading(message: "Offline · This window is unguarded")
        }
    }
}

@MainActor
final class DesktopGuard: NSObject, NSApplicationDelegate, NSMenuDelegate {
    private let queue = DispatchQueue(label: "org.singleflight.guard", qos: .userInitiated)
    private let observer = Observer()
    private let input = AppInput()
    private let panel = FocusPanel()
    private var item: NSStatusItem!
    private var message = "Starting"
    private var timer: Timer?
    private var generation = 0
    private var busy = false
    private var suspended = false
    private var paused = false
    private var inputFailed = false
    private var hadAccess = false
    private var lastCleanup = Date.distantPast
    private var exitPolicy = GuardExitPolicy()
    private var lastHealthCheck = Date.distantPast
    private var checkingHealth = false
    private var systemExitRequested = Date.distantPast

    func applicationDidFinishLaunching(_ note: Notification) {
        item = NSStatusBar.system.statusItem(withLength: NSStatusItem.squareLength)
        item.button?.image = NSImage(systemSymbolName: "macwindow", accessibilityDescription: "singleflight Guard")
        item.menu = NSMenu()
        item.menu?.autoenablesItems = false
        item.menu?.delegate = self
        input.action = { [weak self] action in self?.check(action) }
        input.used = { [weak self] key in
            guard let self else { return }
            self.panel.hide()
            let observer = self.observer
            self.queue.async { observer.policy.used(key, now: Date()) }
        }
        input.failed = { [weak self] in self?.inputFailed = true }
        let center = NSWorkspace.shared.notificationCenter
        center.addObserver(self, selector: #selector(changed), name: NSWorkspace.didActivateApplicationNotification, object: nil)
        center.addObserver(self, selector: #selector(quitApp(_:)), name: NSWorkspace.didTerminateApplicationNotification, object: nil)
        center.addObserver(self, selector: #selector(systemExit), name: NSWorkspace.willPowerOffNotification, object: nil)
        for name in [NSWorkspace.willSleepNotification, NSWorkspace.sessionDidResignActiveNotification] {
            center.addObserver(self, selector: #selector(sleep), name: name, object: nil)
        }
        for name in [NSWorkspace.didWakeNotification, NSWorkspace.sessionDidBecomeActiveNotification] {
            center.addObserver(self, selector: #selector(wake), name: name, object: nil)
        }
        let tick = Timer(timeInterval: 1, target: self, selector: #selector(poll), userInfo: nil, repeats: true)
        tick.tolerance = 0.2
        timer = tick
        RunLoop.main.add(tick, forMode: .common)
        if !Access.trusted { permission() }
        poll()
    }

    private var front: NSRunningApplication? {
        guard !suspended && !paused, let app = NSWorkspace.shared.frontmostApplication, app.isActive,
              !app.isTerminated, MacClient(bundleID:app.bundleIdentifier) != nil else { return nil }
        return app
    }

    private func show(_ text: String) {
        message = text
        item.button?.toolTip = "singleflight Guard · " + text
    }

    private func stop() {
        generation += 1
        input.stop()
        panel.hide()
    }

    @objc private func changed() {
        stop()
        inputFailed = false
        poll()
    }

    @objc private func sleep() { suspended = true; stop() }
    @objc private func wake() { suspended = false; changed() }
    @objc private func systemExit() { systemExitRequested = Date() }

    @objc private func quitApp(_ note: Notification) {
        guard let app = note.userInfo?[NSWorkspace.applicationUserInfoKey] as? NSRunningApplication,
              MacClient(bundleID: app.bundleIdentifier) != nil else { return }
        let pid = app.processIdentifier
        exitPolicy.prune(access: Access.trusted)
        if input.pid == pid { stop() }
        let watcher = observer
        queue.async {
            watcher.reader.forget(pid)
            watcher.policy.expired(now: Date()) { $0.pid == pid }
        }
    }

    @objc private func poll() {
        if suspended || paused { return }
        let now = Date()
        if !(0..<15).contains(now.timeIntervalSince(lastCleanup)) {
            lastCleanup = now
            let watcher = observer
            queue.async { watcher.policy.expired(now: Date()) { _ in false } }
        }
        let trusted = Access.trusted
        exitPolicy.prune(access: trusted)
        if !exitPolicy.canStop { checkHealth(now) }
        if hadAccess && !trusted {
            stop()
            let watcher = observer
            queue.async { watcher.reader.reset(); watcher.policy.reset() }
        }
        hadAccess = trusted
        guard trusted, front != nil else {
            if input.pid != nil { stop() }
            show(trusted ? "Waiting for a supported app" : "Accessibility is off")
            return
        }
        check(.observe)
    }

    // Explicit disable, an unavailable coordinator or revoked permission
    // must allow recovery even while all affected apps are in the background.
    private func checkHealth(_ now: Date) {
        guard !checkingHealth, !(0..<3).contains(now.timeIntervalSince(lastHealthCheck)) else { return }
        checkingHealth = true
        lastHealthCheck = now
        let clients = exitPolicy.clients
        queue.async {
            let inactive = clients.filter { Decision.ask(["op":"status", "app":$0.rawValue]).state != "ready" }
            DispatchQueue.main.async {
                self.checkingHealth = false
                self.exitPolicy.prune(access: Access.trusted, inactive: inactive)
                if let current = self.input.active, inactive.contains(current.surface.client) { self.stop() }
            }
        }
    }

    private func check(_ action: GuardAction) {
        guard let app = front, Access.trusted else { stop(); return }
        if busy, case .observe = action { return }
        let expected = input.active?.surface
        let watcher = observer
        let version = generation
        busy = true
        queue.async {
            let reading = autoreleasepool { watcher.read(app, action:action, expected:expected) }
            DispatchQueue.main.async {
                self.busy = false
                if let r = reading.result, !self.paused && Access.trusted {
                    self.exitPolicy.observe(r) { !app.isTerminated }
                }
                guard self.generation == version, self.front?.processIdentifier == app.processIdentifier else { return }
                self.show(reading.message)
                guard let r = reading.result, Access.trusted else { self.stop(); return }
                if !r.needsInput {
                    self.input.stop()
                } else if !self.inputFailed && self.input.listen(to: app.processIdentifier) {
                    self.input.active = r
                } else {
                    self.inputFailed = true
                    self.show("Reminders only · Check Accessibility")
                }
                if r.decision.state == "blocked" || r.permission != nil {
                    let creating = r.request && !r.originalBlocked && r.decision.state == "blocked"
                    let stay: (() -> Void)? = creating ? { [weak self] in self?.check(.keepCurrent(r.checked)) } : nil
                    let guidance = r.request ? "Your current session stays open." : "Return to the original tab. Your draft stays in place."
                    self.panel.present(r.decision, checked:r.checked,
                        guidance: guidance + " The guard stays on while \(r.surface.client.name) is open.",
                        dismissible: false, keepCurrent: stay,
                        retry: { [weak self] in self?.check(.retry) },
                        confirm: { [weak self] in self?.check(.confirm(r.checked)) },
                        park: { [weak self] in self?.panel.parkIdea() })
                } else { self.panel.hide() }
            }
        }
    }

    func menuNeedsUpdate(_ menu: NSMenu) {
        exitPolicy.prune(access: Access.trusted)
        menu.removeAllItems()
        func add(_ text: String, _ action: Selector? = nil) -> NSMenuItem {
            let row = menu.addItem(withTitle: text, action: action, keyEquivalent: "")
            row.target = self
            row.isEnabled = action != nil
            return row
        }
        _ = add("singleflight Guard")
        _ = add(message)
        if let reason = exitPolicy.explanation { _ = add(reason) }
        menu.addItem(.separator())
        if !Access.trusted { _ = add("Allow Accessibility…", #selector(permission)) }
        else if !paused { _ = add("Check again", #selector(retry)) }
        let pause = add(paused ? "Resume desktop guard" : "Pause and release desktop slots", #selector(toggle))
        pause.isEnabled = exitPolicy.canStop
        _ = add("Save idea for later…", #selector(park))
        menu.addItem(.separator())
        let login = add("Open at login", #selector(toggleLogin))
        login.state = SMAppService.mainApp.status == .enabled ? .on : .off
        let quit = add("Quit singleflight Guard", #selector(quit))
        quit.keyEquivalent = "q"
        quit.isEnabled = exitPolicy.canStop
    }

    @objc private func permission() {
        let ask = NSAlert()
        ask.messageText = "Allow the desktop guard?"
        ask.informativeText = "Accessibility grants broad access to this Mac. The guard checks windows, selected tabs and supported controls in OpenCode, ChatGPT and Claude. It filters new-chat shortcuts and recognized send controls. It never saves input or reads message text. Continue only if permitted."
        ask.addButton(withTitle:"Request access")
        ask.addButton(withTitle:"Later")
        if ask.runModal() == .alertFirstButtonReturn { Access.request() }
    }
    @objc private func park() { panel.parkIdea() }
    @objc private func retry() { inputFailed = false; check(.retry) }
    @objc private func toggle() {
        exitPolicy.prune(access: Access.trusted)
        guard exitPolicy.canStop else { return }
        paused.toggle()
        stop()
        if paused {
            let watcher = observer
            queue.async { watcher.reader.reset(); watcher.policy.reset() }
            show("Paused")
        } else { changed() }
    }
    @objc private func toggleLogin() {
        if SMAppService.mainApp.status == .requiresApproval { SMAppService.openSystemSettingsLoginItems(); return }
        do { try Login.set(SMAppService.mainApp.status != .enabled) }
        catch { show("Check Login Items in System Settings") }
    }
    @objc private func quit() {
        exitPolicy.prune(access: Access.trusted)
        if exitPolicy.canStop { NSApp.terminate(nil) }
    }

    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        // AppKit can also deliver a normal Quit without going through our
        // menu. Never veto a system logout, shutdown, restart or Quit All.
        exitPolicy.prune(access: Access.trusted)
        let reason = NSAppleEventManager.shared().currentAppleEvent?.paramDescriptor(forKeyword: AEKeyword(kAEQuitReason))
        let ending = reason != nil || (0..<60).contains(Date().timeIntervalSince(systemExitRequested))
        guard exitPolicy.canQuit(systemExit: ending) else {
            if let reason = exitPolicy.explanation { show(reason) }
            return .terminateCancel
        }
        suspended = true
        timer?.invalidate()
        stop()
        let watcher = observer
        queue.async {
            watcher.policy.reset()
            DispatchQueue.main.async { NSApp.reply(toApplicationShouldTerminate: true) }
        }
        return .terminateLater
    }
}
