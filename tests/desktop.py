"""Test the Swift window controller against actual CLI state in a temporary home."""
from pathlib import Path
import json
import os
import subprocess
import sys
import tempfile

root = Path(__file__).resolve().parents[1]
preview = "--preview" in sys.argv
if preview:
    (root / "test-results").mkdir(exist_ok=True)

with tempfile.TemporaryDirectory() as directory:
    home = Path(directory)
    env = dict(HOME=directory, SINGLEFLIGHT_HOME=str(home / "state"), PATH="/usr/bin:/bin",
               SF_DESKTOP_FIXTURE="1", SINGLEFLIGHT_NO_DISCOVERY="1", LANG="en_US.UTF-8")
    sf = root / "bin/singleflight"
    subprocess.run([sf, "init"], env=env, check=True, stdout=subprocess.DEVNULL)
    tool = home / "claude"
    tool.write_text("#!/bin/sh\nprintf ready\nread -r exit_now\n")
    tool.chmod(0o700)
    with subprocess.Popen([sf, "run", "--", tool], env=env, stdin=subprocess.PIPE, stdout=subprocess.PIPE) as proc:
        try:
            assert proc.stdout.read(5) == b"ready"
            subprocess.run([root / "bin/desktop/tests", *(["--preview"] if preview else [])],
                           env=env, cwd=root, timeout=35, check=True)
            assert proc.poll() is None
            assert "An unsaved idea" in subprocess.check_output([sf, "ideas"], text=True, env=env)
        finally:
            proc.communicate(input=b"\n", timeout=5)
    subprocess.run([sf, "uninstall", "--purge"], env=env, check=True, stdout=subprocess.DEVNULL)
    assert not (home / "state").exists()

    # An ordinary profile under a throwaway HOME. Never open a real browser.
    del env["SINGLEFLIGHT_HOME"]
    env["SINGLEFLIGHT_CLI"] = str(sf)
    folders = subprocess.check_output([root / "bin/desktop/tests", "--browser"], cwd=root,
                                      text=True, env=env, timeout=15).splitlines()
    assert folders == [str(root / "dist/extension")] * 3
    support = home / "Library/Application Support"
    manifests = [support / name / "NativeMessagingHosts/org.singleflight.host.json"
                 for name in ("Google/Chrome", "Chromium", "Google/ChromeForTesting")]
    for path in manifests:
        host = json.loads(path.read_text())
        assert host["allowed_origins"] == ["chrome-extension://pjlpcibldogagaeopckoekgkijklpfmi/"]
        assert host["type"] == "stdio" and host["path"] == str(sf)
        assert path.stat().st_mode & 0o077 == 0
    subprocess.run([sf, "uninstall", "--purge"], env=env, check=True, stdout=subprocess.DEVNULL)
    assert not any(path.exists() for path in manifests)
    assert not (home / ".config/singleflight").exists()
    print("ok · setup buttons, all browser registrations, idempotence and full removal in a temporary home")
