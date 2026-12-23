import AppKit
import ApplicationServices

// No text values, titles, descriptions, documents, URLs or screenshots.
// Bound the traversal to containers that can contain a tab strip.
private func attribute(_ element: AXUIElement, _ name: String) -> CFTypeRef? {
    var result: CFTypeRef?
    guard AXUIElementCopyAttributeValue(element, name as CFString, &result) == .success else { return nil }
    return result
}

private func element(_ object: CFTypeRef?) -> AXUIElement? {
    guard let object, CFGetTypeID(object) == AXUIElementGetTypeID() else { return nil }
    return (object as! AXUIElement)
}

private func children(_ e: AXUIElement, _ name: String = kAXChildrenAttribute, max count: Int = 12) -> [AXUIElement] {
    var items: CFArray?
    guard AXUIElementCopyAttributeValues(e, name as CFString, 0, count, &items) == .success else { return [] }
    return (items as? [AXUIElement]) ?? []
}

private func belongs(_ e: AXUIElement, pid: pid_t) -> Bool {
    var owner: pid_t = 0
    return AXUIElementGetPid(e, &owner) == .success && owner == pid
}

private func role(_ e: AXUIElement) -> String {
    (attribute(e, kAXRoleAttribute) as? String) ?? ""
}

private func selected(_ tab: AXUIElement) -> Bool {
    if attribute(tab, kAXSelectedAttribute) as? Bool == true { return true }
    return tabIsOn(role: role(tab), subrole: attribute(tab, kAXSubroleAttribute) as? String ?? "") {
        attribute(tab, kAXValueAttribute) as? NSNumber
    }
}

private func typedControl(_ e: AXUIElement, _ client: MacClient) -> Control? {
    Control.classify([kAXIdentifierAttribute, "AXDOMIdentifier"].compactMap { attribute(e, $0) as? String },
                     client: client)
}

enum Access {
    static var trusted: Bool { AXIsProcessTrusted() }

    static func request() {
        let key = kAXTrustedCheckOptionPrompt.takeUnretainedValue() as String
        _ = AXIsProcessTrustedWithOptions([key: true] as CFDictionary)
    }

    // Used only within a supported app's own event tap. Ambiguous controls
    // and slow/unavailable apps pass through. No OS-wide mouse listener.
    static func clicked(_ point: CGPoint, pid: pid_t, client: MacClient) -> Control? {
        let app = AXUIElementCreateApplication(pid)
        AXUIElementSetMessagingTimeout(app, 0.015)
        var under: AXUIElement?
        guard AXUIElementCopyElementAtPosition(app, Float(point.x), Float(point.y), &under) == .success else { return nil }
        for _ in 0..<3 {
            guard let e = under, belongs(e, pid: pid) else { return nil }
            AXUIElementSetMessagingTimeout(e, 0.015)
            switch role(e) {
            case kAXButtonRole, kAXMenuItemRole, "AXLink": return typedControl(e, client)
            case kAXImageRole, kAXGroupRole, kAXStaticTextRole: under = element(attribute(e, kAXParentAttribute))
            default: return nil
            }
        }
        return nil
    }

    static func composerFocused(_ pid: pid_t, client: MacClient) -> Bool {
        let app = AXUIElementCreateApplication(pid)
        AXUIElementSetMessagingTimeout(app, 0.015)
        guard let focus = element(attribute(app, kAXFocusedUIElementAttribute)), belongs(focus, pid: pid) else { return false }
        AXUIElementSetMessagingTimeout(focus, 0.015)
        guard [kAXTextFieldRole,kAXTextAreaRole,kAXGroupRole].contains(role(focus)) else { return false }
        return typedControl(focus, client) == .composer
    }
}

private final class WindowHandle {
    let element: AXUIElement
    let pid: pid_t
    let id: Int
    let tabs = TabHandles<AXUIElement> { CFEqual($0, $1) }
    init(_ element: AXUIElement, _ pid: pid_t, _ id: Int) {
        self.element = element
        self.pid = pid
        self.id = id
    }

}

private struct Selection {
    let tab, group: AXUIElement
    let all: [AXUIElement]?
}

final class SurfaceReader {
    private var windows: [WindowHandle] = []
    private var next = 0
    private(set) var seesTab = false

    func reset() { windows.removeAll() }

    func forget(_ pid: pid_t) {
        windows.removeAll { $0.pid == pid }
    }

    private func selection(_ group: AXUIElement) -> Selection? {
        let tabs = children(group, kAXTabsAttribute, max: 64)
        let active = tabs.first(where: selected) ?? children(group, kAXSelectedChildrenAttribute, max: 1).first
        if let active {
            var count = 0
            let complete = !tabs.isEmpty &&
                AXUIElementGetAttributeValueCount(group, kAXTabsAttribute as CFString, &count) == .success && count == tabs.count
            return Selection(tab: active, group: group, all: complete ? tabs : nil)
        }
        return nil
    }

    private func selectedTab(_ window: AXUIElement) -> Selection? {
        if !children(window, kAXTabsAttribute, max: 1).isEmpty, let s = selection(window) { return s }
        var queue = children(window)
        var index = 0
        while index < min(queue.count, 48) {
            let current = queue[index]
            index += 1
            switch role(current) {
            case kAXTabGroupRole:
                if let s = selection(current) { return s }
                if let tab = children(current, max: 64).first(where: {
                    [kAXRadioButtonRole, "AXTab"].contains(role($0)) && selected($0)
                }) { return Selection(tab: tab, group: current, all: nil) }
            case kAXGroupRole, kAXWindowRole, kAXSplitGroupRole, kAXToolbarRole, kAXScrollAreaRole, "AXWebArea", "AXPane":
                if queue.count < 48 { queue += children(current) }
            default: break
            }
        }
        return nil
    }

    func read(_ app: NSRunningApplication) -> (Surface?, Set<Int>, Set<Int>) {
        let pid = app.processIdentifier
        guard let client = MacClient(bundleID: app.bundleIdentifier), app.isActive, !app.isTerminated,
              Access.trusted else { return (nil, [], []) }
        let ax = AXUIElementCreateApplication(pid)
        AXUIElementSetMessagingTimeout(ax, 0.12)
        var closed = Set<Int>()
        if let visible = attribute(ax, kAXWindowsAttribute) as? [AXUIElement] {
            windows.removeAll { old in
                guard old.pid == pid && !visible.contains(where: { CFEqual(old.element, $0) }) else { return false }
                closed.insert(old.id)
                return true
            }
        }
        guard let window = element(attribute(ax, kAXFocusedWindowAttribute)), belongs(window, pid:pid),
              role(window) == kAXWindowRole else { return (nil, closed, []) }
        if let sub = attribute(window, kAXSubroleAttribute) as? String,
           ![kAXStandardWindowSubrole, kAXUnknownSubrole].contains(sub) { return (nil, closed, []) }
        var current = windows.first { $0.pid == pid && CFEqual($0.element, window) }
        if current == nil {
            next += 1
            current = WindowHandle(window, pid, next)
            windows.append(current!)
        }
        guard let current else { return (nil, closed, []) }
        let tab = selectedTab(window)
        seesTab = tab != nil
        guard app.isActive else { return (nil, closed, []) }
        let (handle, missing) = current.tabs.select(tab?.tab, in: tab?.group, all: tab?.all)
        return (Surface(client:client, pid:pid, window:current.id, tab:handle), closed, missing)
    }
}
