import AppKit
import SwiftUI

@main
struct DesktopTests {
    @MainActor static func main() {
        guard ProcessInfo.processInfo.environment["SF_DESKTOP_FIXTURE"] == "1" else { exit(2) }
        if CommandLine.arguments.contains("--browser") {
            for browser in Chromium.allCases {
                let result = Connection.prepare(browser)
                precondition(result.notice.isEmpty && !result.folder.isEmpty, result.notice)
                precondition(Connection.prepare(browser).folder == result.folder)
                print(result.folder)
            }
            return
        }
        precondition(Connection.prepare(.chrome).folder.isEmpty)
        let snapshot = Snapshot.request("refresh")
        guard let session = snapshot.status?.sessions.first, session.name == "Claude Code" else { exit(2) }
        precondition(snapshot.ideas?.isEmpty == true)
        precondition(!Snapshot.request("shell", "unreachable").applied)
        precondition(!Snapshot.request("focus", "invalid").applied)
        precondition(Snapshot.request("focus", "25m").status?.focus_seconds ?? 0 > 1400)
        precondition(Snapshot.request("focus", "off").status?.focus_seconds == nil)
        precondition(Snapshot.request("activity").activity?.analytics_enabled == false)
        precondition(Snapshot.request("activity-on").activity?.activity_enabled == true)
        precondition(!Snapshot.request("park", "not\0a line").applied)
        let created = Snapshot.request("park", "Think about the invariant")
        guard let idea = created.ideas?.first, created.applied else { exit(3) }
        let history = Snapshot.request("activity")
        precondition(history.ideas == nil && history.status == nil)
        precondition(history.activity?.total.parked == 1)
        precondition(history.activity?.actions?.first?.action == "park")
        precondition(history.activity?.actions?.first?.active == session.name)
        let summary = Snapshot.request("activity-summary").activity
        precondition(summary?.analytics_enabled == true && summary?.activity_enabled == false)
        precondition(Snapshot.request("activity-off").activity?.actions?.count == 1)
        precondition(Snapshot.request("activity-clear").activity?.hasHistory == false)
        precondition(Snapshot.request("refresh").ideas?.first?.id == idea.id)
        precondition(Snapshot.request("done", idea.id).ideas?.first?.done == true)
        precondition(Snapshot.request("reopen", idea.id).ideas?.first?.done == false)
        precondition(Snapshot.request("delete", idea.id).ideas?.isEmpty == true)
        precondition(!Snapshot.request("release", "unknown").applied)
        precondition(Snapshot.request("release", session.id).status?.sessions.isEmpty == true)

        let desk = Desk()
        desk.draft = "An unsaved idea"
        desk.save()
        desk.draft = "New input while the first save is running"
        let until = Date().addingTimeInterval(5)
        while desk.busy && Date() < until {
            RunLoop.main.run(until: Date().addingTimeInterval(0.02))
        }
        precondition(!desk.busy && desk.snapshot.ideas?.first?.text == "An unsaved idea")
        precondition(desk.draft == "New input while the first save is running")
        desk.draft = "first line\nsecond line"
        desk.save()
        precondition(!desk.notice.isEmpty && !desk.busy && desk.hasDraft)
        print("ok · desktop focus, release, ideas, Activity settings, clearing, stale actions and unsaved input")
        if CommandLine.arguments.contains("--preview") { render() }
    }

    @MainActor static func render() {
        let app = NSApplication.shared
        app.setActivationPolicy(.prohibited)
        let active = DeskSession(id: "a", name: "Claude Code", browser: false, seconds: 1453, override: nil)
        let browser = DeskSession(id: "b", name: "ChatGPT", browser: true, seconds: 106, override: true)
        let native = DeskSession(id: "c", name: "OpenCode for Mac", browser: false, seconds: 214, override: nil, desktop: true)
        let ideas = [
            DeskIdea(id: "a", text: "Write a failing test for the retry logic", done: true),
            DeskIdea(id: "b", text: "Check how the cache handles a cold start", done: false),
            DeskIdea(id: "c", text: "Investigate reward variance", done: false)
        ]
        for scheme in [ColorScheme.light, .dark] {
            renderView(SetupSheet(section: .browsers), "browsers", scheme)
            renderView(SetupSheet(section: .apps), "apps", scheme)
            let totals = DeskActivity.Total(attempted_switches: 3, overrides: 1, parked: 1, started: 5,
                                            ended: 4, peak_concurrent: 2, session_ms: 4432000, focus_ms: 1500000)
            let events = [
                DeskActivity.Entry(at: 1766141340000, action: "park", target: "", active: "Claude Code", concurrent: 1),
                DeskActivity.Entry(at: 1766141280000, action: "launch", target: "OpenCode", active: "Claude Code", concurrent: 1),
                DeskActivity.Entry(at: 1766141160000, action: "chat", target: "ChatGPT", active: "Claude Code", concurrent: 1),
                DeskActivity.Entry(at: 1766140940000, action: "start", target: "Claude Code", active: "", concurrent: 1)
            ]
            let activity = DeskActivity(analytics_enabled: true, activity_enabled: true, total: totals, actions: events)
            renderView(ActivitySheet(report: activity), "activity", scheme)
            let zero = DeskActivity.Total(attempted_switches: 0, overrides: 0, parked: 0, started: 0, ended: 0,
                                          peak_concurrent: 0, session_ms: 0, focus_ms: 0)
            let off = DeskActivity(analytics_enabled: false, activity_enabled: false, total: zero, actions: nil)
            renderView(ActivitySheet(report: off), "activity-off", scheme)
            for variant in ["active", "empty", "narrow", "offline", "native"] {
                let sessions = variant == "empty" ? [] : variant == "narrow" ? [active, browser] : variant == "native" ? [native] : [active]
                let status = DeskStatus(state: "ready", sessions: sessions, total: 1, available: sessions.isEmpty ? 1 : 0,
                                        focus_seconds: variant == "narrow" ? 1012 : nil)
                var fixture = Snapshot(status: status, ideas: sessions.isEmpty ? [] : ideas)
                if variant == "offline" { fixture = Snapshot(notice: "Session status unavailable. Run singleflight doctor in Terminal.") }
                let model = Desk(fixture)
                if variant == "offline" { model.draft = "Check the results from yesterday" }
                let rect = NSRect(x: 0, y: 0, width: ["narrow","native"].contains(variant) ? 454 : 534, height: variant == "narrow" ? 410 : 556)
                renderView(DeskWindow(desk: model), variant, scheme, rect: rect)
            }
        }
        print("ok · desktop previews rendered using synthetic data only")
    }

    @MainActor static func renderView<V: View>(_ view: V, _ variant: String, _ scheme: ColorScheme, rect: NSRect? = nil) {
        let host = NSHostingView(rootView: view.environment(\.colorScheme, scheme).background(Color(nsColor: .windowBackgroundColor)))
        let rect = rect ?? NSRect(origin: .zero, size: host.fittingSize)
        let panel = NSPanel(contentRect: rect, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
        panel.appearance = NSAppearance(named: scheme == .light ? .aqua : .darkAqua)
        panel.contentView = host
        host.frame = rect
        host.layoutSubtreeIfNeeded()
        guard let bitmap = host.bitmapImageRepForCachingDisplay(in: rect) else { exit(4) }
        host.cacheDisplay(in: rect, to: bitmap)
        let out = URL(fileURLWithPath: "test-results/desk-\(variant)-\(scheme).png")
        try! bitmap.representation(using: .png, properties: [:])!.write(to: out)
    }
}
