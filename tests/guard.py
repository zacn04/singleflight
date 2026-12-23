"""Native guard policy with fake surfaces and a disposable terminal. No TCC requests."""
import json
import os
from pathlib import Path
import plistlib
import select
import subprocess
from tempfile import TemporaryDirectory

ROOT = Path(__file__).resolve().parents[1]
CLI = ROOT / "bin/singleflight"
TESTS = ROOT / "bin/guard/tests"
APP = ROOT / "dist/singleflight Guard.app"
INFO = plistlib.loads((APP / "Contents/Info.plist").read_bytes())
assert INFO["CFBundleShortVersionString"] == json.loads((ROOT / "package.json").read_text())["version"]
assert INFO["LSUIElement"] and INFO["CFBundleIdentifier"] == "org.singleflight.Guard"
assert "NSAppleEventsUsageDescription" not in INFO


def run(*args, check=True):
    result = subprocess.run(args, env=env, capture_output=True, text=True, timeout=15)
    if check and result.returncode:
        raise AssertionError((result.returncode, result.stdout, result.stderr))
    return result


def sessions():
    return json.loads(run(CLI, "status", "--json").stdout)["sessions"]


def start(*args):
    return subprocess.Popen(args, stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True, env=env)


def ready(proc, expected):
    assert select.select([proc.stdout], [], [], 8)[0] and proc.stdout.readline().strip() == expected


with TemporaryDirectory(prefix="sf-guard-") as tmp:
    home = Path(tmp)
    data = home / "state"
    env = dict(HOME=tmp, TMPDIR=tmp, PATH="/usr/bin:/bin", SF_GUARD_FIXTURE="1",
               SINGLEFLIGHT_HOME=str(data), SINGLEFLIGHT_NO_DISCOVERY="1")
    run(TESTS, "unavailable")
    assert not data.exists()
    run(CLI, "init")
    config = data / "config.toml"
    config.write_text("[behavior]\noverride_delay_seconds = 0\n")
    print(run(TESTS, "policy").stdout, end="")
    mock = home / "claude"
    mock.write_text("#!/bin/sh\necho ready\nread -r line\n")
    mock.chmod(0o700)
    for operation in ["hold", "release"]:
        with start(TESTS, operation) as observer:
            try:
                ready(observer, "allowed")
                slot, = sessions()
                assert slot["name"] == "OpenCode for Mac" and slot["desktop"] and not slot["browser"]
                assert run(CLI, "run", "--", mock, check=False).returncode == 75
                if operation == "release":
                    run(CLI, "release", slot["id"])
                assert observer.poll() is None
            finally:
                observer.communicate("\n", timeout=8)
            assert observer.returncode == 0
        assert not sessions()
    config.write_text("[behavior]\nallow_override=false\n[privacy]\nanalytics=true\n")
    with start(CLI, "run", "--", mock) as agent:
        try:
            ready(agent, "ready")
            run(TESTS, "blocked")
            slot, = sessions()
            assert slot["name"] == "Claude Code" and agent.poll() is None
            assert json.loads(run(CLI, "stats", "--json").stdout)["total"]["attempted_switches"] == 1
            raw = (data / "state.json").read_text()
            assert all(thing not in raw for thing in ("PRIVATE", "prompt-textarea", "send-button", "mac_claude"))
        finally:
            agent.communicate("\n", timeout=8)
    assert not sessions()
    config.write_text("[applications]\nopencode=false\n")
    run(TESTS, "disabled")
    config.write_text("")
    run(CLI, "disable")
    run(TESTS, "disabled")
    run(CLI, "uninstall", "--purge")
    run(TESTS, "unavailable")
    assert not data.exists()
    print("ok · guard ↔ CLI, one attempt across 15 polls, release, crash recovery, privacy, disable and purge")
