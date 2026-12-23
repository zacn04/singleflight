
import Foundation

@main
enum Fixtures {
    static let base = "https://chatgpt.com"
    static let first = Tab(window: 4, index: 1)
    static let second = Tab(window: 4, index: 2)
    static func page(_ path: String, tab: Tab = first) -> Page {
        Page(tab: tab, route: Route.parse(base + path)!)
    }

    static func check(_ condition: @autoclosure () -> Bool, _ line: Int = #line) {
        if !condition() {
            print("failed Safari fixture at line \(line)")
            exit(1)
        }
    }

    static func four(_ text: String) -> UInt32 {
        text.utf8.reduce(0) { ($0 << 8) | UInt32($1) }
    }

    static func property(_ ref: Descriptor) -> UInt32 {
        check(ref.descriptorType == four("obj "))
        check(ref.forKeyword(four("want"))?.typeCodeValue == four("prop"))
        check(ref.forKeyword(four("form"))?.enumCodeValue == four("prop"))
        return ref.forKeyword(four("seld"))!.typeCodeValue
    }

    static func sample(_ url: String, held: Bool = false) -> Sample {
        var keys: [UInt32] = []
        let response = Safari.sample(hasTabs: held) { ref in
            let name = property(ref)
            keys.append(name)
            var window = ref.forKeyword(four("from"))!
            if name != four("ID  ") {
                check(property(window) == four("cTab"))
                window = window.forKeyword(four("from"))!
            }
            check(window.forKeyword(four("want"))?.typeCodeValue == four("cwin"))
            check(window.forKeyword(four("form"))?.enumCodeValue == four("indx"))
            check(window.forKeyword(four("seld"))?.int32Value == 1)
            if name == four("pURL") { return Descriptor(string: url) }
            if name == four("ID  ") { return Descriptor(int32: first.window) }
            check(name == four("pidx"))
            return Descriptor(int32: first.index)
        }
        let expected = held || Route.parse(url) != nil ? ["pURL","ID  ","pidx"] : ["pURL"]
        check(keys == expected.map(four))
        return response
    }

    static func routes() {
        for address in ["https://", base + ".example.org/c/a", base + "@example.org/",
                        "https://user:password@chatgpt.com/", "http://chatgpt.com/",
                        base + "/settings", base + "/c/a/b", base + "/share/later", base + "/c/../",
                        base + "//", base + "/%63/a", "https://claude.ai/", "https://gemini.google.com/"] {
            check(Route.parse(address) == nil)
        }
        check(Route.parse(base + "/g/g-demo")?.draft == true)
        check(Route.parse(base + "/c/a") == Route.parse(base + "/g/g-test/c/a/?q=PRIVATE_PROMPT#PRIVATE_KEY"))
        check(Route.parse("https://claude.ai/new")?.draft == true)
        check(Route.parse("https://claude.ai/chat/abc")?.site == "claude_web")
        check(Route.parse("https://gemini.google.com/u/0/app")?.draft == true)
        check(Route.parse("https://gemini.google.com/u/3/app/def")?.site == "gemini")
        check(Route.parse("https://gemini.google.com/app/def")?.draft == false)
        if case .chat(let page) = sample(base + "/c/PRIVATE_ID?q=PRIVATE_PROMPT") {
            check(page == self.page("/c/PRIVATE_ID"))
            check(!String(describing: page).contains("PRIVATE"))
        } else { check(false) }
        if case .outside(nil) = sample("https://example.org/PRIVATE_OTHER_TAB") {} else { check(false) }
        if case .outside(first) = sample("https://example.org/PRIVATE_OTHER_TAB", held: true) {} else { check(false) }
        if case .denied = Safari.sample(hasTabs: true, get: { _ in throw NSError(domain: "test", code: -1743) }) {}
        else { check(false) }
        if case .unavailable = Safari.sample(hasTabs: true, get: { _ in throw NSError(domain: "test", code: -1712) }) {}
        else { check(false) }
        print("ok · Safari front-only read specifiers, route allowlist, privacy, permission and timeout")
    }

    static func sessions(_ flight: Flight) {
        let draft = page("/?q=PRIVATE_PROMPT")
        let saved = page("/c/PRIVATE_ID?token=PRIVATE_SECRET")
        let a = flight.observe(draft)
        check(a.decision.state == "allowed")
        check(flight.observe(draft, retry: true).decision.id == a.decision.id)
        check(flight.observe(saved).decision.id == a.decision.id)
        check(flight.observe(saved, now: Date().addingTimeInterval(26)).decision.id == a.decision.id)
        check(flight.observe(page("/c/PRIVATE_ID", tab: second)).decision.id == a.decision.id)
        flight.outside(second)
        check(flight.observe(saved).decision.id == a.decision.id)
        check(flight.observe(draft).decision.state == "blocked")
        check(flight.observe(saved).decision.id == a.decision.id)
        let blocked = flight.observe(page("/c/other"))
        check(blocked.decision.state == "blocked" && blocked.decision.ticket != nil)
        let changed = flight.observe(page("/c/different"), confirmation: blocked)
        check(changed.decision.state == "blocked")
        check(flight.observe(page("/c/different"), confirmation: blocked).decision.state == "blocked")
        let extra = flight.observe(page("/c/different"), confirmation: changed)
        check(extra.decision.state == "allowed")
        check(extra.decision.sessions?.count == 2)
        check(flight.observe(saved).decision.id == a.decision.id)
        check(flight.release())
        check(flight.observe(saved).decision.state == "released")
        check(Decision.ask(["op":"status"]).sessions?.count == 0)
        check(flight.observe(saved, retry: true).decision.state == "allowed")
        flight.leaveAll()
        check(Decision.ask(["op":"status"]).sessions?.count == 0)
        check(Decision.ask(["op":"state", "url":"PRIVATE_SECRET"]).state == "unavailable")
        check(Decision.ask(["op":"park", "idea":String(repeating:"a", count:18000)]).state == "unavailable")
        check(Decision.ask(["op":"park", "idea":"Check the units"]).state == "ok")
        print("ok · Safari draft promotion, refresh, duplicate, switch, stale override, release and park")
    }

    static func main() {
        guard ProcessInfo.processInfo.environment["SF_FIXTURE"] == "1",
              ProcessInfo.processInfo.environment["SINGLEFLIGHT_HOME"]?.contains("/sf-safari-") == true else { exit(2) }
        let flight = Flight()
        switch CommandLine.arguments.last {
        case "routes":
            routes()
            sessions(flight)
        case "hold":
            let result = flight.observe(page("/c/PRIVATE_OTHER_ID"))
            print(result.decision.state)
            fflush(stdout)
            _ = readLine()
            flight.leaveAll()
        case "release":
            check(flight.observe(page("/")).decision.state == "allowed")
            print("allowed")
            fflush(stdout)
            _ = readLine()
            check(flight.observe(page("/"), now: Date().addingTimeInterval(26)).decision.state == "released")
            flight.leaveAll()
        case "blocked", "disabled", "unavailable":
            let decision = flight.observe(page("/c/PRIVATE_OTHER_ID"))
            check(decision.decision.state == CommandLine.arguments.last)
            flight.leaveAll()
        default: exit(2)
        }
    }
}
