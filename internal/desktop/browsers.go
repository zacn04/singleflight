package desktop

import (
	"debug/buildinfo"
	"os"
	"path/filepath"

	"singleflight/internal/install"
	"singleflight/internal/local"
)

type Connection struct {
	Folder string `json:"folder"`
	Notice string `json:"notice"`
}

// Locate the CLI from the distribution, never PATH or the active project.
// The macOS app executable cannot act as a Chrome native messaging host.
func companion() (string, string) {
	app, _ := os.Executable()
	home, _ := os.UserHomeDir()
	// dist/singleflight.app/Contents/MacOS/Singleflight
	dist := filepath.Clean(filepath.Join(filepath.Dir(app), "../../.."))
	candidates := []string{os.Getenv("SINGLEFLIGHT_CLI"),
		filepath.Join(dist, "..", "bin", "singleflight"), filepath.Join(home, ".local", "bin", "singleflight")}
	for _, candidate := range candidates {
		if !filepath.IsAbs(candidate) {
			continue
		}
		path, err := filepath.EvalSymlinks(candidate)
		if err != nil || filepath.Base(path) != "singleflight" {
			continue
		}
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 || info.Mode().Perm()&0022 != 0 {
			continue
		}
		build, err := buildinfo.ReadFile(path)
		if err != nil || build.Path != "singleflight/cmd/singleflight" {
			continue
		}
		for _, base := range []string{filepath.Join(filepath.Dir(path), "..", "dist"), dist} {
			folder := filepath.Join(base, "extension")
			if extensionBuilt(folder) {
				return path, folder
			}
		}
	}
	return "", ""
}

func extensionBuilt(folder string) bool {
	for _, name := range []string{"manifest.json", "worker.js", "routes.js", "screen.js", "content.js", "popup.html", "popup.js", "idea.html", "idea.js", "page.css", "icons/16.png", "icons/32.png", "icons/48.png", "icons/128.png"} {
		info, err := os.Lstat(filepath.Join(folder, name))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return false
		}
	}
	return true
}

func ConnectBrowser(d local.Dir, browser string) Connection {
	switch browser {
	case "chrome", "chromium", "chrome-for-testing":
	default:
		return Connection{Notice: "Choose a supported Chromium browser."}
	}
	if !d.Standard() {
		return Connection{Notice: "Open singleflight with its default data folder to connect a browser."}
	}
	exe, folder := companion()
	if exe == "" {
		return Connection{Notice: "Build the browser files in your checkout with npm ci --ignore-scripts && make cli extension. Then run ./bin/singleflight ui."}
	}
	if err := install.Init(d, browser, exe); err != nil {
		return Connection{Notice: "Couldn’t register the local host. Run singleflight doctor to check existing files and permissions."}
	}
	return Connection{Folder: folder}
}
