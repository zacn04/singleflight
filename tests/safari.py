"""Exercise the Swift companion against the actual Go ledger with fake tabs."""
import json
import os
from pathlib import Path
import plistlib
import select
import subprocess
from tempfile import TemporaryDirectory

ROOT = Path(__file__).resolve().parents[1]
CLI = ROOT / 'bin/singleflight'
TESTS = ROOT / 'bin/safari/tests'
APP = ROOT / 'dist/singleflight for Safari.app'
INFO = plistlib.loads((APP / "Contents/Info.plist").read_bytes())
assert INFO["CFBundleShortVersionString"] == json.loads((ROOT / "package.json").read_text())["version"]
assert INFO["LSUIElement"] and INFO["NSAppleEventsUsageDescription"]
assert plistlib.loads((ROOT / "macos/Safari.entitlements").read_bytes()) == {
    "com.apple.security.automation.apple-events": True
}


def run(*argv, check=True):
    result = subprocess.run(argv, capture_output=True, text=True, timeout=12, env=env)
    if check and result.returncode:
        raise AssertionError((result.returncode, result.stdout, result.stderr))
    return result


def status():
    return json.loads(run(CLI, 'status', '--json').stdout)['sessions']


def ready(process, expected):
    if not select.select([process.stdout], [], [], 8)[0] or process.stdout.readline().strip() != expected:
        raise AssertionError("Expected " + expected)


with TemporaryDirectory(prefix='sf-safari-') as d:
    home = Path(d)
    data = home / 'state'
    env = dict(HOME=d, PATH='/usr/bin:/bin', SF_FIXTURE='1', TMPDIR=d, SINGLEFLIGHT_HOME=str(data),
               SINGLEFLIGHT_NO_DISCOVERY="1")
    run(TESTS, 'unavailable')
    assert not data.exists()
    run(CLI, 'init')
    (data / 'config.toml').write_text('[behavior]\noverride_delay_seconds = 0\n')
    print(run(TESTS, 'routes').stdout, end='')
    assert 'Check the units' in run(CLI, 'ideas').stdout
    mock = home / 'claude'
    mock.write_text('#!/bin/sh\necho ready\nread -r line\n')
    mock.chmod(0o700)
    for operation in ['hold', 'release']:
        with subprocess.Popen([TESTS, operation], stdout=subprocess.PIPE, stdin=subprocess.PIPE,
                              text=True, env=env) as watcher:
            try:
                ready(watcher, 'allowed')
                claim, = status()
                assert claim['name'] == 'ChatGPT'
                assert run(CLI, 'run', '--', mock, check=False).returncode == 75
                assert all(b'PRIVATE' not in p.read_bytes() and b'chatgpt.com' not in p.read_bytes()
                           for p in data.iterdir() if p.is_file())
                if operation == 'release':
                    run(CLI, 'release', claim['id'])
            finally:
                watcher.communicate('\n', timeout=8)
            assert watcher.returncode == 0
        assert not status()
    with subprocess.Popen([CLI, 'run', '--', mock], stdout=subprocess.PIPE, stdin=subprocess.PIPE,
                          env=env, text=True) as agent:
        try:
            ready(agent, 'ready')
            run(TESTS, 'blocked')
            claim, = status()
            assert claim['name'] == "Claude Code" and agent.poll() is None
        finally:
            agent.communicate('\n', timeout=8)
    assert not status()
    run(CLI, 'disable')
    run(TESTS, 'disabled')
    run(CLI, 'uninstall', '--purge')
    run(TESTS, 'unavailable')
    assert not data.exists()
    print("ok · Swift ↔ Go CLI in both directions, explicit release, disable, purge and offline")
