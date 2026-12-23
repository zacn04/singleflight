import SwiftUI

// The same folded plane that marks the browser intervention.
struct Plane: Shape {
    func path(in rect: CGRect) -> Path {
        var path = Path()
        path.move(to: CGPoint(x: 0, y: rect.height * 0.39))
        for (x, y) in [(1.0, 0.0), (0.64, 1.0), (0.44, 0.58), (0.82, 0.19), (0.35, 0.50)] {
            path.addLine(to: CGPoint(x: rect.width * x, y: rect.height * y))
        }
        path.closeSubpath()
        return path
    }
}

private struct FlightLine: View {
    var body: some View {
        ZStack(alignment: .topTrailing) {
            Path { path in
                path.move(to: CGPoint(x: 2, y: 49))
                path.addCurve(to: CGPoint(x: 88, y: 28), control1: CGPoint(x: 38, y: 22), control2: CGPoint(x: 80, y: 78))
                path.addCurve(to: CGPoint(x: 66, y: 39), control1: CGPoint(x: 94, y: 0), control2: CGPoint(x: 54, y: 15))
                path.addCurve(to: CGPoint(x: 147, y: 28), control1: CGPoint(x: 76, y: 66), control2: CGPoint(x: 122, y: 48))
            }
            .stroke(style: StrokeStyle(lineWidth: 1.35, lineCap: .round, dash: [3, 5]))
            .opacity(0.58)
            Plane().frame(width: 31, height: 31)
        }
        .frame(width: 180, height: 68)
        .accessibilityHidden(true)
        .allowsHitTesting(false)
    }
}

private enum Confirmation: Identifiable {
    case release(DeskSession)
    case delete(DeskIdea)
    var id: String {
        switch self {
        case .release(let session): return "session-" + session.id
        case .delete(let idea): return "idea-" + idea.id
        }
    }
}

struct DeskWindow: View {
    @ObservedObject var desk: Desk
    @Environment(\.colorScheme) private var scheme
    @State private var completed = false
    @State private var confirmation: Confirmation?
    @State private var setup: SetupSection?
    @State private var activity = false
    @FocusState private var writing: Bool

    private var night: Bool { scheme == .dark }
    private var paper: Color { Color(white: night ? 0.092 : 0.985) }
    private var ink: Color { Color(white: night ? 0.96 : 0.095) }
    private var quiet: Color { Color(white: night ? 0.72 : 0.36) }
    private var line: Color { Color(white: night ? 0.255 : 0.855) }
    private var soft: Color { Color(white: night ? 0.165 : 0.935) }
    private var status: DeskStatus? { desk.snapshot.status }
    private var ideas: [DeskIdea] { desk.snapshot.ideas ?? [] }
    private var running: Bool { status?.state == "ready" }
    private var focused: Bool { (status?.focus_seconds ?? 0) > 0 }

    var body: some View {
        VStack(spacing: 0) {
            HStack(spacing: 8) {
                Plane().frame(width: 21, height: 21).accessibilityHidden(true)
                Text("singleflight")
                    .font(.system(size: 17, weight: .semibold, design: .monospaced)).tracking(-0.75)
                Spacer()
                Button("Activity") { activity = true }
                    .buttonStyle(.plain).font(.system(size: 13, weight: .medium))
                    .padding(.horizontal, 6).help("Review local activity and privacy settings")
                focusMenu
            }
            .padding(.horizontal, 28)
            .padding(.top, 20).padding(.bottom, 18)

            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    overview
                    if !desk.notice.isEmpty {
                        Text(desk.notice).font(.callout).foregroundColor(quiet).padding(.top, 12)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    ideasView
                }
                .padding(.horizontal, 28).padding(.bottom, 16)
            }
            HStack(spacing: 6) {
                Image(systemName: "lock").accessibilityHidden(true)
                Text("Local to this Mac")
                Spacer()
                Button { setup = .browsers } label: {
                    Label("Browser extensions", systemImage: "puzzlepiece.extension")
                }.help("Connect Chrome, Chromium or Safari")
                Divider().frame(height: 12).padding(.horizontal, 4)
                Button { setup = .apps } label: {
                    Text("Mac apps")
                }.help("Set up the optional desktop guard")
                Button { desk.refresh() } label: {
                    Image(systemName: "arrow.clockwise").frame(width: 26, height: 26)
                }
                .buttonStyle(.plain).help("Refresh (⌘R)").keyboardShortcut("r")
                .accessibilityLabel("Refresh sessions and ideas")
            }
            .buttonStyle(.plain).font(.system(size: 12)).foregroundColor(quiet)
            .padding(.horizontal, 28).padding(.vertical, 10)
        }
        .foregroundColor(ink)
        .background(paper.ignoresSafeArea())
        .tint(ink)
        .frame(minWidth: 454, idealWidth: 534, minHeight: 410, idealHeight: 616)
        .sheet(item: $setup, onDismiss: { desk.refresh() }) { page in
            SetupSheet(section: page)
        }
        .sheet(isPresented: $activity, onDismiss: { desk.refresh() }) {
            ActivitySheet()
        }
        .alert(item: $confirmation) { item in
            switch item {
            case .release(let session):
                return Alert(title: Text("Release \(session.name)?"),
                             message: Text("This stops counting the session. Your work stays open."),
                             primaryButton: .default(Text("Release slot")) { desk.change("release", session.id) },
                             secondaryButton: .cancel())
            case .delete(let idea):
                return Alert(title: Text("Delete this idea?"), message: Text(verbatim: idea.text),
                             primaryButton: .destructive(Text("Delete")) { desk.change("delete", idea.id) },
                             secondaryButton: .cancel())
            }
        }
        .onReceive(NotificationCenter.default.publisher(for: .composeIdea)) { _ in writing = true }
    }

    private var focusMenu: some View {
        Menu {
            if focused {
                Button("End focus mode") { desk.change("focus", "off") }
            } else {
                Text("One slot, no overrides")
                Button("25 minutes") { desk.change("focus", "25m") }
                Button("1 hour") { desk.change("focus", "60m") }
                Button("90 minutes") { desk.change("focus", "90m") }
            }
        } label: {
            HStack(spacing: 7) {
                Image(systemName: "timer")
                if let seconds = status?.focus_seconds, seconds > 0 {
                    Text("Focus · \(Int(ceil(Double(seconds) / 60))) min left")
                } else {
                    Text("Focus mode")
                }
                Image(systemName: "chevron.down").font(.system(size: 10, weight: .semibold))
            }
            .font(.system(size: 13, weight: .medium))
        }
        .menuStyle(.borderlessButton).menuIndicator(.hidden).fixedSize()
        .padding(.horizontal, 12).frame(height: 32).background(soft, in: Capsule())
        .disabled(!running || desk.busy)
        .help("Focus mode limits new admissions to one and pauses overrides.")
    }

    private var overview: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 7) {
                Circle().fill(paper).frame(width: 7, height: 7)
                Text(slotLabel).font(.system(size: 13, weight: .medium))
            }
            .padding(.bottom, 26)
            if let state = status, !state.sessions.isEmpty {
                ForEach(state.sessions) { item in
                    if item.id != state.sessions.first?.id {
                        Rectangle().fill(paper.opacity(0.20)).frame(height: 1).padding(.vertical, 17)
                    }
                    Text(item.name)
                        .font(.system(size: 31, weight: .semibold)).tracking(-0.95)
                        .lineLimit(1).minimumScaleFactor(0.78)
                    HStack(spacing: 7) {
                        Image(systemName: item.desktop == true ? "macwindow" : item.browser ? "globe" : "terminal").accessibilityHidden(true)
                        Text(item.desktop == true ? "Desktop" : item.browser ? "Browser" : "Terminal")
                        Text("·")
                        TimelineView(.periodic(from: .now, by: 1)) { tick in
                            Text(elapsed(item.seconds + max(0, Int(tick.date.timeIntervalSince(desk.checked)))))
                                .monospacedDigit()
                        }
                        if item.override == true { Text("· Override") }
                        Spacer(minLength: 3)
                        Button("Release…") { confirmation = .release(item) }
                            .buttonStyle(.plain).foregroundColor(paper)
                            .accessibilityLabel("Release \(item.name) slot")
                            .disabled(desk.busy)
                    }
                    .foregroundColor(paper.opacity(0.83)).font(.system(size: 13))
                    .padding(.top, 6)
                }
            } else {
                Text(status == nil ? (desk.notice.isEmpty ? "Checking sessions" : "Status unavailable") : running ? "Nothing in flight" : "Limits paused")
                    .font(.system(size: 29, weight: .semibold)).tracking(-0.9)
                Text(status == nil ? "Refresh to check the coordinator." : running
                     ? "Start an agent or open a connected chat." : "Run singleflight enable to resume.")
                    .foregroundColor(paper.opacity(0.83)).font(.system(size: 13)).padding(.top, 6)
            }
        }
        .foregroundColor(paper)
        .padding(.horizontal, 23).padding(.vertical, 22)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(ink, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
        .overlay(alignment: .topTrailing) {
            FlightLine().foregroundColor(paper).padding(.trailing, 22).padding(.top, 18)
        }
    }

    private var slotLabel: String {
        guard let s = status else { return "Local coordinator" }
        guard running else { return "Disabled" }
        let count = s.sessions.count
        if count > s.total { return "\(count) active · \(count - s.total) over limit" }
        if s.total == 1 { return count == 0 ? "1 slot available" : "1 session in flight" }
        return "\(count) active · \(s.available) available"
    }

    private var ideasView: some View {
        let pending = ideas.filter { !$0.done }
        let finished = ideas.filter { $0.done }
        return LazyVStack(alignment: .leading, spacing: 0) {
            Text("Parked ideas").font(.system(size: 20, weight: .semibold)).tracking(-0.55)
                .padding(.top, 28).padding(.bottom, 14)
            HStack(spacing: 10) {
                TextField("New idea", text: $desk.draft, prompt: Text("Save a thought for later").foregroundColor(quiet))
                    .font(.system(size: 15)).textFieldStyle(.plain)
                    .disableAutocorrection(true)
                    .focused($writing).onSubmit { desk.save() }
                    .accessibilityLabel("New idea")
                    .help("New idea (⌘N). Press Return to save.")
                Button { desk.save() } label: {
                    HStack(spacing: 5) {
                        Text("Save")
                        Image(systemName: "return").font(.system(size: 11, weight: .medium))
                    }
                    .padding(.horizontal, 11).frame(height: 30)
                    .foregroundColor(desk.hasDraft ? paper : quiet)
                    .background(desk.hasDraft ? ink : soft, in: RoundedRectangle(cornerRadius: 7))
                }
                .buttonStyle(.plain).accessibilityLabel("Save idea")
                .disabled(!desk.hasDraft || desk.busy)
            }
            .padding(.leading, 14).padding(.trailing, 8).frame(height: 48)
            .background(paper, in: RoundedRectangle(cornerRadius: 11))
            .overlay(RoundedRectangle(cornerRadius: 11).stroke(writing ? ink : line, lineWidth: writing ? 1.5 : 1))
            .padding(.bottom, 9)
            if pending.isEmpty && desk.snapshot.ideas != nil {
                Text(finished.isEmpty ? "Save an idea here without starting another session." : "No open ideas.")
                    .foregroundColor(quiet).font(.system(size: 13)).padding(.vertical, 13)
            }
            ForEach(pending.reversed()) { item in row(item) }
            if !finished.isEmpty {
                Button { completed.toggle() } label: {
                    HStack(spacing: 6) {
                        Image(systemName: completed ? "chevron.down" : "chevron.right")
                            .font(.system(size: 10, weight: .semibold)).frame(width: 14)
                        Text("Completed (\(finished.count))")
                    }
                    .font(.system(size: 13, weight: .medium)).foregroundColor(quiet)
                    .padding(.vertical, 14)
                }
                .buttonStyle(.plain)
                .accessibilityValue(completed ? "Expanded" : "Collapsed")
                if completed { ForEach(finished.reversed()) { item in row(item) } }
            }
        }
    }

    private func row(_ item: DeskIdea) -> some View {
        VStack(spacing: 0) {
            HStack(alignment: .top, spacing: 8) {
                Button { desk.change(item.done ? "reopen" : "done", item.id) } label: {
                    Image(systemName: item.done ? "checkmark.circle.fill" : "circle")
                        .font(.system(size: 17)).frame(width: 23, height: 24)
                }
                .buttonStyle(.plain).foregroundColor(quiet)
                .accessibilityLabel(item.done ? "Reopen \(item.text)" : "Complete \(item.text)")
                .help(item.done ? "Reopen idea" : "Complete idea")
                Text(verbatim: item.text).font(.system(size: 15)).strikethrough(item.done)
                    .foregroundColor(item.done ? quiet : ink)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(maxWidth: .infinity, minHeight: 24, alignment: .leading).textSelection(.enabled)
                Button { confirmation = .delete(item) } label: {
                    Image(systemName: "trash").frame(width: 26, height: 24)
                }
                .buttonStyle(.plain).foregroundColor(quiet)
                .accessibilityLabel("Delete \(item.text)").help("Delete idea")
            }
            .disabled(desk.busy).padding(.vertical, 11)
            Rectangle().fill(line).frame(height: 0.7)
        }
    }
}

extension Notification.Name {
    static let composeIdea = Self("singleflight.composeIdea")
}
