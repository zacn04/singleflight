"""Deterministic release archives with an explicit list of shipping files."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
from tempfile import TemporaryDirectory
from zipfile import ZIP_STORED, ZipFile, ZipInfo

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / "dist"
VERSION = json.loads((ROOT / "package.json").read_text())["version"]
PLATFORM = "-".join(subprocess.check_output(
    ["go", "env", "GOOS", "GOARCH"], cwd=ROOT, text=True
).splitlines())
BINARY = "bin/singleflight"
APPS = {"singleflight": "Singleflight", "singleflight for Safari": "SingleflightSafari",
        "singleflight Guard": "SingleflightGuard"}
EXECUTABLES = {BINARY, *(f"dist/{name}.app/Contents/MacOS/{exe}" for name, exe in APPS.items())}
PUBLIC = [
    "README.md", "LICENSE", "SECURITY.md", "THIRD_PARTY.md", "CHANGELOG.md",
    "CONTRIBUTING.md", "CODE_OF_CONDUCT.md",
    "docs/architecture.md", "docs/threat-model.md", "docs/build.md", "docs/interaction.md", "docs/safari.md", "docs/guide.md",
    "docs/desktop.md", "docs/images/focus-light.png", "docs/images/focus-dark.png",
    "docs/images/desk-light.png", "docs/images/desk-dark.png",
    "docs/images/singleflight-light.svg", "docs/images/singleflight-dark.svg",
    "internal/coordinator/config.example.toml",
]
EXTENSION = [
    "manifest.json", "content.js", "worker.js", "screen.js", "routes.js",
    "idea.html", "idea.js", "popup.html", "popup.js", "page.css",
    "icons/16.png", "icons/32.png", "icons/48.png", "icons/128.png",
]
SOURCE = [
    ".gitignore", "Makefile", "go.mod", "go.sum", "package.json", "package-lock.json",
    ".github/ISSUE_TEMPLATE/*.md", ".github/workflows/ci.yml", ".github/pull_request_template.md",
    "cmd/singleflight/*.go", "cmd/safari/*.go", "internal/*/*.go", "internal/agent/integration.zsh",
    "internal/install/opencode.ts", "tests/harnesses.py",
    "cmd/desktop/*.go", "macos/desktop/*.swift", "macos/desktop/Info.plist",
    "tools/desktop.sh", "tests/DesktopTests.swift", "tests/desktop.py",
    "cmd/guard/*.go", "macos/guard/*.swift", "macos/guard/Info.plist",
    "tools/guard.sh", "tests/GuardTests.swift", "tests/guard.py",
    "macos/*.swift", "macos/Info.plist", "macos/Safari.entitlements", "macos/Singleflight.icns",
    "tools/safari.sh", "tests/SafariTests.swift", "tests/safari.py",
    "extension/src/*.ts", "extension/*.css", "extension/*.html", "extension/icons/*.png",
    "extension/icons/singleflight.svg", "extension/manifest.json", "extension/tsconfig.json",
    "extension/build.mjs", "tests/*.mjs", "tests/fixture.html", "tests/terminal.py", "tools/package.py"
]


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def archive(suffix, files):
    name = f"singleflight-{VERSION}-{suffix}"
    output = OUT / (name + ".zip")
    with ZipFile(output, "w", compression=ZIP_STORED) as zf:
        for relative in sorted(set(files)):
            source = ROOT / relative
            if not source.is_file() or source.resolve() != source or source.is_symlink():
                raise ValueError("Expected regular file: " + relative)
            entry = ZipInfo(name + "/" + relative, date_time=(1980, 1, 1, 0, 0, 0))
            entry.create_system = 3
            entry.external_attr = (0o100755 if relative in EXECUTABLES else 0o100644) << 16
            zf.writestr(entry, source.read_bytes())
    return output


def build():
    extension = ["dist/extension/" + item for item in EXTENSION]
    actual = {str(p.relative_to(ROOT)) for p in (OUT / "extension").rglob("*") if p.is_file()}
    if actual != set(extension):
        raise ValueError(f"Unexpected or missing extension files: {actual ^ set(extension)}")
    if json.loads((OUT / "extension/manifest.json").read_text())["version"] != VERSION:
        raise ValueError("Extension version differs from package.json")
    files = [str(p.relative_to(ROOT)) for pattern in SOURCE for p in ROOT.glob(pattern)]
    platform_files = PUBLIC + extension + [BINARY]
    if PLATFORM.startswith("darwin-"):
        for name, exe in APPS.items():
            bundle = f"dist/{name}.app"
            contents = bundle + "/Contents/"
            binary = contents + "MacOS/" + exe
            expected = {binary, contents + "Info.plist", contents + "Resources/Singleflight.icns",
                        contents + "_CodeSignature/CodeResources"}
            actual = {str(p.relative_to(ROOT)) for p in (ROOT / bundle).rglob("*") if p.is_file()}
            if actual != expected:
                raise ValueError(f"Unexpected or missing Mac app files: {actual ^ expected}")
            if b"/Users/" in (ROOT / binary).read_bytes():
                raise ValueError(f"Local build path found in {exe}")
            subprocess.run(["codesign", "--verify", "--strict", str(ROOT / bundle)], check=True)
            platform_files.extend(expected)
    packages = [archive(PLATFORM, platform_files), archive("source", PUBLIC + files)]
    hashes = "".join(f"{digest(p)}  {p.name}\n" for p in packages)
    (OUT / "SHA256SUMS").write_text(hashes)
    return hashes


if __name__ == "__main__":
    first = build()
    if "--verify" in sys.argv:
        # Rebuild from only the shipping sources. Never reuse a previous
        # dist tree, the project node_modules or the original Go build cache.
        with TemporaryDirectory(prefix="singleflight-rebuild-") as directory:
            name = f"singleflight-{VERSION}-source"
            with ZipFile(OUT / (name + ".zip")) as source:
                source.extractall(directory)
            checkout = Path(directory) / name
            subprocess.run(["npm", "ci", "--offline", "--ignore-scripts", "--no-audit", "--no-fund"],
                           cwd=checkout, check=True)
            env = dict(os.environ, GOCACHE=str(Path(directory) / "go-cache"), GOPROXY="off")
            subprocess.run(["make", "package"], cwd=checkout, check=True, env=env)
            if first != (checkout / "dist/SHA256SUMS").read_text():
                raise SystemExit("Clean rebuild produced different archives")
        print("Clean rebuild from the source archive matches.")
    print(first, end="")
