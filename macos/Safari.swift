
import AppKit
import ApplicationServices

// Four-character codes from Apple's CocoaStandard.sdef and Safari.sdef.
private func code(_ value: String) -> OSType {
    precondition(value.utf8.count == 4)
    return value.utf8.reduce(0) { ($0 << 8) | OSType($1) }
}

typealias Descriptor = NSAppleEventDescriptor

enum Sample {
    case chat(Page)
    case outside(Tab?)
    case noWindows
    case unavailable
    case denied
    case inactive
}

// A single, read-only Apple event vocabulary. No script source, page
// access, history, JavaScript, accessibility API or navigation commands.
enum Safari {
    static let bundleID = "com.apple.Safari"

    static func permission(pid: pid_t, prompt: Bool) -> OSStatus {
        let address = Descriptor(processIdentifier: pid)
        return withExtendedLifetime(address) {
            guard let target = address.aeDesc else { return OSStatus(paramErr) }
            return AEDeterminePermissionToAutomateTarget(target, code("core"), code("getd"), prompt)
        }
    }

    private static func object(_ type: String, _ form: String, _ key: Descriptor,
                               of parent: Descriptor = Descriptor.null()) -> Descriptor {
        let record = Descriptor.record()
        record.setDescriptor(Descriptor(typeCode: code(type)), forKeyword: code("want"))
        record.setDescriptor(Descriptor(enumCode: code(form)), forKeyword: code("form"))
        record.setDescriptor(key, forKeyword: code("seld"))
        record.setDescriptor(parent, forKeyword: code("from"))
        // Construct only the two fixed specifier types below.
        return record.coerce(toDescriptorType: code("obj "))!
    }

    private static func property(_ property: String, of parent: Descriptor) -> Descriptor {
        object("prop", "prop", Descriptor(typeCode: code(property)), of: parent)
    }

    private enum Failure: Error { case absent, permission, unavailable, inactive }

    static func read(_ app: NSRunningApplication, hasTabs: Bool) -> Sample {
        guard app.bundleIdentifier == bundleID, app.isActive, !app.isTerminated else { return .inactive }
        return sample(hasTabs: hasTabs) { specifier in
            guard app.isActive, !app.isTerminated else { throw Failure.inactive }
            let event = Descriptor(eventClass: code("core"), eventID: code("getd"),
                targetDescriptor: Descriptor(processIdentifier: app.processIdentifier),
                returnID: -1, transactionID: 0)
            event.setParam(specifier, forKeyword: code("----"))
            let reply: Descriptor
            do {
                reply = try event.sendEvent(options: [.waitForReply, .neverInteract, .dontRecord], timeout: 1)
            } catch {
                switch (error as NSError).code {
                case -1728, -1719: throw Failure.absent
                case -1743, -1744: throw Failure.permission
                default: throw Failure.unavailable
                }
            }
            switch reply.paramDescriptor(forKeyword: code("errn"))?.int32Value ?? 0 {
            case 0: break
            case -1728, -1719: throw Failure.absent
            case -1743, -1744: throw Failure.permission
            default: throw Failure.unavailable
            }
            guard let value = reply.paramDescriptor(forKeyword: code("----")) else { throw Failure.absent }
            return value
        }
    }

    // Separate the object specifiers from transport to exercise the exact
    // requests against fixtures without touching a real Safari window.
    static func sample(hasTabs: Bool, get: (Descriptor) throws -> Descriptor) -> Sample {
        let window = object("cwin", "indx", Descriptor(int32: 1))
        let tab = property("cTab", of: window)
        do {
            let value = try get(property("pURL", of: tab))
            guard value.descriptorType != code("msng"), let address = value.stringValue else {
                return .outside(nil)
            }
            let route = Route.parse(address)
            if route == nil && !hasTabs { return .outside(nil) }
            let id = try get(property("ID  ", of: window)).int32Value
            let index = try get(property("pidx", of: tab)).int32Value
            guard id != 0, index > 0 else { return .outside(nil) }
            let front = Tab(window: id, index: index)
            guard let route else { return .outside(front) }
            return .chat(Page(tab: front, route: route))
        } catch Failure.absent {
            // Missing current tab (e.g. a start page) need not mean the
            // window closed. Only forget everything if window 1 is gone.
            do { _ = try get(property("ID  ", of: window)) }
            catch Failure.absent { return .noWindows }
            catch { return .unavailable }
            return .outside(nil)
        } catch Failure.inactive {
            return .inactive
        } catch Failure.permission {
            return .denied
        } catch {
            switch (error as NSError).code {
            case -1743, -1744: return .denied
            case -1728, -1719: return .outside(nil)
            default: return .unavailable
            }
        }
    }
}
