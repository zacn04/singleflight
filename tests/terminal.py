"""Black-box checks. No real agents, network, login files, or browser profiles."""
import base64
import concurrent.futures
import csv
import fcntl
import hashlib
import io
import json
import os
from pathlib import Path
import pty
import re
import select
import shutil
import signal
import stat
import struct
import subprocess
import sys
import tempfile
import time
import unittest

ROOT = Path(__file__).resolve().parents[1]
BINARY = ROOT / "bin" / "singleflight"
MOCK = """#!/usr/bin/env python3
import json, os, sys
report = dict(args=sys.argv[1:], pid=os.getpid(), cwd=os.getcwd(),
              tty=[os.isatty(i) for i in (0,1,2)], env=os.environ['FIXTURE'])
if 'PROBE_SESSION' in os.environ: report['run'] = os.getenv('SINGLEFLIGHT_RUN')
print(json.dumps(report), flush=True)
if 'hold' in sys.argv: sys.stdin.readline()
if 'fail' in sys.argv: sys.exit(42)
"""


class Terminal(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.home = Path(tmp.name).resolve()
        self.state = self.home / ".config" / "singleflight"
        tools = self.home / "mock bin"
        tools.mkdir()
        for name in ["claude", "codex", "opencode", "opencode2"]:
            exe = tools / name
            exe.write_text(MOCK)
            exe.chmod(0o700)
        self.env = dict(HOME=str(self.home), ZDOTDIR=str(self.home), SINGLEFLIGHT_NO_DISCOVERY="1",
                        PATH=os.pathsep.join(map(str, [tools, BINARY.parent,
                            Path(sys.executable).parent, "/usr/bin", "/bin"])),
                        FIXTURE="preserve me", TERM="dumb", LC_ALL="C")
        self.cwd = self.home / "working folder"
        self.cwd.mkdir()
        self.rc = self.home / ".zshrc"
        self.rc.write_bytes(b"# fixture only\n")
        self.kwargs = dict(cwd=self.cwd, env=self.env)

    def cli(self, *args, code=0):
        res = subprocess.run([BINARY, *args], timeout=8, capture_output=True,
                             text=True, **self.kwargs)
        self.assertEqual(res.returncode, code, res)
        return res

    def status(self):
        return json.loads(self.cli("status", "--json").stdout)

    def start(self, tool="claude", *args):
        proc = subprocess.Popen([BINARY, "run", "--", tool, "hold", *args],
                                stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                stderr=subprocess.PIPE, **self.kwargs)
        self.addCleanup(self.finish, proc)
        ready = select.select([proc.stdout], [], [], 8)[0]
        self.assertTrue(ready, "agent startup timed out")
        return proc, proc.stdout.readline()

    @staticmethod
    def finish(proc):
        if proc.poll() is None:
            proc.kill()  # Only this disposable test child.
        proc.communicate(timeout=5)

    def tty(self, cmd):
        master, slave = pty.openpty()
        self.addCleanup(os.close, master)
        try:
            proc = subprocess.Popen(cmd, stdin=slave, stdout=slave,
                                    stderr=slave, **self.kwargs)
        finally:
            os.close(slave)
        self.addCleanup(self.finish, proc)
        return proc, master

    def until(self, fd, marker):
        data = b""
        deadline = time.monotonic() + 8
        while marker not in data:
            ready = select.select([fd], [], [], max(0, deadline - time.monotonic()))[0]
            self.assertTrue(ready, data)
            try:
                chunk = os.read(fd, 8192)
                if not chunk:
                    self.fail(f"terminal EOF before {marker!r}: {data!r}")
                data += chunk
            except OSError:
                self.fail(f"terminal closed before {marker!r}: {data!r}")
        return data.decode()

    def already_open(self, name, raw=True):
        # Use a harmless real executable with the requested kernel name.
        # Give it a private foreground tty before starting singleflight.
        tool = self.home / name
        tool.parent.mkdir(parents=True, exist_ok=True)
        mock = """
#include <sys/ioctl.h>
#include <termios.h>
#include <unistd.h>
int main(int argc, char **argv) {
    struct termios t;
    if (ioctl(0, TIOCSCTTY, 0) || tcgetattr(0, &t)) return 2;
    if (argv[1][0] == 'r') cfmakeraw(&t);
    if (tcsetattr(0, TCSANOW, &t)) return 3;
    write(1, "start", 5);
    char c;
    while (read(0, &c, 1) == 1) write(1, &c, 1);
    return 0;
}
"""
        subprocess.run(["cc", "-x", "c", "-", "-o", tool], input=mock, text=True, check=True, timeout=30)
        master, slave = pty.openpty()
        self.addCleanup(os.close, master)
        try:
            proc = subprocess.Popen([tool, "raw" if raw else "line", "PRIVATE_ARG"],
                                    stdin=slave, stdout=slave, stderr=slave, start_new_session=True, **self.kwargs)
        finally:
            os.close(slave)
        self.addCleanup(self.finish, proc)
        self.until(master, b"start")
        os.write(master, b"PRIVATE_TEST_DRAFT\n")
        self.until(master, b"PRIVATE_TEST_DRAFT")
        return proc, master

    def test_discover_existing_terminal_jobs(self):
        del self.env["SINGLEFLIGHT_NO_DISCOVERY"]
        # Keep this test independent of any other jobs on a contributor's machine.
        first, fd = self.already_open(".local/share/claude/versions/9.8.765")
        second, _ = self.already_open("opencode.exe")
        batch, _ = self.already_open("codex", raw=False)
        unrelated, _ = self.already_open("editor")
        self.cli("init")

        def claims():
            ledger = json.loads((self.state / "state.json").read_text())
            return {a["pid"]: a["id"] for a in ledger.get("sessions", [])
                    if a.get("pid") in {first.pid, second.pid, batch.pid, unrelated.pid}}

        by_pid = claims()
        self.assertEqual(set(by_pid), {first.pid, second.pid})
        self.assertIn("Open terminals  on", self.cli("doctor").stdout)
        self.cli("run", "--", "codex", code=75)
        self.cli("run", "--", "codex", "exec", "batch")
        self.assertEqual(by_pid, claims())
        self.cli("release", by_pid[first.pid])
        self.assertEqual(self.status()["available"], 0)
        self.assertEqual(claims(), {second.pid: by_pid[second.pid]})
        os.write(fd, b"still interactive\n")
        self.until(fd, b"still interactive")
        second.kill()
        second.wait(timeout=4)
        self.status()
        self.assertEqual(claims(), {})
        for f in self.state.iterdir():
            self.assertEqual(stat.S_IMODE(f.stat().st_mode), 0o600)
            self.assertNotIn(b"PRIVATE_TEST_DRAFT", f.read_bytes())
            self.assertNotIn(b"PRIVATE_ARG", f.read_bytes())
            self.assertNotIn(b"9.8.765", f.read_bytes())
        self.cli("uninstall", "--purge")
        self.assertFalse(self.state.exists())
        self.assertIsNone(first.poll())
        self.assertIsNone(batch.poll())
        self.assertIsNone(unrelated.poll())

    def test_browser_discovers_agent_without_prior_status(self):
        del self.env["SINGLEFLIGHT_NO_DISCOVERY"]
        self.cli("init")
        proc, _ = self.already_open("codex")
        manifest = json.loads((ROOT / "extension/manifest.json").read_text())
        digest = hashlib.sha256(base64.b64decode(manifest["key"])).hexdigest()
        ident = "".join(chr(97 + int(ch, 16)) for ch in digest[:32])
        payload = json.dumps(dict(op="acquire", app="chatgpt",
                                  owner="a" * 32, key="c" + "b" * 32)).encode()
        raw = subprocess.check_output([BINARY, "chrome-extension://" + ident + "/"],
                                      input=struct.pack("=I", len(payload)) + payload, timeout=5, **self.kwargs)
        reply = json.loads(raw[4:])
        self.assertEqual(reply["state"], "blocked")
        ledger = json.loads((self.state / "state.json").read_text())
        owned = {a["id"] for a in ledger["sessions"] if a.get("pid") == proc.pid}
        self.assertEqual(len(owned), 1)
        self.assertTrue(owned.issubset({a["id"] for a in reply["sessions"]}))
        self.assertNotIn(b'"pid"', raw)
        self.assertNotIn(b"PRIVATE_TEST_DRAFT", raw)
        self.assertIsNone(proc.poll())

    def test_independent_processes_race(self):
        with concurrent.futures.ThreadPoolExecutor(max_workers=12) as pool:
            launches = list(pool.map(self.start, ["codex", "opencode", "claude"] * 4))
        winners = [p for p, data in launches if data]
        self.assertEqual(len(winners), 1)
        for p, data in launches:
            if not data:
                self.assertEqual(p.wait(timeout=3), 75)
                self.assertIn(b"in flight", p.stderr.read())
        self.assertEqual(len(self.status()["sessions"]), 1)
        winners[0].kill()
        winners[0].wait(timeout=4)
        self.assertEqual(self.status()["available"], 1)
        self.cli("run", "--", "opencode")

    def test_native_and_cli_contend_for_the_same_transaction(self):
        self.cli("init")
        manifest = json.loads((ROOT / "extension/manifest.json").read_text())
        digest = hashlib.sha256(base64.b64decode(manifest["key"])).hexdigest()
        ident = "".join(chr(97 + int(ch, 16)) for ch in digest[:32])
        source = "chrome-extension://" + ident + "/"
        payload = json.dumps(dict(op="acquire", app="chatgpt",
                                  owner="a" * 32, key="c" + "b" * 32)).encode()
        # Hold the coordinator lock until both processes are poised to claim.
        fd = os.open(self.state, os.O_RDONLY)
        try:
            fcntl.flock(fd, fcntl.LOCK_EX)
            native = subprocess.Popen([BINARY, source], stdin=subprocess.PIPE,
                                      stdout=subprocess.PIPE, stderr=subprocess.PIPE, **self.kwargs)
            self.addCleanup(self.finish, native)
            native.stdin.write(struct.pack("=I", len(payload)) + payload)
            native.stdin.flush()
            agent = subprocess.Popen([BINARY, "run", "--", "codex", "hold"],
                                     stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                     stderr=subprocess.PIPE, **self.kwargs)
            self.addCleanup(self.finish, agent)
            time.sleep(.10)
            self.assertIsNone(native.poll())
            self.assertIsNone(agent.poll())
        finally:
            os.close(fd)
        reply, errors = native.communicate(timeout=4)
        self.assertEqual(native.returncode, 0, errors)
        self.assertEqual(struct.unpack("=I", reply[:4])[0], len(reply) - 4)
        result = json.loads(reply[4:])["state"]
        self.assertIn(result, ["allowed", "blocked"])
        self.assertTrue(select.select([agent.stdout], [], [], 5)[0])
        ran = bool(agent.stdout.readline())
        self.assertNotEqual(ran, result == "allowed")
        self.assertEqual(len(self.status()["sessions"]), 1)
        if not ran:
            self.assertEqual(agent.wait(timeout=4), 75)

    def test_exec_identity_environment_and_privacy(self):
        proc, line = self.start("claude", "two words", "", "*", "--", "secret-prompt")
        self.assertTrue(line)
        v = json.loads(line)
        self.assertEqual(v, dict(pid=proc.pid, cwd=str(self.cwd),
                         tty=[False]*3, env="preserve me",
                         args=["hold", "two words", "", "*", "--", "secret-prompt"]))
        self.assertEqual(self.status()["available"], 0)
        for file in self.state.iterdir():
            self.assertEqual(stat.S_IMODE(file.stat().st_mode), 0o600)
            for secret in [b"secret-prompt", b"preserve me", b"working folder"]:
                self.assertNotIn(secret, file.read_bytes())
        self.assertEqual(stat.S_IMODE(self.state.stat().st_mode), 0o700)
        proc.send_signal(signal.SIGTERM)
        self.assertEqual(proc.wait(timeout=4), -signal.SIGTERM)
        self.cli("run", "--", "codex", "fail", code=42)
        self.assertEqual(self.status()["available"], 1)

    def test_utility_bypass_and_unrelated_shell(self):
        proc, line = self.start()
        self.assertTrue(line)
        for args in [["codex", "exec", "unattended"], ["codex", "--help"],
                     ["claude", "-p", "batch"], ["opencode", "run", "batch"]]:
            self.assertEqual(json.loads(self.cli("run", "--", *args).stdout)["args"], args[1:])
        self.cli("run", "--", "codex", "resume", code=75)
        self.cli("run", "--", "opencode", "mini", code=75)
        res = subprocess.run(["/bin/sh", "-c", "printf usable"], timeout=3,
                             stdout=subprocess.PIPE, **self.kwargs)
        self.assertEqual(res.stdout, b"usable")
        self.assertIsNone(proc.poll())

    @unittest.skipUnless(shutil.which("zsh"), "requires zsh")
    def test_zsh_interactive_and_piped(self):
        hook = 'eval "$(singleflight shell zsh)"'
        zsh = shutil.which("zsh")
        proc, fd = self.tty([zsh, "-dfi", "-c", hook + '; claude "a b" hold'])
        report = self.until(fd, b"preserve me")
        self.assertIn('"tty": [true, true, true]', report)
        self.assertIn('"a b"', report)
        self.assertEqual(self.status()["available"], 0)
        second, other = self.tty([zsh, "-dfi", "-c", hook + '; codex'])
        self.until(other, b"Save idea")
        os.write(other, b"p\n")
        self.until(other, b"Idea")
        os.write(other, b"Check the proof\n")
        self.until(other, b"Saved locally")
        self.assertEqual(second.wait(timeout=4), 75)
        self.assertIn("Check the proof", self.cli("ideas").stdout)
        res = subprocess.run([zsh, "-dfi", "-c", hook + '; printf ok | codex'],
                             capture_output=True, timeout=4, **self.kwargs)
        self.assertEqual(res.returncode, 0, res)
        self.assertIn(b"preserve me", res.stdout)
        os.write(fd, b"\n")
        self.assertEqual(proc.wait(timeout=4), 0)
        self.assertEqual(self.rc.read_bytes(), b"# fixture only\n")

    @unittest.skipUnless(shutil.which("zsh"), "requires zsh")
    def test_opencode2_uses_opencode_slot_and_preserves_argv(self):
        hook = 'eval "$(singleflight shell zsh)"'
        zsh = shutil.which("zsh")
        proc, fd = self.tty([zsh, "-dfi", "-c", hook + '; opencode2 mini "a b" hold'])
        report = self.until(fd, b"preserve me")
        self.assertIn('"args": ["mini", "a b", "hold"]', report)
        self.assertIn('"tty": [true, true, true]', report)
        claim, = self.status()["sessions"]
        self.assertEqual(claim["name"], "OpenCode")
        for name in ["opencode", "opencode2", "codex", "claude"]:
            self.cli("run", "--", name, code=75)
        for args in [["models"], ["--version"], ["run", "fixture"]]:
            result = self.cli("run", "--", "opencode2", *args)
            self.assertEqual(json.loads(result.stdout)["args"], args)
        self.assertIsNone(proc.poll())
        os.write(fd, b"\n")
        self.assertEqual(proc.wait(timeout=4), 0)
        self.assertEqual(self.status()["available"], 1)
        self.cli("init")
        (self.state / "config.toml").write_text("[applications]\nopencode = false\n")
        self.start("codex")
        self.cli("run", "--", "opencode2", "mini")

    @unittest.skipUnless(shutil.which("zsh"), "requires zsh")
    def test_hook_respects_existing_functions_and_aliases(self):
        cmd = (
            'function codex { print -r -- own-function; }; '
            'alias claude="print -r -- own-alias"; '
            'alias opencode2="print -r -- original-alias"; '
            'eval "$(singleflight shell zsh)"; '
            'eval "claude"; codex; eval "opencode2"'
        )
        result = subprocess.run([shutil.which("zsh"), "-dfi", "-c", cmd],
                                timeout=5, capture_output=True, text=True, **self.kwargs)
        self.assertEqual(result.returncode, 0, result)
        self.assertEqual(result.stdout.splitlines(), ["own-alias", "own-function", "original-alias"])
        self.assertFalse(self.state.exists())

    def test_delayed_override_does_not_evict(self):
        self.cli("init")
        path = self.state / "config.toml"
        path.write_text(path.read_text().replace("seconds = 60", "seconds = 1"))
        first, msg = self.start()
        self.assertTrue(msg)
        second, fd = self.tty([BINARY, "run", "--", "codex", "hold"])
        self.until(fd, b"Override after")
        start = time.monotonic()
        os.write(fd, b"o\n")
        self.until(fd, b"[y/N]")
        self.assertGreaterEqual(time.monotonic() - start, .95)
        os.write(fd, b"y\n")
        self.until(fd, b"preserve me")
        sessions = self.status()["sessions"]
        self.assertEqual(len(sessions), 2)
        self.assertTrue(sessions[1]["override"])
        self.cli("release", sessions[0]["id"])
        self.assertIsNone(first.poll())
        self.assertIsNone(second.poll())
        self.cli("disable")
        self.assertFalse(self.status()["sessions"])
        self.cli("enable")
        self.assertIsNone(first.poll())
        self.assertIsNone(second.poll())

    def test_park_prompt_does_not_require_an_argument(self):
        proc, fd = self.tty([BINARY, "park"])
        self.until(fd, b"Idea")
        os.write(fd, b"Test alternate assumptions\n")
        self.assertEqual(proc.wait(timeout=4), 0)
        self.assertIn("Test alternate assumptions", self.cli("ideas").stdout)

    def test_ideas_config_and_focus(self):
        self.cli("init")
        self.assertIn("analytics = false", self.cli("config").stdout)
        self.cli("park", "Investigate reward variance")
        idea = json.loads((self.state / "ideas.json").read_text())[0]
        self.cli("ideas", "done", idea["id"])
        self.assertIn("[x]", self.cli("ideas").stdout)
        self.cli("ideas", "reopen", idea["id"])
        self.assertIn("[ ]", self.cli("ideas").stdout)
        self.cli("ideas", "delete", idea["id"])
        self.assertNotIn("variance", self.cli("ideas").stdout)
        self.cli("focus", "60m")
        self.assertGreater(self.status()["focus_seconds"], 3500)
        self.cli("focus", "off")
        self.assertNotIn("focus_seconds", self.status())
        self.assertNotIn("events", json.loads((self.state / "state.json").read_text()))

    def test_stats_exports(self):
        self.cli("init")
        path = self.state / "config.toml"
        path.write_text("[privacy]\nanalytics=true\n")
        proc, msg = self.start()
        self.assertTrue(msg)
        self.cli("run", "--", "codex", code=75)
        proc.communicate(b"\n", timeout=3)
        stats = json.loads(self.cli("stats", "--json").stdout)
        self.assertEqual(stats["total"]["attempted_switches"], 1)
        self.assertEqual(stats["total"]["ended"], 1)
        rows = list(csv.DictReader(io.StringIO(self.cli("stats", "--csv").stdout)))
        self.assertEqual(len(rows), 3)
        self.assertEqual(rows[0]["ended"], "1")
        self.cli("stats", "--clear")
        self.assertNotIn("events", json.loads((self.state / "state.json").read_text()))

    def test_activity_privacy_and_exports(self):
        self.cli("init")
        self.assertEqual(json.loads(self.cli("activity", "--json").stdout), [])
        self.cli("activity", "on")
        proc, _ = self.start()
        self.cli("run", "--", "opencode", "PRIVATE", code=75)
        self.cli("park", "PRIVATE idea")
        records = self.cli("activity", "--json").stdout
        self.assertNotIn("PRIVATE", records)
        self.assertEqual([e["action"] for e in json.loads(records)], ["park", "launch", "start"])
        rows = list(csv.DictReader(io.StringIO(self.cli("activity", "--csv").stdout)))
        self.assertEqual(rows[1]["target"], "OpenCode")
        self.assertEqual(rows[1]["active"], "Claude Code")
        self.assertNotIn("OpenCode", self.cli("stats", "--json").stdout)
        self.assertNotIn("PRIVATE", (self.state / "state.json").read_text())
        self.cli("activity", "off")
        self.cli("run", "--", "codex", code=75)
        self.assertEqual(records, self.cli("activity", "--json").stdout)
        self.cli("stats", "--clear")
        self.assertEqual(json.loads(self.cli("activity", "--json").stdout), [])
        self.assertIn("PRIVATE idea", self.cli("ideas").stdout)
        self.assertIsNone(proc.poll())
        proc.communicate(b"\n", timeout=3)

    def test_observer_records_exit_without_next_invocation(self):
        self.cli("init")
        (self.state / "config.toml").write_text("[privacy]\nanalytics=true\n")
        proc, message = self.start()
        self.assertTrue(message)
        time.sleep(.15)  # let the optional observer detach
        proc.communicate(b"\n", timeout=3)
        deadline = time.monotonic() + 4
        while time.monotonic() < deadline:
            state = json.loads((self.state / "state.json").read_text())
            if not state.get("sessions"):
                break
            time.sleep(.1)
        self.assertFalse(state.get("sessions"))
        self.assertEqual(state["events"][-1]["event"], "end")
        self.assertGreater(state["events"][-1]["duration_ms"], 0)

    def test_pause_and_resume_keeps_the_same_slot(self):
        proc, message = self.start()
        self.assertTrue(message)
        ident = self.status()["sessions"][0]["id"]
        proc.send_signal(signal.SIGSTOP)
        self.cli("run", "--", "codex", code=75)
        self.assertEqual(self.status()["sessions"][0]["id"], ident)
        proc.send_signal(signal.SIGCONT)
        proc.communicate(b"\n", timeout=3)
        self.assertEqual(self.status()["available"], 1)

    def test_disabled_and_damaged_config_recovery(self):
        self.cli("init")
        self.cli("disable")
        proc, message = self.start()
        self.assertTrue(message)
        self.assertFalse(self.status()["sessions"])
        self.cli("enable")
        self.assertEqual(self.status()["available"], 1)
        (self.state / "config.toml").write_text("malformed = [")
        result = self.cli("run", "--", "codex", code=1)
        self.assertIn("doctor", result.stderr)
        self.assertFalse(result.stdout)
        self.cli("run", "--", "claude", "--version")
        self.cli("park", "still available")
        self.assertIsNone(proc.poll())

    def test_exec_failure_releases_the_slot(self):
        broken = self.home / "unlaunchable" / "codex"
        broken.parent.mkdir()
        broken.write_text("#!/no/such/interpreter\n")
        broken.chmod(0o700)
        self.cli("run", "--", str(broken), code=126)
        self.assertEqual(self.status()["available"], 1)
        self.cli("run", "--", str(self.home / "codex"), code=127)

    def test_install_uninstall(self):
        before = set(self.home.rglob("*"))
        self.cli("init", "--browser", "chromium")
        self.cli("init", "--browser", "chromium")
        files = list(self.home.rglob("org.singleflight.host.json"))
        self.assertEqual(len(files), 1)
        manifest = json.loads(files[0].read_text())
        self.assertEqual(manifest["path"], str(BINARY))
        self.assertEqual(len(manifest["allowed_origins"]), 1)
        self.assertNotIn("*", manifest["allowed_origins"][0])
        self.cli("doctor")
        self.cli("park", "keep this")
        self.cli("uninstall")
        self.assertFalse(files[0].exists())
        self.assertIn("keep this", self.cli("ideas").stdout)
        self.cli("uninstall", "--purge")
        self.cli("uninstall", "--purge")
        self.assertFalse(self.state.exists())
        self.assertEqual(set(self.home.rglob("*")), before)
        self.assertEqual(self.rc.read_bytes(), b"# fixture only\n")

    def test_per_conversation_hooks_block_only_new_work(self):
        before = set(self.home.rglob("*"))
        self.env["PROBE_SESSION"] = "1"
        self.cli("init")
        (self.state / "config.toml").write_text("[behavior]\noverride_delay_seconds=0\n")
        for tool in ["claude", "codex", "opencode", "opencode2"]:
            self.cli("sessions", "enable", tool)
            proc, line = self.start(tool, "two words", "", "--", "literal")
            report = json.loads(line)
            self.assertTrue(report["run"])
            args = report["args"]
            self.assertEqual(args[-5:], ["hold", "two words", "", "--", "literal"])
            if tool == "claude":
                self.assertEqual(args[0], "--settings")
                hooks = json.loads(Path(args[1]).read_text())["hooks"]
            elif tool == "codex":
                self.assertEqual(args[0], "--no-daemon")
                hooks = json.loads((self.home / ".codex/hooks.json").read_text())["hooks"]
            else:
                self.assertEqual(len(args), 5)

            def event(name, session, source="", wrapped=True, agent_id=""):
                # Execute the real registered command, including Codex's static
                # shell conditional, with a disposable vendor event on stdin.
                if tool.startswith("opencode"):
                    cmd = [BINARY, "_hook", "opencode"]
                else:
                    command = hooks[name][0]["hooks"][0]
                    if "args" in command:
                        cmd = [command["command"], *command["args"]]
                    else:
                        cmd = ["/bin/sh", "-c", command["command"]]
                payload = json.dumps(dict(hook_event_name=name, source=source, agent_id=agent_id,
                    session_id=session, session_title="PRIVATE_TITLE", prompt="SECRET_INPUT" * 12000,
                    transcript_path="/PRIVATE_PATH", tool_input={"api_key": "TEST_ONLY_KEY"}))
                env = self.env.copy()
                if wrapped:
                    env["SINGLEFLIGHT_RUN"] = report["run"]
                res = subprocess.run(cmd, cwd=self.cwd, env=env, input=payload,
                                     text=True, capture_output=True, timeout=5)
                self.assertEqual(res.returncode, 0, res.stderr)
                self.assertEqual(res.stderr, "")
                self.assertNotIn("SECRET_INPUT", res.stdout)
                return json.loads(res.stdout or "{}")

            self.assertEqual(event("SessionStart", "ignored", wrapped=False), {})
            self.assertEqual(event("SessionStart", "PRIVATE_FIRST", "startup"), {})
            first = self.status()["sessions"][0]["id"]
            self.assertEqual(event("SessionStart", "PRIVATE_COMPACT", "compact"), {})
            if tool.startswith("opencode"):
                denied = event("NewSession", "")
            else:
                warning = event("SessionStart", "PRIVATE_NEXT", "fork")
                self.assertIn("systemMessage", warning)
                self.assertNotIn("decision", warning)
                denied = event("UserPromptSubmit", "PRIVATE_NEXT")
                if tool == "claude":
                    self.assertEqual(event("UserPromptExpansion", "PRIVATE_NEXT")["decision"], "block")
                    self.assertEqual(event("UserPromptSubmit", "PRIVATE_CHILD", agent_id="child"), {})
            self.assertEqual(denied["decision"], "block")
            self.assertEqual(event("UserPromptSubmit", "PRIVATE_FIRST"), {})
            self.assertEqual(self.status()["sessions"][0]["id"], first)
            self.assertEqual(len(self.status()["sessions"]), 1)
            code = re.search(r"singleflight override ([a-f0-9]{12})", denied["reason"])[1]
            self.cli("override", code)
            self.cli("override", code, code=1)
            self.assertEqual(event("SessionStart", "PRIVATE_NEXT", "resume"), {})
            self.assertEqual(event("UserPromptSubmit", "PRIVATE_NEXT"), {})
            self.assertEqual(event("SessionStart", "PRIVATE_FIRST", "resume"), {})
            self.assertEqual(len(self.status()["sessions"]), 2)
            self.assertIsNone(proc.poll())
            for path in self.state.iterdir():
                data = path.read_text()
                for private in ["SECRET_INPUT", "PRIVATE_", "TEST_ONLY_KEY", report["run"]]:
                    self.assertNotIn(private, data)
            proc.kill()  # Disposable fixture process, never a real agent.
            proc.wait(timeout=4)
            self.assertEqual(self.status()["available"], 1)
            self.assertEqual(event("UserPromptSubmit", "late-event"), {})
        self.assertIn("/hooks", self.cli("sessions", "status").stdout)
        self.cli("uninstall", "--purge")
        self.assertEqual(set(self.home.rglob("*")), before)

    def test_session_integrations_leave_batch_commands_and_user_settings_alone(self):
        self.env["PROBE_SESSION"] = "1"
        for tool in ["claude", "codex", "opencode"]:
            self.cli("sessions", "enable", tool)
        for tool, args in [("claude", ["-p", "batch"]), ("claude", ["--init-only"]),
                           ("codex", ["exec", "batch"]), ("opencode", ["api", "session", "list"]),
                           ("opencode2", ["run", "batch"]), ("claude", ["--settings", "custom.json"]),
                           ("codex", ["--remote", "ws://localhost"]), ("codex", ["agents"])]:
            result = json.loads(self.cli("run", "--", tool, *args).stdout)
            self.assertIsNone(result["run"])
            self.assertEqual(result["args"], args)
        self.cli("sessions", "disable", "claude")
        self.assertIsNone(json.loads(self.cli("run", "--", "claude").stdout)["run"])
        self.cli("disable")
        self.assertIsNone(json.loads(self.cli("run", "--", "opencode").stdout)["run"])

    def test_foreign_manifest_is_preserved(self):
        self.cli("init", "--browser", "chrome")
        file = next(self.home.rglob("org.singleflight.host.json"))
        file.write_text("user supplied")
        self.cli("init", "--browser", "chrome", code=1)
        self.cli("uninstall", "--purge", code=1)
        self.assertEqual(file.read_text(), "user supplied")


if __name__ == "__main__":
    unittest.main(verbosity=2)
