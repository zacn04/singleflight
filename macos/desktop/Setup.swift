import AppKit
import SwiftUI

// Match the window's Save button, including a visible pressed state.
struct SetupButton: ButtonStyle {
    @Environment(\.colorScheme) private var scheme
    @Environment(\.isEnabled) private var enabled
    var primary = true
    func makeBody(configuration: Configuration) -> some View {
        let ink = Color(white: scheme == .dark ? 0.96 : 0.095)
        let paper = Color(white: scheme == .dark ? 0.092 : 0.985)
        return configuration.label
            .font(.system(size: 13, weight: .medium))
            .padding(.horizontal, 12).frame(height: 31)
            .foregroundColor(primary ? paper : ink)
            .background(primary ? ink : ink.opacity(0.085), in: RoundedRectangle(cornerRadius: 8))
            .opacity(!enabled ? 0.48 : configuration.isPressed ? 0.72 : 1)
            .contentShape(Rectangle())
    }
}

enum SetupSection: String, Identifiable {
    case browsers = "Browser extensions"
    case apps = "Mac apps"
    var id: String { rawValue }
}

enum Chromium: String, CaseIterable, Identifiable {
    case chrome, chromium, testing = "chrome-for-testing"
    var id: String { rawValue }
    var name: String {
        switch self {
        case .chrome: return "Chrome"
        case .chromium: return "Chromium"
        case .testing: return "Chrome for Testing"
        }
    }
    var bundleID: String {
        switch self {
        case .chrome: return "com.google.Chrome"
        case .chromium: return "org.chromium.Chromium"
        case .testing: return "com.google.chrome.for.testing"
        }
    }
}

struct Connection: Decodable {
    let folder: String
    let notice: String

    static func prepare(_ browser: Chromium) -> Connection {
        let failed = Connection(folder: "", notice: "Couldn’t set up the local host. Run singleflight doctor.")
        let result = browser.rawValue.withCString { SFBrowser(UnsafeMutablePointer(mutating: $0)) }
        guard let result else { return failed }
        defer { free(result) }
        return (try? JSONDecoder().decode(Self.self, from: Data(bytes: result, count: strlen(result)))) ?? failed
    }
}

enum Companion {
    case safari, guardApp

    var name: String { self == .safari ? "singleflight for Safari" : "singleflight Guard" }
    var bundleID: String { self == .safari ? "org.singleflight.Safari" : "org.singleflight.Guard" }

    func locate() -> URL? {
        let home = FileManager.default.homeDirectoryForCurrentUser
        var roots = [home.appendingPathComponent("Applications"),
                     Bundle.main.bundleURL.deletingLastPathComponent(),
                     URL(fileURLWithPath: "/Applications")]
        if let cli = ProcessInfo.processInfo.environment["SINGLEFLIGHT_CLI"], cli.hasPrefix("/") {
            let root = URL(fileURLWithPath: cli).resolvingSymlinksInPath()
                .deletingLastPathComponent().deletingLastPathComponent()
            roots.append(root.appendingPathComponent("dist"))
        }
        return roots.map { $0.appendingPathComponent(name + ".app") }
            .first { Bundle(url: $0)?.bundleIdentifier == bundleID }
    }
}

struct SetupSheet: View {
    let section: SetupSection
    @Environment(\.dismiss) private var dismiss
    @State private var browser = Chromium.chrome
    @State private var busy = false
    @State private var folder: URL?
    @State private var notice = ""
    @State private var copied = false
    private let extensions = "chrome://extensions"

    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            HStack {
                Text(section.rawValue).font(.system(size: 22, weight: .semibold)).tracking(-0.55)
                    .accessibilityAddTraits(.isHeader)
                Spacer()
                Button("Done") { dismiss() }.buttonStyle(SetupButton(primary: false)).keyboardShortcut(.cancelAction).disabled(busy)
            }
            Divider()
            if section == .browsers { browsers } else { desktop }
            if !notice.isEmpty {
                Text(notice).font(.callout).foregroundStyle(.secondary).textSelection(.enabled)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
        .padding(26).frame(width: 452, alignment: .leading)
        .interactiveDismissDisabled(busy)
        .tint(.primary)
    }

    private func row(_ symbol: String, _ title: String, _ detail: String) -> some View {
        HStack(alignment: .top, spacing: 14) {
            Image(systemName: symbol).font(.system(size: 20)).frame(width: 24, height: 24).accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 6) {
                Text(title).font(.system(size: 15, weight: .semibold))
                Text(detail).foregroundStyle(.secondary).lineSpacing(2)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }

    @ViewBuilder private var browsers: some View {
        row("puzzlepiece.extension", "Chrome and Chromium",
            "Register the local host and show the extension in Finder. It works on ChatGPT, Claude.ai and Gemini.")
        HStack(spacing: 12) {
            Picker("Browser", selection: $browser) {
                ForEach(Chromium.allCases) { Text($0.name).tag($0) }
            }.labelsHidden().accessibilityLabel("Browser")
                .onChange(of: browser) { _ in folder = nil; notice = ""; copied = false }
            Button(folder == nil ? (busy ? "Preparing…" : "Set up") : "Show folder") {
                if let folder { reveal(folder) } else { prepare() }
            }.buttonStyle(SetupButton())
        }.disabled(busy)
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                Text(extensions).font(.system(.body, design: .monospaced)).textSelection(.enabled)
                Spacer()
                Button(copied ? "Copied" : "Copy address") {
                    let p = NSPasteboard.general
                    p.clearContents()
                    copied = p.setString(extensions, forType: .string)
                }.buttonStyle(.plain).font(.callout)
            }
            Text("Open this address. If permitted, enable Developer mode, choose **Load unpacked** and select the **extension** folder. If already loaded, check the toolbar popup.")
                .foregroundStyle(.secondary).lineSpacing(2).fixedSize(horizontal: false, vertical: true)
        }
        .padding(13).background(Color.primary.opacity(0.055), in: RoundedRectangle(cornerRadius: 11))
        Divider()
        row("safari", "Safari helper",
            "The menu bar helper checks the front tab while Safari is active. Automation access covers all of Safari.")
        Button("Open Safari helper") { launch(.safari) }.buttonStyle(SetupButton(primary: false))
    }

    @ViewBuilder private var desktop: some View {
        row("macwindow", "OpenCode, Claude and ChatGPT",
            "The optional guard checks supported windows, selected tabs and new-chat shortcuts while these apps are in front.")
        row("hand.raised", "Your permission",
            "Accessibility gives the guard broad access to this Mac. Enable it only where permitted. The guard never stores keystrokes or reads messages.")
        row("eye", "Check coverage",
            "The menu shows whether the guard sees the selected tab or only the window. Custom controls can slip through. After a block, quit that app to unlock Pause and Quit.")
        Button("Open desktop guard") { launch(.guardApp) }.buttonStyle(SetupButton())
    }

    private func reveal(_ folder: URL) {
        NSWorkspace.shared.activateFileViewerSelecting([folder])
    }

    private func prepare() {
        busy = true
        notice = ""
        let selected = browser
        DispatchQueue.global(qos: .userInitiated).async {
            let result = Connection.prepare(selected)
            DispatchQueue.main.async {
                busy = false
                guard !result.folder.isEmpty else { notice = result.notice; return }
                let url = URL(fileURLWithPath: result.folder, isDirectory: true)
                folder = url
                notice = "Host registered. Finish in \(selected.name) and keep the folder in place."
                reveal(url)
                // Chrome can reject external navigation to its internal pages.
                // Always leave the manual address and folder available.
                if let browserURL = NSWorkspace.shared.urlForApplication(withBundleIdentifier: selected.bundleID),
                   let address = URL(string: extensions + "/") {
                    let options = NSWorkspace.OpenConfiguration()
                    NSWorkspace.shared.open([address], withApplicationAt: browserURL, configuration: options) { _, _ in }
                }
            }
        }
    }

    private func launch(_ app: Companion) {
        guard let url = app.locate() else {
            let target = app == .safari ? "safari" : "guard"
            notice = "Run make \(target) in your checkout and try again."
            return
        }
        let config = NSWorkspace.OpenConfiguration()
        if let home = ProcessInfo.processInfo.environment["SINGLEFLIGHT_HOME"] {
            config.environment = ["SINGLEFLIGHT_HOME": home]
        }
        NSWorkspace.shared.openApplication(at: url, configuration: config) { _, error in
            DispatchQueue.main.async {
                notice = error == nil ? "Look for \(app.name) in the menu bar." : "Couldn’t open \(app.name). Check your installation."
            }
        }
    }
}
