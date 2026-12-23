import AppKit
import SwiftUI

@MainActor
private final class Application: NSObject, NSApplicationDelegate, NSWindowDelegate {
    private let desk = Desk()
    private var window: NSWindow!
    private var timer: Timer?
    private var closing = false

    func applicationDidFinishLaunching(_ notification: Notification) {
        let menu = NSMenu()
        func submenu(_ name: String) -> NSMenu {
            let entry = menu.addItem(withTitle: name, action: nil, keyEquivalent: "")
            let items = NSMenu(title: name)
            entry.submenu = items
            return items
        }
        let app = submenu("singleflight")
        app.addItem(withTitle: "Hide singleflight", action: #selector(NSApplication.hide(_:)), keyEquivalent: "h")
        app.addItem(withTitle: "Quit singleflight", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")
        let file = submenu("File")
        file.addItem(withTitle: "New Idea", action: #selector(newIdea), keyEquivalent: "n").target = self
        file.addItem(withTitle: "Close", action: #selector(NSWindow.performClose(_:)), keyEquivalent: "w")
        let edit = submenu("Edit")
        edit.addItem(withTitle: "Undo", action: Selector(("undo:")), keyEquivalent: "z")
        edit.addItem(withTitle: "Redo", action: Selector(("redo:")), keyEquivalent: "Z")
        edit.addItem(.separator())
        edit.addItem(withTitle: "Cut", action: #selector(NSText.cut(_:)), keyEquivalent: "x")
        edit.addItem(withTitle: "Copy", action: #selector(NSText.copy(_:)), keyEquivalent: "c")
        edit.addItem(withTitle: "Paste", action: #selector(NSText.paste(_:)), keyEquivalent: "v")
        edit.addItem(withTitle: "Select All", action: #selector(NSText.selectAll(_:)), keyEquivalent: "a")
        NSApp.mainMenu = menu

        let size = NSRect(x: 0, y: 0, width: 534, height: 618)
        window = NSWindow(contentRect: size, styleMask: [.titled, .closable, .miniaturizable, .resizable],
                          backing: .buffered, defer: false)
        window.delegate = self
        window.title = "singleflight"
        window.isReleasedWhenClosed = false
        window.titleVisibility = .hidden
        window.titlebarAppearsTransparent = true
        window.backgroundColor = NSColor(name: nil) { appearance in
            NSColor(white: appearance.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua ? 0.092 : 0.985, alpha: 1)
        }
        window.contentView = NSHostingView(rootView: DeskWindow(desk: desk))
        window.contentMinSize = NSSize(width: 454, height: 410)
        window.center()
        window.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
        desk.refresh()
        timer = Timer.scheduledTimer(withTimeInterval: 5, repeats: true) { [weak self] _ in
            MainActor.assumeIsolated {
                guard let self, self.window.occlusionState.contains(.visible) else { return }
                self.desk.refresh(automatic: true)
            }
        }
    }

    @objc private func newIdea() { NotificationCenter.default.post(name: .composeIdea, object: nil) }

    func applicationDidBecomeActive(_ notification: Notification) { desk.refresh(automatic: true) }
    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }
    func windowShouldClose(_ sender: NSWindow) -> Bool {
        closing = mayClose()
        return closing
    }
    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        closing || mayClose() ? .terminateNow : .terminateCancel
    }
    private func mayClose() -> Bool {
        if desk.busy {
            NSSound.beep()
            return false
        }
        guard desk.hasDraft else { return true }
        let prompt = NSAlert()
        prompt.messageText = "Discard this unsaved idea?"
        prompt.informativeText = "Keep editing to save it before you close the window."
        prompt.addButton(withTitle: "Keep editing")
        prompt.addButton(withTitle: "Discard").hasDestructiveAction = true
        return prompt.runModal() == .alertSecondButtonReturn
    }
}

@main
struct Singleflight {
    @MainActor static func main() {
        let app = NSApplication.shared
        app.setActivationPolicy(.regular)
        let delegate = Application()
        app.delegate = delegate
        withExtendedLifetime(delegate) { app.run() }
    }
}
