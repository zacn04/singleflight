
import AppKit
import ServiceManagement

enum Login {
    static var status: String {
        switch SMAppService.mainApp.status {
        case .enabled: return "enabled"
        case .notRegistered: return "off"
        case .requiresApproval: return "needs approval in System Settings → General → Login Items"
        default: return "unavailable"
        }
    }

    static func set(_ enabled: Bool) throws {
        let app = SMAppService.mainApp
        // A never-registered app can report .notFound on its first run.
        // Pending approval is a user decision. Never retry over that choice.
        switch (enabled, app.status) {
        case (true, .notRegistered), (true, .notFound): try app.register()
        case (false, .enabled), (false, .requiresApproval): try app.unregister()
        default: break
        }
    }
}

private struct Display {
    let text: String
    var visit: Visit?
    var warning = false
}

// All Safari events and coordinator transactions run off the UI thread.
// Only the display decision comes back. The browser can never issue an action.
// All access (including its Flight) is confined to Helper.queue.
private final class Monitor: @unchecked Sendable {
    let flight = Flight()
    private var approvedPID: pid_t?
    private var askedPID: pid_t?
    private var nextPermissionCheck = Date.distantPast
    private var checked = Date.distantPast
    private var status = Decision(state: "unavailable")

    func poll(_ app: NSRunningApplication, retry: Bool, confirmation: Visit?) -> Display {
        dispatchPrecondition(condition: .notOnQueue(.main))
        var refresh = retry
        let now = Date()
        if !(0..<3).contains(now.timeIntervalSince(checked)) || retry || confirmation != nil {
            checked = now
            status = Decision.ask(["op": "status"])
            if let visit = flight.current, visit.decision.state == "blocked" {
                refresh = refresh || visit.decision.sessions?.map(\.id) != status.sessions?.map(\.id)
                    || (visit.decision.focus_seconds != nil) != (status.focus_seconds != nil)
            }
        }
        if status.state == "disabled" {
            flight.leaveAll()
            return Display(text: "Paused by singleflight disable")
        }
        guard status.state == "ready" else {
            return Display(text: "Offline · Run singleflight doctor", warning: true)
        }
        guard app.bundleIdentifier == Safari.bundleID, app.isActive && !app.isTerminated else {
            return Display(text: "Waiting for Safari")
        }
        if approvedPID != app.processIdentifier {
            let pid = app.processIdentifier
            let first = askedPID != pid
            askedPID = pid
            guard (first || retry || Date() >= nextPermissionCheck),
                  Safari.permission(pid: pid, prompt: first || retry) == noErr else {
                if first || retry || Date() >= nextPermissionCheck {
                    nextPermissionCheck = Date().addingTimeInterval(15)
                }
                return Display(text: "Allow Safari in Privacy & Security → Automation", warning: true)
            }
            approvedPID = pid
        }
        switch Safari.read(app, hasTabs: flight.hasTabs) {
        case .chat(let page):
            let visit = flight.observe(page, now: now, retry: refresh, confirmation: confirmation)
            switch visit.decision.state {
            case "allowed": return Display(text: "Safari chat counted", visit: visit)
            case "blocked": return Display(text: "Another session is active", visit: visit)
            case "released": return Display(text: "Slot released · Check again to rejoin", visit: visit)
            case "disabled": return Display(text: "This site is off in config.toml")
            default: return Display(text: "Offline · Run singleflight doctor", visit: visit, warning: true)
            }
        case .outside(let tab):
            flight.outside(tab)
            return Display(text: "Ready for a chat")
        case .noWindows:
            flight.leaveAll()
            return Display(text: "Waiting for a Safari window")
        case .denied:
            approvedPID = nil
            return Display(text: "Allow Safari in Privacy & Security → Automation", warning: true)
        case .inactive: return Display(text: "Waiting for Safari")
        case .unavailable: return Display(text: "Safari didn’t respond · Checking again", warning: true)
        }
    }
}

@MainActor
final class Helper: NSObject, NSApplicationDelegate, NSMenuDelegate {
    private let monitor = Monitor()
    private let queue = DispatchQueue(label: "org.singleflight.safari.read", qos: .utility)
    private let panel = FocusPanel()
    private var timer: Timer?
    private var item: NSStatusItem!
    private var display = Display(text: "Waiting for Safari")
    private var generation = 0
    private var busy = false
    private var hasTabs = false

    func applicationDidFinishLaunching(_ notification: Notification) {
        item = NSStatusBar.system.statusItem(withLength: NSStatusItem.squareLength)
        item.menu = NSMenu()
        item.menu?.delegate = self
        update(display)
        let center = NSWorkspace.shared.notificationCenter
        for name in [NSWorkspace.didActivateApplicationNotification, NSWorkspace.didWakeNotification,
                     NSWorkspace.sessionDidBecomeActiveNotification] {
            center.addObserver(self, selector: #selector(focusChanged), name: name, object: nil)
        }
        for name in [NSWorkspace.willSleepNotification, NSWorkspace.sessionDidResignActiveNotification] {
            center.addObserver(self, selector: #selector(suspend), name: name, object: nil)
        }
        center.addObserver(self, selector: #selector(terminated(_:)),
                           name: NSWorkspace.didTerminateApplicationNotification, object: nil)
        focusChanged()
    }

    private func update(_ result: Display) {
        display = result
        let blocked = result.visit?.decision.state == "blocked"
        let symbol = result.warning ? "exclamationmark.circle" : (blocked ? "pause.circle.fill" : "circle.lefthalf.filled")
        let label = "singleflight · " + result.text
        if item.button?.toolTip != label {
            item.button?.image = NSImage(systemSymbolName: symbol, accessibilityDescription: label)
            item.button?.toolTip = label
        }
        if let visit = result.visit, blocked || visit.decision.state == "unavailable" {
            panel.present(visit, retry: { [weak self] in self?.retry() },
                confirm: { [weak self] in self?.poll(confirmation: visit) },
                park: { [weak self] in self?.park() })
        } else {
            panel.hide()
        }
    }

    func menuNeedsUpdate(_ menu: NSMenu) {
        menu.removeAllItems()
        func add(_ text: String, _ action: Selector? = nil) -> NSMenuItem {
            let entry = menu.addItem(withTitle: text, action: action, keyEquivalent: "")
            entry.target = self
            return entry
        }
        _ = add("singleflight for Safari")
        _ = add(display.text)
        menu.addItem(.separator())
        if frontSafari != nil { _ = add("Check again", #selector(retry)) }
        if hasTabs { _ = add("Release Safari slots", #selector(releaseSafari)) }
        _ = add("Save idea for later…", #selector(park))
        menu.addItem(.separator())
        let login = add("Open at login", #selector(toggleLogin))
        login.state = SMAppService.mainApp.status == .enabled ? .on : .off
        if SMAppService.mainApp.status == .requiresApproval { _ = add(Login.status) }
        _ = add("Quit singleflight for Safari", #selector(quit)).keyEquivalent = "q"
    }

    private var frontSafari: NSRunningApplication? {
        guard let app = NSWorkspace.shared.frontmostApplication, app.bundleIdentifier == Safari.bundleID,
              app.isActive, !app.isTerminated else { return nil }
        return app
    }

    @objc private func suspend() {
        generation += 1
        timer?.invalidate()
        timer = nil
        panel.hide()
    }

    @objc private func focusChanged() {
        suspend()
        guard frontSafari != nil else {
            update(Display(text: "Waiting for Safari"))
            return
        }
        poll()
        let next = Timer(timeInterval: 0.85, target: self, selector: #selector(tick), userInfo: nil, repeats: true)
        next.tolerance = 0.15
        RunLoop.main.add(next, forMode: .common)
        timer = next
    }

    @objc private func tick() { poll() }

    private func poll(retry: Bool = false, confirmation: Visit? = nil) {
        guard let app = frontSafari, !busy else { return }
        busy = true
        let expected = generation
        let monitor = self.monitor
        queue.async {
            let result = autoreleasepool { monitor.poll(app, retry: retry, confirmation: confirmation) }
            let tracked = monitor.flight.hasTabs
            DispatchQueue.main.async {
                self.busy = false
                self.hasTabs = tracked
                guard self.generation == expected,
                      self.frontSafari?.processIdentifier == app.processIdentifier else { return }
                self.update(result)
            }
        }
    }

    @objc private func retry() {
        panel.hide()
        poll(retry: true)
    }

    @objc private func park() { panel.parkIdea() }

    @objc private func releaseSafari() {
        generation += 1
        panel.hide()
        let monitor = self.monitor
        queue.async {
            let released = monitor.flight.release()
            DispatchQueue.main.async {
                self.hasTabs = !released
                self.update(Display(text: released ? "Safari slots released" : "Offline · Run singleflight doctor",
                                    warning: !released))
            }
        }
    }

    @objc private func terminated(_ notice: Notification) {
        let app = notice.userInfo?[NSWorkspace.applicationUserInfoKey] as? NSRunningApplication
        guard app?.bundleIdentifier == Safari.bundleID else { return }
        suspend()
        let monitor = self.monitor
        queue.async {
            monitor.flight.leaveAll()
            let remaining = monitor.flight.hasTabs
            DispatchQueue.main.async { self.hasTabs = remaining }
        }
    }

    @objc private func toggleLogin() {
        if SMAppService.mainApp.status == .requiresApproval {
            SMAppService.openSystemSettingsLoginItems()
            return
        }
        do { try Login.set(SMAppService.mainApp.status != .enabled) }
        catch { update(Display(text: "Check Login Items in System Settings", warning: true)) }
    }

    @objc private func quit() { NSApp.terminate(nil) }

    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        suspend()
        let monitor = self.monitor
        queue.async {
            monitor.flight.leaveAll()
            DispatchQueue.main.async { NSApp.reply(toApplicationShouldTerminate: true) }
        }
        return .terminateLater
    }
}
