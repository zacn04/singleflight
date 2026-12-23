
import CryptoKit
import Foundation

private func token() -> String {
    UUID().uuidString.replacingOccurrences(of: "-", with: "").lowercased()
}

private func digest(_ text: String) -> String {
    SHA256.hash(data: Data(text.utf8)).prefix(16).map { String(format: "%02x", $0) }.joined()
}

// Only a site name, draft bit and run-specific digest cross the observation
// boundary. A Page contains no address, query, fragment or conversation ID.
struct Route: Equatable {
    private static let salt = token()
    let site: String
    let draft: Bool
    private let fingerprint: String

    private init(_ site: String, _ draft: Bool, _ identity: String) {
        self.site = site
        self.draft = draft
        fingerprint = digest(Self.salt + "/" + site + "/" + identity)
    }

    func key(owner: String) -> String {
        draft ? "d" + digest(owner + "/" + fingerprint) : "c" + fingerprint
    }

    static func parse(_ address: String) -> Route? {
        // Match exact HTTPS origins, before doing any other work. Don't
        // parse credentials, query parameters or fragment data.
        guard address.hasPrefix("https://") else { return nil }
        let path = address.dropFirst(8).prefix { $0 != "?" && $0 != "#" }
        guard path.utf8.count < 2048 else { return nil }
        var pieces = path.split(separator: "/", omittingEmptySubsequences: false)
        guard let host = pieces.first else { return nil }
        pieces.removeFirst()
        if pieces.last == "" { pieces.removeLast() }
        let valid = pieces.allSatisfy { part in
            !part.isEmpty && part.utf8.allSatisfy {
                (48...57).contains($0) || (65...90).contains($0) ||
                (97...122).contains($0) || $0 == 45 || $0 == 95
            }
        }
        guard valid else { return nil }
        switch host {
        case "chatgpt.com":
            if pieces.isEmpty { return Route("chatgpt", true, "") }
            if pieces.count == 2 && pieces[0] == "g" { return Route("chatgpt", true, String(pieces[1])) }
            if pieces.count == 4 && pieces[0] == "g" { pieces.removeFirst(2) }
            if pieces.count == 2 && pieces[0] == "c" { return Route("chatgpt", false, String(pieces[1])) }
        case "claude.ai":
            if pieces == ["new"] { return Route("claude_web", true, "") }
            if pieces.count == 2 && pieces[0] == "chat" { return Route("claude_web", false, String(pieces[1])) }
        case "gemini.google.com":
            let identity = pieces.joined(separator: "/")
            if pieces.count >= 3 && pieces[0] == "u" && pieces[1].utf8.allSatisfy({ (48...57).contains($0) }) {
                pieces.removeFirst(2)
            }
            if (1...2).contains(pieces.count) && pieces[0] == "app" {
                return Route("gemini", pieces.count == 1, identity)
            }
        default: break
        }
        return nil
    }
}

struct Tab: Hashable {
    let window: Int32
    let index: Int32
}

struct Page: Equatable {
    let tab: Tab
    let route: Route
}

struct Decision: Decodable {
    struct Session: Decodable {
        let id: String
        let name: String
        let seconds: Int
    }
    let state: String
    var sessions: [Session]?
    var id, ticket: String?
    var wait_seconds, total, available, focus_seconds: Int?
    var idle_seconds: Int?

    static func ask(_ message: [String: String]) -> Decision {
        let offline = Decision(state: "unavailable")
        guard var data = try? JSONSerialization.data(withJSONObject: message),
              data.count <= 16 * 1024 else { return offline }
        let raw = data.withUnsafeMutableBytes { bytes in SFRequest(bytes.baseAddress, Int32(bytes.count)) }
        guard let raw else { return offline }
        defer { free(raw) }
        return (try? JSONDecoder().decode(Decision.self, from: Data(bytes: raw, count: strlen(raw)))) ?? offline
    }
}

struct Visit {
    let page: Page
    let decision: Decision
    let checked: Date
}

// Used on one serial queue. The Go lock governs admission across all clients.
// We never send an override ticket for a different page or a normal retry.
final class Flight {
    private var owners: [Tab: String] = [:]
    private(set) var current: Visit?
    var hasTabs: Bool { !owners.isEmpty }

    func observe(_ page: Page, now: Date = Date(), retry: Bool = false,
                 confirmation: Visit? = nil) -> Visit {
        let prior = current
        var message = ["op": "acquire", "app": page.route.site]
        let owner = owners[page.tab] ?? token()
        owners[page.tab] = owner
        message["owner"] = owner
        message["key"] = page.route.key(owner: owner)
        if let prior, prior.page == page {
            if let confirmation, confirmation.page == page, confirmation.checked == prior.checked,
               let ticket = prior.decision.ticket {
                message["ticket"] = ticket
            } else if !retry {
                let age = now.timeIntervalSince(prior.checked)
                switch prior.decision.state {
                case "allowed":
                    if (0..<25).contains(age) { return prior }
                    message["op"] = "renew"
                case "unavailable", "disabled":
                    if (0..<5).contains(age) { return prior }
                default: return prior
                }
            }
        } else if let prior, prior.page.tab == page.tab, prior.decision.state == "allowed",
                  prior.page.route.site == page.route.site, prior.page.route.draft && !page.route.draft {
            // Safari doesn't expose how a URL changed. This is a heuristic.
            message["from"] = prior.page.route.key(owner: owner)
        }
        let result = Visit(page: page, decision: Decision.ask(message), checked: now)
        current = result
        return result
    }

    func outside(_ tab: Tab?) {
        current = nil
        if let tab, let owner = owners[tab], Decision.ask(["op": "leave", "owner": owner]).state == "ok" {
            owners.removeValue(forKey: tab)
        }
    }

    func leaveAll() {
        current = nil
        for tab in Array(owners.keys) {
            outside(tab)
            // Avoid waiting on a contended ledger once per tab on quit.
            if owners[tab] != nil { break }
        }
    }

    // Keep a deliberate release in effect while this same page stays visible.
    func release() -> Bool {
        let previous = current
        leaveAll()
        guard owners.isEmpty else { return false }
        if let previous {
            current = Visit(page: previous.page, decision: Decision(state: "released"), checked: Date())
        }
        return true
    }
}
