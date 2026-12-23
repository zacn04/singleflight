import AppKit
import SwiftUI

@main
struct DesktopTests {
    @MainActor static func main() {
        let snapshot = Snapshot.request("refresh")
        guard ProcessInfo.processInfo.environment["SF_DESKTOP_FIXTURE"] == "1",
              let session = snapshot.status?.sessions.first, session.name == "Claude Code" else { exit(2) }
        precondition(snapshot.ideas?.isEmpty == true)
        precondition(!Snapshot.request("shell", "unreachable").applied)
        precondition(!Snapshot.request("focus", "invalid").applied)
        precondition(Snapshot.request("focus", "25m").status?.focus_seconds ?? 0 > 1400)
        precondition(Snapshot.request("focus", "off").status?.focus_seconds == nil)
        precondition(!Snapshot.request("park", "not\0a line").applied)
        let created = Snapshot.request("park", "Think about the invariant")
        guard let idea = created.ideas?.first, created.applied else { exit(3) }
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
        print("ok · desktop focus, release, ideas, stale actions and unsaved input")
        if CommandLine.arguments.contains("--preview") { render() }
    }

    @MainActor static func render() {
        let app = NSApplication.shared
        app.setActivationPolicy(.prohibited)
        let active = DeskSession(id: "a", name: "Claude Code", browser: false, seconds: 1453, override: nil)
        let browser = DeskSession(id: "b", name: "ChatGPT", browser: true, seconds: 106, override: true)
        let ideas = [
            DeskIdea(id: "a", text: "Write a failing test for the retry logic", done: true),
            DeskIdea(id: "b", text: "Check how the cache handles a cold start", done: false),
            DeskIdea(id: "c", text: "Investigate reward variance", done: false)
        ]
        for scheme in [ColorScheme.light, .dark] {
            for variant in ["active", "empty", "narrow", "offline"] {
                let sessions = variant == "empty" ? [] : variant == "narrow" ? [active, browser] : [active]
                let status = DeskStatus(state: "ready", sessions: sessions, total: 1, available: sessions.isEmpty ? 1 : 0,
                                        focus_seconds: variant == "narrow" ? 1012 : nil)
                var fixture = Snapshot(status: status, ideas: sessions.isEmpty ? [] : ideas)
                if variant == "offline" { fixture = Snapshot(notice: "Session status unavailable. Run singleflight doctor in Terminal.") }
                let model = Desk(fixture)
                if variant == "offline" { model.draft = "Check the results from yesterday" }
                let rect = NSRect(x: 0, y: 0, width: variant == "narrow" ? 454 : 534, height: variant == "narrow" ? 410 : 556)
                let host = NSHostingView(rootView: DeskWindow(desk: model).environment(\.colorScheme, scheme))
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
        print("ok · desktop previews rendered using synthetic data only")
    }
}
