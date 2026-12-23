import Foundation

enum MacClient: String {
    case openCode = "mac_opencode"
    case claude = "mac_claude"
    case chatGPT = "mac_chatgpt"

    init?(bundleID: String?) {
        switch bundleID {
        case "ai.opencode.desktop", "ai.opencode.desktop.dev", "ai.opencode.desktop.nix": self = .openCode
        case "com.anthropic.claudefordesktop": self = .claude
        case "com.openai.codex", "com.openai.chat": self = .chatGPT
        default: return nil
        }
    }

    var name: String {
        switch self {
        case .openCode: return "OpenCode"
        case .claude: return "Claude"
        case .chatGPT: return "ChatGPT"
        }
    }

    // Only Command shortcuts. No conversion of physical codes into text.
    func newChat(_ code: Int64, shift: Bool) -> Bool {
        if shift { return code == 31 && self != .openCode } // Command-Shift-O
        return code == 45 || (code == 17 && self == .openCode) // Command-N or OpenCode Command-T
    }
}

enum Control {
    case newChat, composer, send

    static func classify(_ ids: [String], client: MacClient) -> Control? {
        for id in ids {
            if id == "new" && client == .openCode { return .newChat }
            if id == "prompt" && client == .openCode { return .composer }
            switch id.lowercased() {
            case "new-chat", "new-chat-button", "new-conversation", "new-thread", "new-thread-button",
                 "new-session", "new-session-button", "session.new", "chat.new", "newchat":
                return .newChat
            case "prompt-textarea", "prompt-input", "chat-input", "message-input", "composer-input",
                 "chat-composer", "prompt-editor", "composer-textarea", "prompt-input-editor":
                return .composer
            case "send-button", "send-message", "send-message-button", "composer-submit-button",
                 "prompt-submit", "prompt.submit", "composer-submit", "submit-prompt":
                return .send
            default: continue
            }
        }
        return nil
    }
}

// AccessKit exposes a selected tab as the on/off state of a radio button.
// Never request a value from a field, a general button or an unknown role.
func tabIsOn(role: String, subrole: String, toggle: () -> NSNumber?) -> Bool {
    guard role == "AXRadioButton", subrole == "AXTabButton" else { return false }
    return toggle() == 1
}

// Give the first identifiable tab the original window's slot. Only infer
// closure when we can enumerate the complete, same tab strip.
final class TabHandles<Element> {
    private var tabs: [(Element, Int)] = []
    private var list: Element?
    private var current = 0
    private var next = 0
    private let equal: (Element, Element) -> Bool

    init(equal: @escaping (Element, Element) -> Bool) { self.equal = equal }

    func select(_ selected: Element?, in group: Element?, all: [Element]?) -> (Int, Set<Int>) {
        guard let selected else { return (current, []) }
        var closed = Set<Int>()
        if let list, let group, equal(group,list), let all, all.contains(where: { equal($0, selected) }) {
            tabs.removeAll { entry in
                if all.contains(where: { equal($0, entry.0) }) { return false }
                closed.insert(entry.1)
                return true
            }
        }
        list = group
        if let entry = tabs.first(where: { equal(selected, $0.0) }) {
            current = entry.1
        } else {
            current = next
            next += 1
            tabs.append((selected, current))
            if tabs.count > 128 { tabs.removeFirst() }
        }
        return (current, closed)
    }
}

// Window and tab numbers are opaque local handles, never AX titles or text.
struct Surface: Hashable {
    let client: MacClient
    let pid: pid_t
    let window: Int
    let tab: Int
}

struct GuardResult {
    let surface: Surface
    let decision: Decision
    let checked: Date
    var request = false
    var permission: String?
    var originalBlocked = false

    var denyNew: Bool {
        decision.state == "blocked" || (decision.state == "allowed" && decision.available == 0)
    }
    var denySend: Bool { request ? originalBlocked : decision.state == "blocked" }
    var needsInput: Bool { denyNew || denySend || permission != nil }

    enum Filter: Equatable { case pass, holdNew, holdSend, use(String) }
    func filter(_ control: Control?, now: Date, consumed: String?) -> Filter {
        if control == .send && denySend { return .holdSend }
        guard control == .newChat else { return .pass }
        if let key = permission, consumed != key, (0..<20).contains(now.timeIntervalSince(checked)) {
            return .use(key)
        }
        return denyNew || permission != nil ? .holdNew : .pass
    }
}

enum GuardAction {
    case observe, newChat, retry, submit, confirm(Date), keepCurrent(Date)
}

// A denial belongs to a running application instance. Hiding its window,
// returning to an allowed tab or bringing a different app forward does not
// unlock the guard. The closures retain NSRunningApplication, not just a
// numeric PID that the OS could assign to a later launch.
struct GuardExitPolicy {
    private struct Hold {
        let client: MacClient
        let isRunning: () -> Bool
    }
    private var holds: [pid_t: Hold] = [:]

    mutating func observe(_ result: GuardResult, isRunning: @escaping () -> Bool) {
        guard result.decision.state == "blocked", isRunning() else { return }
        holds[result.surface.pid] = Hold(client: result.surface.client, isRunning: isRunning)
    }

    mutating func prune(access: Bool, inactive: Set<MacClient> = []) {
        holds = holds.filter { access && !inactive.contains($0.value.client) && $0.value.isRunning() }
    }

    var clients: Set<MacClient> { Set(holds.values.map(\.client)) }
    var canStop: Bool { holds.isEmpty }
    func canQuit(systemExit: Bool) -> Bool { systemExit || canStop }
    var explanation: String? {
        guard !canStop else { return nil }
        let names = clients.map(\.name).sorted().joined(separator: ", ")
        return "Quit \(names) before pausing or quitting the guard."
    }
}

private func randomKey() -> String {
    UUID().uuidString.replacingOccurrences(of: "-", with: "").lowercased()
}

// Confined to the observer's serial queue. A blocked creation is separate
// from the selected surface so the user can keep working in the original.
final class WindowPolicy {
    private struct Record {
        let key: String
        var result: GuardResult
        var seen: Date
        var tried = false
        var lastPoll = Date.distantPast
    }
    private var records: [Surface: Record] = [:]
    private var attempt: Record?
    private let ask: ([String:String]) -> Decision

    init(ask: @escaping ([String:String]) -> Decision = Decision.ask) {
        self.ask = ask
    }

    private func send(_ target: Surface, _ key: String, _ op: String, ticket: String? = nil) -> Decision {
        var m = ["op":op, "key":key, "app":target.client.rawValue]
        m["ticket"] = ticket
        return ask(m)
    }

    private func leave(_ record: Record) {
        _ = send(record.result.surface, record.key, "leave")
    }

    func expired(now: Date, closed: (Surface) -> Bool) {
        for (target, r) in records {
            let lifetime = TimeInterval(r.result.decision.idle_seconds ?? 1800)
            if closed(target) || !(0..<lifetime).contains(now.timeIntervalSince(r.seen)) {
                leave(r)
                records[target] = nil
            }
        }
        if let r = attempt, closed(r.result.surface) ||
            !(0..<(r.result.permission == nil ? TimeInterval(r.result.decision.idle_seconds ?? 1800) : 20))
                .contains(now.timeIntervalSince(r.seen)) {
            leave(r)
            attempt = nil
        }
    }

    func reset() {
        expired(now: Date()) { _ in true }
    }

    func used(_ key: String, now: Date) {
        if attempt?.result.permission == key {
            attempt?.tried = true
            attempt?.seen = now
        }
    }

    func visit(_ target: Surface, _ action: GuardAction, now: Date = Date()) -> GuardResult {
        var promoted: Record?
        if let r = attempt, r.result.surface != target {
            if r.tried && r.result.surface.pid == target.pid && records[target] == nil &&
                now.timeIntervalSince(r.seen) <= 20 {
                promoted = r
            } else { leave(r) }
            attempt = nil
        }
        var creating = false
        var retry = false
        var confirm: Date?
        switch action {
        case .observe: break
        case .newChat: creating = true; retry = true
        case .submit: retry = true
        case .retry: creating = attempt != nil; retry = true
        case .confirm(let when): creating = attempt != nil; retry = true; confirm = when
        case .keepCurrent(let when):
            // Only cancel a creation that was stopped before it reached
            // the app. Never dismiss a blocked window or a selected tab.
            if let r = attempt, r.result.checked == when, r.result.decision.state == "blocked",
               records[target]?.result.decision.state == "allowed" {
                leave(r)
                attempt = nil
            }
        }

        if case .submit = action, let r = attempt {
            leave(r)
            attempt = nil
        }
        if !retry, let r = attempt, !r.tried {
            records[target]?.seen = now
            if r.result.permission != nil || (0..<3).contains(now.timeIntervalSince(r.lastPoll)) { return r.result }
            attempt?.lastPoll = now
            if unchanged(r) { return r.result }
            // A timer must not turn a previously blocked shortcut into a
            // reservation. Drop its ticket and let the user try again.
            leave(r)
            attempt = nil
        }

        let old = creating ? attempt : records[target]
        let prior = old?.result.decision
        if !retry, !creating, let old {
            let age = now.timeIntervalSince(old.lastPoll)
            records[target]?.seen = now
            if (0..<3).contains(age) || prior?.state == "released" { return old.result }
            records[target]?.lastPoll = now
            if prior?.state == "blocked" && unchanged(old) {
                return old.result
            }
        }
        let key = old?.key ?? promoted?.key ?? randomKey()
        let ticket = confirm != nil && confirm == old?.result.checked ? prior?.ticket : nil
        let op = creating ? "create" : !retry && (prior?.state == "allowed" || promoted != nil) ? "renew" : "acquire"
        let reply = send(target, key, op, ticket: ticket)
        var result = GuardResult(surface: target, decision: reply, checked: now, request: creating)
        if creating {
            result.originalBlocked = records[target]?.result.decision.state == "blocked"
            if reply.state == "allowed" { result.permission = key }
            attempt = ["allowed","blocked"].contains(reply.state)
                ? Record(key: key, result: result, seen: now, lastPoll: now) : nil
        } else {
            records[target] = Record(key: key, result: result, seen: now, lastPoll: now)
        }
        return result
    }

    private func unchanged(_ record: Record) -> Bool {
        let status = send(record.result.surface, record.key, "inspect")
        let prior = record.result.decision
        return status.state == "ready" && status.available == 0 &&
            status.sessions?.map(\.id) == prior.sessions?.map(\.id) &&
            (status.focus_seconds == nil) == (prior.focus_seconds == nil)
    }
}
