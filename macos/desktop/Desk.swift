import AppKit
import SwiftUI

struct DeskSession: Decodable, Equatable, Identifiable {
    let id: String
    let name: String
    let browser: Bool
    let seconds: Int
    let override: Bool?
    var desktop: Bool?
}

struct DeskIdea: Decodable, Equatable, Identifiable {
    let id: String
    let text: String
    let done: Bool
}

struct DeskStatus: Decodable {
    let state: String
    let sessions: [DeskSession]
    let total: Int
    let available: Int
    let focus_seconds: Int?
}

struct Snapshot: Decodable {
    var status: DeskStatus?
    var ideas: [DeskIdea]?
    var activity: DeskActivity?
    var applied = false
    var notice = ""

    static func request(_ action: String, _ value: String = "") -> Snapshot {
        let length = value.utf8.count
        guard length <= 8192 else { return Snapshot(notice: "Idea not saved. Use up to 2,048 bytes.") }
        let ptr = action.withCString { op in
            value.withCString { data in
                SFDesktop(UnsafeMutablePointer(mutating: op), UnsafeMutablePointer(mutating: data), Int32(length))
            }
        }
        guard let ptr else { return Snapshot(notice: "Coordinator unavailable. Run singleflight doctor.") }
        defer { free(ptr) }
        let data = Data(bytes: ptr, count: strlen(ptr))
        return (try? JSONDecoder().decode(Snapshot.self, from: data))
            ?? Snapshot(notice: "Refresh to check the result before retrying.")
    }
}

@MainActor
final class Desk: ObservableObject {
    @Published var draft = ""
    @Published private(set) var snapshot: Snapshot
    @Published private(set) var busy = false
    @Published private(set) var notice = ""
    private(set) var checked = Date()
    private var fetching = false
    private let queue = DispatchQueue(label: "org.singleflight.desktop", qos: .userInitiated)

    init(_ initial: Snapshot = Snapshot()) {
        snapshot = initial
        notice = initial.notice
    }

    var hasDraft: Bool { !draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }

    func refresh(automatic: Bool = false) {
        guard !fetching, !busy else { return }
        fetching = true
        submit("refresh", "", automatic: automatic)
    }

    func change(_ action: String, _ value: String) {
        guard !busy else { return }
        busy = true
        submit(action, value, automatic: false)
    }

    func save() {
        guard hasDraft, !busy else { return }
        if draft.utf8.count > 2048 || draft.contains(where: { $0.isNewline || $0 == "\0" }) {
            notice = "Use one line of up to 2,048 bytes. Your draft is still here."
            return
        }
        change("park", draft)
    }

    private func submit(_ action: String, _ value: String, automatic: Bool) {
        queue.async {
            let next = Snapshot.request(action, value)
            DispatchQueue.main.async {
                if action == "refresh" { self.fetching = false }
                else { self.busy = false }
                if action == "park" && next.applied && self.draft == value { self.draft = "" }
                if !automatic || !next.notice.isEmpty || self.notice == self.snapshot.notice {
                    self.notice = next.notice
                }
                self.checked = Date()
                self.snapshot = next
            }
        }
    }
}

func elapsed(_ seconds: Int) -> String {
    if seconds >= 3600 { return String(format: "%dh %02dm", seconds / 3600, seconds % 3600 / 60) }
    if seconds >= 60 { return String(format: "%dm %02ds", seconds / 60, seconds % 60) }
    return "\(max(0, seconds))s"
}
