
import AppKit
import ServiceManagement

// Login settings and the read-only check never start observation or ask for
// Automation permission. Only the running menu app can request that consent.
if CommandLine.arguments.count == 2 && CommandLine.arguments[1].hasPrefix("--") {
    do {
        switch CommandLine.arguments[1] {
        case "--enable-login": try Login.set(true)
        case "--disable-login": try Login.set(false)
        case "--check":
            let running = NSRunningApplication.runningApplications(withBundleIdentifier: Bundle.main.bundleIdentifier!)
                .contains { $0.processIdentifier != getpid() }
            print("Menu app      ", running ? "running" : "not running")
            print("Coordinator   ", Decision.ask(["op": "status"]).state)
            // Permission belongs to the running app's identity. A terminal
            // may have a different grant. Don't ask on the terminal's behalf.
            print("Safari access  see the menu bar while Safari is active")
        default: exit(2)
        }
        print("Open at login ", Login.status)
        if CommandLine.arguments[1] == "--enable-login" && SMAppService.mainApp.status != .enabled { exit(1) }
        if CommandLine.arguments[1] == "--disable-login" && SMAppService.mainApp.status == .enabled { exit(1) }
        exit(0)
    } catch {
        let error = error as NSError
        print("Could not update Open at login (\(error.domain) \(error.code)). Check Login Items in System Settings.")
        exit(1)
    }
}

MainActor.assumeIsolated {
    let app = NSApplication.shared
    let helper = Helper()
    app.delegate = helper
    withExtendedLifetime(helper) { app.run() }
}
