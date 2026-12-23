"""Optional compatibility checks for installed CLIs. No user profile or model turns."""
import argparse
import fcntl
from http.server import BaseHTTPRequestHandler, HTTPServer
import json
import os
from pathlib import Path
import pty
import re
import select
import shutil
import struct
import subprocess
import tempfile
import termios
import threading
import time

SF = Path(__file__).resolve().parents[1] / "bin/singleflight"


def environment(home):
    return {
        "HOME": str(home), "TMPDIR": str(home), "TERM": "xterm-256color", "LANG": "en_US.UTF-8",
        "SINGLEFLIGHT_NO_DISCOVERY": "1",
        "PATH": os.pathsep.join([str(SF.parent), str(Path(shutil.which("node") or "/usr/bin/node").parent),
                                 "/usr/bin", "/bin", "/usr/sbin"]),
        "XDG_DATA_HOME": str(home / ".local/share"), "XDG_CONFIG_HOME": str(home / ".config"),
        "XDG_STATE_HOME": str(home / ".local/state"), "XDG_CACHE_HOME": str(home / ".cache"),
        "CODEX_HOME": str(home / ".codex"), "CLAUDE_CONFIG_DIR": str(home / ".claude"),
        "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1", "DISABLE_AUTOUPDATER": "1",
        "OPENCODE_DISABLE_AUTOUPDATE": "1", "OPENCODE_DISABLE_MODELS_FETCH": "1",
        "HTTP_PROXY": "http://127.0.0.1:1", "HTTPS_PROXY": "http://127.0.0.1:1",
        "NO_PROXY": "127.0.0.1,localhost"
    }


def claude(home, tool, opts, sf):
    # --init-only normally bypasses singleflight. This fixture front end
    # captures the reservation then execs the real CLI in setup-only mode.
    script = home / "claude"
    script.write_text('''#!/bin/sh
cp "$HOME/.config/singleflight/state.json" "$HOME/before.json" || exit 1
exec "$FIXTURE_TOOL" --init-only "$@"
''')
    script.chmod(0o700)
    opts["env"]["FIXTURE_TOOL"] = tool
    sf("run", "--", str(script))

    def slot(path):
        return json.loads(path.read_text())["sessions"][0]["id"]

    assert slot(home / "before.json") != slot(home / ".config/singleflight/state.json")
    assert not json.loads(sf("status", "--json"))["sessions"]
    print("Claude Code • real SessionStart, reservation promotion and exit")


class OfflineEndpoint(BaseHTTPRequestHandler):
    """Count attempts. Never log headers, bodies or paths. No upstream."""
    def log_message(self, *args):
        pass

    def do_POST(self):
        if self.path.split("?")[0].endswith("/messages"):
            self.server.attempts += 1
        self.send_response(400)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(b'{"type":"error","error":{"type":"invalid_request_error","message":"local fixture"}}')


def claude_submit(home, tool, opts, sf):
    # A synthetic front end pre-binds the current process to the first ID.
    # Test print mode under this fixture only. Ordinary -p bypasses admission.
    script = home / "claude"
    script.write_text('''#!/bin/sh
printf '%s' '{"hook_event_name":"SessionStart","session_id":"00000000-0000-4000-8000-000000000001"}' | singleflight _hook claude
exec "$FIXTURE_TOOL" "$@" --print --no-session-persistence --strict-mcp-config --tools "" --session-id "$FIXTURE_ID" "singleflight fixture"
''')
    script.chmod(0o700)
    env = opts["env"]
    with HTTPServer(("127.0.0.1", 0), OfflineEndpoint) as server:
        env.update(FIXTURE_TOOL=tool, ANTHROPIC_BASE_URL=f"http://127.0.0.1:{server.server_port}",
                   ANTHROPIC_API_KEY="dummy-local-fixture", CLAUDE_CODE_SKIP_PROMPT_HISTORY="1")
        threading.Thread(target=server.serve_forever, daemon=True).start()
        try:
            for num in [2, 1]:
                server.attempts = 0
                env["FIXTURE_ID"] = "00000000-0000-4000-8000-00000000000" + str(num)
                run = subprocess.run([SF, "run", "--", script], stdin=subprocess.DEVNULL,
                                     capture_output=True, text=True, timeout=25, **opts)
                if num == 2:
                    assert server.attempts == 0 and "already have something in flight" in run.stdout
                else:
                    assert server.attempts > 0 and "local fixture" in run.stdout
                assert not json.loads(sf("status", "--json"))["sessions"]
        finally:
            server.shutdown()
    print("Claude Code • only the original session reached the local mock endpoint")


def codex(home, tool, opts, sf):
    # Discover registrations without trusting them or starting a thread.
    with subprocess.Popen([tool, "app-server", "--listen", "stdio://"], stdin=subprocess.PIPE,
                          stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, bufsize=0, **opts) as server:
        def rpc(method, params, request_id=None):
            message = {"method": method, "params": params}
            if request_id:
                message["id"] = request_id
            server.stdin.write((json.dumps(message) + "\n").encode())
            if request_id:
                while select.select([server.stdout], [], [], 6)[0]:
                    line = server.stdout.readline()
                    if not line:
                        break
                    reply = json.loads(line)
                    if reply.get("id") == request_id:
                        return reply["result"]
                raise AssertionError("Codex did not answer " + method)

        try:
            rpc("initialize", {"clientInfo": {"name": "singleflight_test", "version": "1"},
                               "capabilities": {"experimentalApi": True}}, 1)
            rpc("initialized", {})
            data = rpc("hooks/list", {"cwds": [str(home)]}, 2)["data"][0]
            hooks = [h for h in data["hooks"] if h.get("source") == "user" and "_hook codex" in h.get("command", "")]
            assert {h["eventName"] for h in hooks} == {"sessionStart", "userPromptSubmit"}
            assert all(h["trustStatus"] == "untrusted" and not h["async"] for h in hooks)
            assert not data["errors"]
        finally:
            server.stdin.close()
            try:
                server.wait(timeout=5)
            except subprocess.TimeoutExpired:
                server.terminate()  # Only the temporary server created here.
    print("Codex CLI • both synchronous hooks discovered and awaiting review")


# A second, fixture-only plugin creates blank local sessions. All shortcuts
# invoke real TUI commands or change the selected tab. The draft is never sent.
FIXTURE = """
import { Plugin } from "@opencode/plugin/tui"
import { writeFileSync } from "node:fs"
import { createEffect, createRoot } from "solid-js"
export default Plugin.define({
  id: "fixture",
  setup(ctx) {
    let a, b
    const show = sessionID => ctx.ui.router.navigate({ type: "session", sessionID })
    setTimeout(async () => {
      a = await ctx.client.session.create()
      b = await ctx.client.session.create()
      show(a.id)
    }, 600)
    ctx.keymap.layer(() => ({priority: 2000, commands: [
      {id:"fixture.switch", bind:"ctrl+g", run:() => show(ctx.ui.router.current().sessionID === b.id ? a.id : b.id)},
      {id:"fixture.fork", bind:"ctrl+f", run:() => ctx.keymap.dispatch("session.fork")},
      {id:"fixture.clear", bind:"ctrl+o", run:() => ctx.keymap.dispatch("session.clear")},
    ]}))
    return createRoot(dispose => {
      createEffect(() => {
        const r = ctx.ui.router.current()
        const where = r.type !== "session" ? r.type : r.sessionID === a?.id ? "first" : "second"
        writeFileSync(process.env.HOME + "/location", where + " " + ctx.keymap.mode.current())
      })
      return dispose
    })
  }
})
"""


def opencode(home, tool, opts, sf):
    folder = home / ".config/opencode/plugins/fixture"
    folder.mkdir()
    (folder / "tui.ts").write_text(FIXTURE)
    (home / ".config/singleflight/config.toml").write_text("[behavior]\noverride_delay_seconds=0\n")
    location = home / "location"
    master, slave = pty.openpty()
    fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 41, 134, 0, 0))
    proc = subprocess.Popen([SF, "run", "--", tool, "--standalone"], stdin=slave, stdout=slave,
                            stderr=slave, start_new_session=True, **opts)
    os.close(slave)

    def step(keys, target, marker=""):
        output = b""
        if keys:
            os.write(master, keys)
        end = time.monotonic() + 12
        while time.monotonic() < end and proc.poll() is None:
            if select.select([master], [], [], 0.05)[0]:
                chunk = os.read(master, 65536)
                output += chunk
                if b"\x1b[6n" in chunk:
                    os.write(master, b"\x1b[1;1R")
                if b"\x1b[c" in chunk:
                    os.write(master, b"\x1b[?1;2c")
            if location.exists() and location.read_text() == target:
                text = re.sub(r"\x1b\[[0-9;?!><:=]*[ -/]*[@-~]", "", output.decode(errors="ignore"))
                text = " ".join(text.split())
                if marker in text:
                    return text
        raise AssertionError(f"OpenCode did not reach {target!r} with {marker!r}")

    def slots():
        return json.loads(sf("status", "--json"))["sessions"]

    try:
        step(b"", "first base", "New session")
        first = slots()[0]["id"]
        for keys in [b"\x18n", b"\x06", b"\x0f"]:  # Ctrl-X N, fork, clear
            dialog = step(keys, "first modal", "singleflight override")
            assert "already have something in flight" in dialog
            step(b"\x1b", "first base")
        code = re.search(r"singleflight override ([0-9a-f]{12})", dialog)[1]
        step(b"\x07", "second modal", "in flight")
        step(b"\x1b", "second base")
        step(b"\r", "second modal", "in flight")  # Empty composer stays blocked.
        step(b"\x1b", "second base")
        step(b"\x07", "first base")
        assert [a["id"] for a in slots()] == [first]
        sf("override", code)
        step(b"\x18n", "home base")
        step(b"\x07", "second base")
        step(b"\x07", "first base")
        result = slots()
        assert len(result) == 2 and result[0]["id"] == first and result[1]["override"]
        # No Enter keystrokes after this point. A denied shortcut must
        # leave the composer in place when the reminder is dismissed.
        draft = "UNSENT_SINGLEFLIGHT_DRAFT"
        step(draft.encode(), "first base", draft)
        step(b"\x18n", "first modal", "in flight")
        step(b"\x1b", "first base", draft)
        assert draft not in (home / ".config/singleflight/state.json").read_text()
    finally:
        try:
            if proc.poll() is None:
                os.write(master, b"\x03\x03\x03")
            # Drain the final repaint so a full PTY cannot stall shutdown.
            end = time.monotonic() + 4
            while proc.poll() is None and time.monotonic() < end:
                if select.select([master], [], [], 0.05)[0]:
                    try:
                        if not os.read(master, 65536):
                            break
                    except OSError:
                        break
        finally:
            os.close(master)
            try:
                proc.wait(timeout=3)
            except subprocess.TimeoutExpired:
                proc.kill()  # Only this disposable TUI.
                proc.wait(timeout=5)
    assert not slots()
    print("OpenCode • new, fork, clear, tab switch, Enter guard, return, override, draft and exit")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    checks = {"claude": claude, "codex": codex, "opencode": opencode, "opencode2": opencode}
    parser.add_argument("tools", nargs="+", choices=checks)
    parser.add_argument("--mock-submission", action="store_true",
                        help="also check Claude hook decisions against a loopback-only rejecting endpoint")
    args = parser.parse_args()
    for name in args.tools:
        tool = shutil.which(name)
        if not tool:
            raise SystemExit("Missing executable for " + name)
        with tempfile.TemporaryDirectory(prefix="singleflight-harness-") as directory:
            home = Path(directory).resolve()
            opts = dict(cwd=home, env=environment(home))

            def sf(*args):
                return subprocess.run([SF, *args], text=True, stdin=subprocess.DEVNULL,
                                      stdout=subprocess.PIPE, timeout=20, check=True, **opts).stdout

            sf("init")
            sf("sessions", "enable", name)
            checks[name](home, os.path.abspath(tool), opts, sf)
            if name == "claude" and args.mock_submission:
                claude_submit(home, os.path.abspath(tool), opts, sf)
            sf("uninstall", "--purge")
