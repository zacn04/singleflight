import AppKit
import CoreGraphics

// Installed on the main run loop for one specific frontmost process.
// A tap never runs a coordinator transaction or posts a replacement event.
@MainActor
final class AppInput {
    private var port: CFMachPort?
    private var source: CFRunLoopSource?
    private(set) var pid: pid_t?
    var active: GuardResult?
    var action: ((GuardAction) -> Void)?
    var used: ((String) -> Void)?
    var failed: (() -> Void)?
    private var consumed: String?

    func stop() {
        if let source { CFRunLoopRemoveSource(CFRunLoopGetMain(), source, .commonModes) }
        if let port { CFMachPortInvalidate(port) }
        active = nil
        pid = nil
        source = nil
        port = nil
    }

    func listen(to process: pid_t) -> Bool {
        if process == pid && port != nil { return true }
        stop()
        guard process > 1, Access.trusted else { return false }
        let mask = (CGEventMask(1) << CGEventType.keyDown.rawValue) | (CGEventMask(1) << CGEventType.leftMouseDown.rawValue)
        guard let created = CGEvent.tapCreateForPid(pid: process, place: .headInsertEventTap,
            options: .defaultTap, eventsOfInterest: mask, callback: { _, type, event, data in
                guard let data else { return Unmanaged.passUnretained(event) }
                return MainActor.assumeIsolated {
                    let observer = Unmanaged<AppInput>.fromOpaque(data).takeUnretainedValue()
                    return observer.intercept(type, event) ? nil : Unmanaged.passUnretained(event)
                }
            }, userInfo: Unmanaged.passUnretained(self).toOpaque()),
              let runSource = CFMachPortCreateRunLoopSource(kCFAllocatorDefault, created, 0) else { return false }
        pid = process
        port = created
        source = runSource
        CFRunLoopAddSource(CFRunLoopGetMain(), runSource, .commonModes)
        return true
    }

    private func intercept(_ type: CGEventType, _ event: CGEvent) -> Bool {
        guard type == .keyDown || type == .leftMouseDown else {
            active = nil
            DispatchQueue.main.async { [weak self] in self?.stop(); self?.failed?() }
            return false
        }
        guard let current = active, current.needsInput, let pid, pid == current.surface.pid,
              let app = NSWorkspace.shared.frontmostApplication,
              app.processIdentifier == pid, MacClient(bundleID: app.bundleIdentifier) == current.surface.client,
              Access.trusted else { return false }
        let control: Control?
        if type == .leftMouseDown {
            control = Access.clicked(event.location, pid: pid, client: current.surface.client)
        } else {
            let flags = event.flags
            guard !flags.contains(.maskControl), !flags.contains(.maskAlternate) else { return false }
            if flags.contains(.maskCommand) && (current.denyNew || current.permission != nil) &&
                current.surface.client.newChat(event.getIntegerValueField(.keyboardEventKeycode),
                                               shift: flags.contains(.maskShift)) {
                control = .newChat
            } else if current.denySend && !flags.contains(.maskShift) &&
                [36,76].contains(event.getIntegerValueField(.keyboardEventKeycode)) &&
                Access.composerFocused(pid, client: current.surface.client) {
                control = .send
            } else { return false }
        }
        switch current.filter(control, now: Date(), consumed: consumed) {
        case .pass: return false
        case .use(let key):
            consumed = key
            used?(key)
            return false
        case .holdNew: action?(.newChat); return true
        case .holdSend: action?(.submit); return true
        }
    }
}
