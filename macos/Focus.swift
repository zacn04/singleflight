
import AppKit
import SwiftUI

struct FocusView: View {
    let decision: Decision
    let checked: Date
    let guidance: String
    let retry: () -> Void
    let confirm: () -> Void
    let park: () -> Void
    var keepCurrent: (() -> Void)?

    private func elapsed(_ seconds: Int) -> String {
        if seconds < 60 { return "\(seconds)s" }
        if seconds < 3600 { return String(format: "%dm %02ds", seconds / 60, seconds % 60) }
        return String(format: "%dh %02dm", seconds / 3600, seconds / 60 % 60)
    }

    private func row(_ label: String, _ value: String) -> some View {
        HStack {
            Text(label).foregroundStyle(.secondary).frame(width: 138, alignment: .leading)
            Text(value).monospacedDigit().fontWeight(.medium)
        }.accessibilityElement(children: .combine)
    }

    var body: some View {
        let view = decision
        let first = view.sessions?.first
        let count = view.sessions?.count ?? 0
        let title = (first?.name ?? "In use") + (count > 1 ? "  +\(count - 1)" : "")
        TimelineView(.periodic(from: checked, by: 1)) { context in
            let delta = max(0, Int(context.date.timeIntervalSince(checked)))
            let wait = max(0, (view.wait_seconds ?? 0) - delta)
            VStack(alignment: .leading, spacing: 18) {
                Text("singleflight").font(.system(.callout, design: .monospaced)).foregroundStyle(.secondary)
                if view.state == "blocked" {
                    Text("You already have something in flight.")
                        .font(.system(size: 26, weight: .semibold)).fixedSize(horizontal: false, vertical: true)
                        .accessibilityAddTraits(.isHeader)
                    VStack(alignment: .leading, spacing: 7) {
                        row("Active session", title)
                        row("Duration", elapsed((first?.seconds ?? 0) + delta))
                        row("Available slots", "\(view.available ?? 0)/\(view.total ?? 1)")
                        if let remaining = view.focus_seconds { row("Focus remaining", elapsed(max(0, remaining - delta))) }
                    }
                    Divider()
                    VStack(alignment: .leading, spacing: 6) {
                        Text("While you wait").fontWeight(.medium)
                        Text("Predict the result, review the implementation, or write down your next hypothesis.")
                            .foregroundStyle(.secondary).lineSpacing(2).fixedSize(horizontal: false, vertical: true)
                    }
                } else if view.state == "allowed" {
                    Text("Ready for one new session.").font(.title2).fontWeight(.semibold)
                    Text("Repeat the action in the app within \(max(0,20-delta))s. Nothing is replayed.")
                        .fixedSize(horizontal: false, vertical: true)
                } else {
                    Text("This Safari chat is unguarded.").font(.title2).fontWeight(.semibold)
                    Text("Run singleflight doctor in a terminal, then check again. Your chat is still open.")
                        .fixedSize(horizontal: false, vertical: true)
                }
                if view.state != "allowed" {
                    if let keepCurrent {
                        Button("Keep current session", action: keepCurrent).controlSize(.large)
                    }
                    HStack(spacing: 12) {
                        Button("Check again", action: retry)
                        Button("Save idea for later", action: park)
                    }.controlSize(.large)
                }
                if view.ticket != nil {
                    Button(wait > 0 ? "Override in \(elapsed(wait))" : "Override once", action: confirm)
                        .buttonStyle(.plain).disabled(wait > 0)
                }
                Text(guidance)
                    .font(.callout).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
            }
            .padding(.horizontal, 32).padding(.bottom, 30).padding(.top, 6)
            .frame(width: 420, alignment: .leading)
            .tint(.primary)
        }.fixedSize()
    }
}

// A non-closable reminder belongs to the guard. Only its owner can take
// it down after a new decision or a change of foreground application.
@MainActor
final class ReminderPanel: NSPanel {
    static func mask(dismissible: Bool) -> NSWindow.StyleMask {
        var style: NSWindow.StyleMask = [.titled, .nonactivatingPanel]
        if dismissible { style.insert(.closable) }
        return style
    }

    override func performClose(_ sender: Any?) {
        if styleMask.contains(.closable) { super.performClose(sender) }
    }

    override func cancelOperation(_ sender: Any?) {
        if styleMask.contains(.closable) { super.cancelOperation(sender) }
    }

    override func close() {
        if styleMask.contains(.closable) { super.close() }
    }

    func withdraw() {
        orderOut(nil)
        super.close()
    }
}

@MainActor
final class FocusPanel {
    private var panel: ReminderPanel?
    private var displayed: Date?

    func hide() {
        panel?.withdraw()
        panel = nil
        displayed = nil
    }

    func present(_ visit: Visit, retry: @escaping () -> Void,
                 confirm: @escaping () -> Void, park: @escaping () -> Void) {
        present(visit.decision, checked: visit.checked,
                guidance: "Switch back to your active session to continue. Your Safari tab stays open.",
                retry: retry, confirm: confirm, park: park)
    }

    func present(_ decision: Decision, checked: Date, guidance: String, dismissible: Bool = true,
                 keepCurrent: (() -> Void)? = nil, retry: @escaping () -> Void,
                 confirm: @escaping () -> Void, park: @escaping () -> Void) {
        if displayed == checked {
            if !dismissible, panel?.isVisible == false { panel?.orderFrontRegardless() }
            return
        }
        hide()
        let view = NSHostingView(rootView: FocusView(decision: decision, checked: checked, guidance: guidance,
                                                     retry: retry, confirm: confirm, park: park, keepCurrent: keepCurrent))
        let window = ReminderPanel(contentRect: NSRect(origin: .zero, size: view.fittingSize),
            styleMask: ReminderPanel.mask(dismissible: dismissible), backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.isRestorable = false
        window.becomesKeyOnlyIfNeeded = true
        window.hidesOnDeactivate = false
        window.title = "singleflight"
        window.titleVisibility = .hidden
        window.titlebarAppearsTransparent = true
        window.level = .floating
        window.collectionBehavior = [.moveToActiveSpace, .fullScreenAuxiliary, .transient]
        window.contentView = view
        window.center()
        window.orderFrontRegardless()
        panel = window
        displayed = checked
    }

    func parkIdea() {
        let prompt = NSAlert()
        prompt.messageText = "Save an idea for later"
        prompt.informativeText = "Stored as plain text on this Mac. Review with singleflight ideas."
        let input = NSTextField(frame: NSRect(x: 0, y: 0, width: 320, height: 26))
        input.placeholderString = "A question to revisit"
        input.setAccessibilityLabel("Idea")
        prompt.accessoryView = input
        prompt.addButton(withTitle: "Save")
        prompt.addButton(withTitle: "Cancel")
        prompt.window.initialFirstResponder = input
        prompt.window.isRestorable = false
        NSApp.activate(ignoringOtherApps: true)
        while prompt.runModal() == .alertFirstButtonReturn {
            let text = input.stringValue
            if Decision.ask(["op": "park", "idea": text]).state == "ok" { return }
            prompt.informativeText = "Couldn’t save. Check the coordinator and use one line of up to 2,048 bytes."
        }
    }
}
