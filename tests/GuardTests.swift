import Foundation

// Compiled without AppKit, AX APIs or a real event tap. Exercise the same
// filter, ownership policy and linked Go coordinator with synthetic surfaces.
@main
struct GuardTests {
    static let first = Surface(client:.openCode, pid:200, window:1, tab:0)
    static let second = Surface(client:.openCode, pid:200, window:1, tab:1)
    static let third = Surface(client:.openCode, pid:200, window:2, tab:0)
    static let other = Surface(client:.chatGPT, pid:201, window:3, tab:0)
    static let claude = Surface(client:.claude, pid:202, window:4, tab:0)

    static func status() -> Decision { Decision.ask(["op":"status"]) }

    static func inputs() {
        precondition(MacClient(bundleID: "ai.opencode.desktop") == .openCode)
        precondition(MacClient(bundleID: "com.anthropic.claudefordesktop") == .claude)
        precondition(MacClient(bundleID: "com.openai.chat") == .chatGPT)
        precondition(MacClient(bundleID: "com.openai.codex") == .chatGPT)
        for unrelated in [nil, "com.apple.Terminal", "com.google.Chrome", "com.openai.chat.more", "ai.opencode"] {
            precondition(MacClient(bundleID: unrelated) == nil)
        }
        precondition(MacClient.openCode.newChat(17, shift:false))
        precondition(!MacClient.claude.newChat(17, shift:false))
        precondition(!MacClient.openCode.newChat(17, shift:true))
        precondition(MacClient.claude.newChat(45, shift:false))
        precondition(MacClient.chatGPT.newChat(31, shift:true))
        precondition(!MacClient.chatGPT.newChat(31, shift:false))
        precondition(Control.classify(["new"], client:.openCode) == .newChat)
        precondition(Control.classify(["prompt"], client:.openCode) == .composer)
        precondition(!tabIsOn(role:"AXTextField", subrole:"AXTabButton") { fatalError("read text") })
        precondition(!tabIsOn(role:"AXRadioButton", subrole:"") { fatalError("read unknown value") })
        precondition(tabIsOn(role:"AXRadioButton", subrole:"AXTabButton") { 1 })
        precondition(!tabIsOn(role:"AXRadioButton", subrole:"AXTabButton") { 0 })
        let tabs = TabHandles<Int>(equal: ==)
        precondition(tabs.select(nil,in:nil,all:nil).0 == 0)
        precondition(tabs.select(7,in:1,all:[7,9]).0 == 0)
        precondition(tabs.select(9,in:1,all:[9,7]).0 == 1)
        precondition(tabs.select(7,in:1,all:nil).1.isEmpty)
        let back = tabs.select(7,in:1,all:[7])
        precondition(back.0 == 0 && back.1 == [1])
        precondition(tabs.select(9,in:1,all:[7,9]).0 == 2)
        precondition(Control.classify(["new"], client:.claude) == nil)
        precondition(Control.classify(["NEW-CHAT-BUTTON"], client:.chatGPT) == .newChat)
        precondition(Control.classify(["send-button"], client:.claude) == .send)
        precondition(Control.classify(["prompt-textarea"], client:.chatGPT) == .composer)
        precondition(Control.classify(["PRIVATE", "send-to-trash"], client:.claude) == nil)
    }

    static func policy(_ p: WindowPolicy) {
        let now = Date()
        let a = p.visit(first, .observe, now:now)
        precondition(a.decision.state == "allowed" && a.denyNew && !a.denySend)
        precondition(a.filter(.newChat, now:now, consumed:nil) == .holdNew)
        precondition(a.filter(.send, now:now, consumed:nil) == .pass)
        precondition(a.filter(nil, now:now, consumed:nil) == .pass)
        precondition(p.visit(first, .observe).decision.id == a.decision.id)
        let b = p.visit(second, .observe)
        precondition(b.decision.state == "blocked" && b.denySend && b.denyNew)
        precondition(b.filter(.send, now:now, consumed:nil) == .holdSend)
        precondition(b.filter(.composer, now:now, consumed:nil) == .pass)
        precondition(p.visit(second, .newChat).denySend)
        precondition(p.visit(second, .submit).decision.state == "blocked")
        precondition(p.visit(third, .observe).decision.state == "blocked")
        for target in [other,claude] {
            precondition(p.visit(target, .observe).decision.state == "blocked")
        }
        precondition(p.visit(first, .observe).decision.id == a.decision.id)
        let attempt = p.visit(first, .newChat)
        precondition(attempt.request && !attempt.denySend && attempt.decision.state == "blocked")
        precondition(p.visit(first,.observe).checked == attempt.checked)
        let retry = p.visit(first, .retry)
        precondition(retry.decision.state == "blocked" && !retry.denySend)
        let stale = p.visit(first, .confirm(now.addingTimeInterval(-60)))
        precondition(stale.decision.state == "blocked" && status().sessions?.count == 1)
        let accepted = p.visit(first, .confirm(stale.checked))
        guard let key = accepted.permission else { fatalError("explicit override refused") }
        precondition(accepted.filter(.newChat, now:accepted.checked, consumed:nil) == .use(key))
        precondition(accepted.filter(.newChat, now:accepted.checked, consumed:key) == .holdNew)
        precondition(accepted.filter(.newChat, now:accepted.checked.addingTimeInterval(21), consumed:nil) == .holdNew)
        precondition(status().sessions?.count == 2)
        p.used(key, now: Date())
        let newTab = Surface(client:.openCode, pid:200, window:1, tab:2)
        let created = p.visit(newTab, .observe)
        precondition(created.decision.id == accepted.decision.id && !created.denySend)
        precondition(status().sessions?.count == 2)
        p.expired(now:Date()) { $0 == newTab }
        precondition(status().sessions?.first?.id == a.decision.id && status().sessions?.count == 1)
        let back = p.visit(second, .retry)
        let override = p.visit(second, .confirm(back.checked))
        precondition(!override.denySend && override.decision.state == "allowed" && status().sessions?.count == 2)
        p.expired(now:Date()) { $0 == second }
        let waiting = p.visit(first,.newChat)
        let unused = p.visit(first,.confirm(waiting.checked))
        precondition(unused.permission != nil)
        p.expired(now:Date().addingTimeInterval(21)) { _ in false }
        precondition(status().sessions?.count == 1)
        p.expired(now:Date().addingTimeInterval(1801)) { _ in false }
        precondition(status().sessions?.isEmpty == true)
        p.reset()
        print("ok · desktop filters, windows, tabs, return, override, stale confirmation, close and idle expiry")
    }

    static func main() {
        guard ProcessInfo.processInfo.environment["SF_GUARD_FIXTURE"] == "1" else { exit(2) }
        let p = WindowPolicy()
        switch CommandLine.arguments.last {
        case "policy":
            inputs()
            policy(p)
        case "hold", "release":
            precondition(p.visit(first, .observe).decision.state == "allowed")
            print("allowed")
            fflush(stdout)
            _ = readLine()
            if CommandLine.arguments.last == "release" {
                let after = p.visit(first,.observe,now:Date().addingTimeInterval(4))
                precondition(after.decision.state == "released" && !after.needsInput)
                precondition(p.visit(first,.observe).decision.state == "released")
            }
            // Simulate quitting without sending leave.
        case "blocked":
            let when = Date()
            let v = p.visit(claude,.observe,now:when)
            precondition(v.denySend && v.decision.state == "blocked")
            for i in 1...15 {
                let poll = p.visit(claude,.observe,now:when.addingTimeInterval(Double(i * 4)))
                precondition(poll.checked == when && poll.denySend)
            }
            p.reset()
        case "disabled", "unavailable":
            let v = p.visit(first,.observe)
            precondition(v.decision.state == CommandLine.arguments.last && !v.needsInput)
            precondition(Decision.ask(["op":"status","app":"mac_opencode"]).state == CommandLine.arguments.last)
        default: exit(2)
        }
    }
}
