import AppKit
import SwiftUI

struct DeskActivity: Decodable {
    struct Total: Decodable {
        let attempted_switches, overrides, parked, started, ended, peak_concurrent: Int
        let session_ms, focus_ms: Int
    }
    struct Entry: Decodable {
        let at: Int64
        let action, target, active: String
        let concurrent: Int

        var date: Date { Date(timeIntervalSince1970: Double(at) / 1000) }
        var label: String {
            switch action {
            case "launch": return "Tried to launch \(target)"
            case "chat": return "Tried another chat in \(target)"
            case "window": return "Tried a window or tab in \(target)"
            case "new_chat": return "Tried a new chat in \(target)"
            case "park": return "Saved an idea"
            case "start": return "\(target) counted"
            case "end": return "\(target) ended"
            case "override": return "Override used for \(target)"
            default: return "Session activity"
            }
        }
        var symbol: String {
            switch action {
            case "park": return "bookmark"
            case "start": return "play"
            case "end": return "stop"
            case "override": return "lock.open"
            default: return "arrow.triangle.swap"
            }
        }
    }

    let analytics_enabled, activity_enabled: Bool
    let total: Total
    let actions: [Entry]?

    var hasHistory: Bool {
        total.started + total.ended + total.attempted_switches + total.overrides + total.parked > 0
            || total.focus_ms > 0 || actions?.isEmpty == false
    }
    var mode: String { activity_enabled ? "On" : analytics_enabled ? "Summaries only" : "Off" }
}

// A sheet has its own response. A slow analytics read cannot replace a
// freshly saved idea or the user's draft in the main window.
struct ActivitySheet: View {
    @Environment(\.dismiss) private var dismiss
    @State var report: DeskActivity?
    @State private var busy = false
    @State private var notice = ""
    @State private var clearing = false

    var body: some View {
        VStack(alignment: .leading, spacing: 17) {
            HStack(spacing: 10) {
                Text("Activity").font(.system(size: 22, weight: .semibold)).tracking(-0.55)
                    .accessibilityAddTraits(.isHeader)
                if let report {
                    Text(report.mode).font(.callout).foregroundStyle(.secondary)
                }
                Spacer()
                Button { request() } label: {
                    Image(systemName: "arrow.clockwise").frame(width: 24, height: 24)
                }.buttonStyle(.plain).accessibilityLabel("Refresh activity").disabled(busy)
                Button("Done") { dismiss() }.buttonStyle(SetupButton(primary: false)).keyboardShortcut(.cancelAction).disabled(busy)
            }
            Divider()
            if let report {
                if report.hasHistory || report.analytics_enabled {
                    summary(report.total)
                }
                if let events = report.actions, !events.isEmpty {
                    eventsView(events)
                } else if report.activity_enabled {
                    Text("Recent actions will appear here as you use connected apps.")
                        .foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                }
                if report.hasHistory || report.analytics_enabled { Divider() }
                privacy(report)
            } else if busy {
                Text("Reading local history…").foregroundStyle(.secondary)
            }
            if !notice.isEmpty {
                Text(notice).font(.callout).fixedSize(horizontal: false, vertical: true)
            }
        }
        .padding(26).frame(width: 452, alignment: .leading)
        .tint(.primary)
        .interactiveDismissDisabled(busy)
        .onAppear { if report == nil { request() } }
        .onReceive(NotificationCenter.default.publisher(for: NSApplication.didBecomeActiveNotification)) { _ in
            if !clearing { request() }
        }
        .alert("Clear all local history?", isPresented: $clearing) {
            Button("Cancel", role: .cancel) {}
            Button("Clear history", role: .destructive) { request("activity-clear") }
        } message: {
            Text("This erases activity and summary counts. Your sessions, ideas and privacy settings stay as they are.")
        }
    }

    private func metric(_ label: String, _ n: Int) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text("\(n)").font(.system(size: 24, weight: .medium)).monospacedDigit()
            Text(label).font(.callout).foregroundStyle(.secondary)
        }.frame(maxWidth: .infinity, alignment: .leading).accessibilityElement(children: .combine)
    }

    private func summary(_ totals: DeskActivity.Total) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("All saved history").font(.headline)
            HStack(spacing: 12) {
                metric("Switch attempts", totals.attempted_switches)
                metric("Overrides", totals.overrides)
                metric("Ideas saved", totals.parked)
            }
            Text("Peak \(totals.peak_concurrent)   ·   Sessions \(elapsed(totals.session_ms / 1000))   ·   Focus \(elapsed(totals.focus_ms / 1000))")
                .monospacedDigit().font(.callout).foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
        }
    }

    private func eventsView(_ events: [DeskActivity.Entry]) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                Text("Recent actions").font(.headline)
                Spacer()
                Text("\(events.count) shown").font(.callout).foregroundStyle(.secondary)
            }
            ScrollView {
                VStack(spacing: 0) {
                    ForEach(events.indices, id: \.self) { index in
                        let entry = events[index]
                        Divider()
                        HStack(alignment: .firstTextBaseline, spacing: 9) {
                            Image(systemName: entry.symbol).frame(width: 16).accessibilityHidden(true)
                            VStack(alignment: .leading, spacing: 3) {
                                Text(entry.label).fixedSize(horizontal: false, vertical: true)
                                if !entry.active.isEmpty {
                                    Text("During \(entry.active)").font(.callout).foregroundStyle(.secondary)
                                }
                            }
                            Spacer(minLength: 0)
                            Text(entry.date, format: Calendar.current.isDateInToday(entry.date)
                                 ? .dateTime.hour().minute() : .dateTime.month().day().hour().minute())
                                .monospacedDigit().font(.callout).foregroundStyle(.secondary).fixedSize()
                        }
                        .padding(.vertical, 9).padding(.trailing, 8)
                        .accessibilityElement(children: .combine)
                    }
                }
            }.frame(height: min(159, CGFloat(events.count * 54)))
        }
    }

    private func privacy(_ report: DeskActivity) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Label("Only on this Mac", systemImage: "lock").font(.headline)
            Text(report.activity_enabled
                 ? "Activity saves times, counts, app names and actions for connected sessions. Turning it off keeps saved history."
                 : "Summaries save times and counts. Activity adds which AI app you tried to open, what was in flight and when you saved an idea.")
                .fixedSize(horizontal: false, vertical: true).lineSpacing(2)
            Text("No messages, titles, URLs, keystrokes or idea text in history.")
                .font(.callout).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
            HStack(spacing: 10) {
                if !report.activity_enabled {
                    Button("Enable Activity") { request("activity-on") }.buttonStyle(SetupButton())
                }
                if report.activity_enabled || !report.analytics_enabled {
                    Button("Summaries only") { request("activity-summary") }
                }
                if report.analytics_enabled { Button("Turn off") { request("activity-off") } }
                Spacer(minLength: 0)
                if report.hasHistory { Button("Clear history…") { clearing = true }.buttonStyle(.plain) }
            }
            .buttonStyle(SetupButton(primary: false)).padding(.top, 3).disabled(busy)
        }
    }

    private func request(_ operation: String = "activity") {
        guard !busy else { return }
        busy = true
        DispatchQueue.global(qos: .userInitiated).async {
            let next = Snapshot.request(operation)
            DispatchQueue.main.async {
                report = next.activity
                notice = next.notice
                busy = false
            }
        }
    }
}
