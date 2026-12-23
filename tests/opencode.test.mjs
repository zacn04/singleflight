import assert from "node:assert/strict"
import { readFileSync } from "node:fs"
import test from "node:test"
import vm from "node:vm"
import ts from "typescript"

// Run the exact embedded plugin with narrow stand-ins for its TUI interfaces.
// No OpenCode installation, server, credential or local process is involved.
const template = readFileSync(new URL("../internal/install/opencode.ts", import.meta.url), "utf8")
const { outputText } = ts.transpileModule(template.replace("__SINGLEFLIGHT_BINARY__", '"/fixture/singleflight"'), {
  compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.CommonJS }
})

function fixture(marker = "opencode:test") {
  const calls = [], alerts = [], notices = [], commands = [], layers = []
  let route = { type: "home" }, effect, first, full = true, offline = false
  const mods = {
    "@opencode/plugin/tui": { Plugin: { define: x => x } },
    "solid-js": {
      createEffect(fn) { effect = fn; fn() },
      createRoot(fn) { return fn(() => { effect = undefined }) },
      createSignal(value) { return [() => value, next => { value = next }] },
      untrack(fn) { fn() }
    },
    "node:child_process": {
      execFileSync(path, args, opts) {
        assert.equal(path, "/fixture/singleflight")
        assert.deepEqual([...args], ["_hook", "opencode"])
        assert.equal(opts.shell, undefined)
        const input = JSON.parse(opts.input)
        assert.deepEqual(Object.keys(input).sort(), ["hook_event_name", "session_id"])
        calls.push(input)
        if (offline) throw Error("unavailable")
        first ??= input.session_id
        if (full && input.session_id !== first) return '{"decision":"block","reason":"in flight"}'
        return "{}"
      }
    }
  }
  const exports = {}
  vm.runInNewContext(outputText, { exports, require: name => mods[name], process: { env: { SINGLEFLIGHT_RUN: marker } } })
  const keymap = {
    layer(factory) { layers.push(factory) },
    dispatch(id, input) {
      for (const factory of layers) {
        const layer = factory()
        const cmd = layer.enabled && layer.commands.find(entry => entry.id === id)
        if (cmd) return cmd.run(input)
      }
      commands.push([id, input])
    }
  }
  const stop = exports.default.setup({
    keymap,
    data: { session: { root: id => id.split("/")[0] } },
    ui: {
      router: { current: () => route },
      toast: { show: x => notices.push(x.message) },
      dialog: { alert: x => alerts.push(x.message) }
    }
  })
  return {
    calls, alerts, notices, commands, stop,
    go(id) { route = id ? { type: "session", sessionID: id } : { type: "home" }; effect?.() },
    allow() { full = false },
    disconnect() { offline = true },
    dispatch: keymap.dispatch
  }
}

test("OpenCode checks new commands before dispatch and preserves approved arguments", () => {
  const ui = fixture()
  assert.equal(ui.calls.length, 0)
  ui.go("one")
  ui.go("one/child")
  assert.equal(ui.calls.length, 1)
  for (const cmd of ["session.new", "session.clear", "session.fork"]) ui.dispatch(cmd)
  assert.equal(ui.alerts.length, 3)
  assert.equal(ui.commands.length, 0)
  ui.allow()
  ui.dispatch("session.new", "kept")
  assert.deepEqual(ui.commands, [["session.new", "kept"]])
  ui.stop()
  ui.go("two")
  assert.equal(ui.calls.length, 5)
})

test("OpenCode checks direct switches and submission without reading a draft", () => {
  const ui = fixture()
  ui.go("one")
  ui.go("two")
  ui.dispatch("prompt.submit")
  assert.equal(ui.alerts.length, 2)
  assert.equal(ui.commands.length, 0)
  ui.go("one")
  ui.dispatch("prompt.submit")
  assert.deepEqual(ui.commands, [["prompt.submit", undefined]])
  ui.go("")
  assert.equal(ui.alerts.length, 3)
  ui.allow()
  ui.dispatch("prompt.submit")
  assert.equal(ui.commands.length, 2)
  assert.ok(ui.calls.every(({ session_id, hook_event_name }) =>
    session_id ? hook_event_name === "SessionStart" : hook_event_name === "NewSession"))
})

test("OpenCode leaves unwrapped sessions alone and fails open with one notice", () => {
  const other = fixture("codex:test")
  other.go("one")
  other.dispatch("session.new")
  assert.equal(other.calls.length, 0)
  assert.equal(other.commands.length, 1)
  const ui = fixture()
  ui.disconnect()
  ui.go("one")
  ui.dispatch("session.new")
  assert.equal(ui.alerts.length, 0)
  assert.equal(ui.notices.length, 1)
  assert.equal(ui.commands.length, 1)
})
