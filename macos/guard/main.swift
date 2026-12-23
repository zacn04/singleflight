import AppKit

if CommandLine.arguments.contains("--check") {
    print("Accessibility", Access.trusted ? "available" : "not granted to this process")
    print("Login", Login.status)
    exit(0)
}
MainActor.assumeIsolated {
    let app = NSApplication.shared
    let delegate = DesktopGuard()
    app.delegate = delegate
    withExtendedLifetime(delegate) { app.run() }
}
