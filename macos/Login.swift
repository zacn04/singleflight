import ServiceManagement

enum Login {
    static var status: String {
        switch SMAppService.mainApp.status {
        case .enabled: return "enabled"
        case .notRegistered: return "off"
        case .requiresApproval: return "needs approval in System Settings → General → Login Items"
        default: return "unavailable"
        }
    }

    static func set(_ enabled: Bool) throws {
        let app = SMAppService.mainApp
        // A never-registered app can report .notFound on its first run.
        // Pending approval is a user decision. Never retry over that choice.
        switch (enabled, app.status) {
        case (true, .notRegistered), (true, .notFound): try app.register()
        case (false, .enabled), (false, .requiresApproval): try app.unregister()
        default: break
        }
    }
}
