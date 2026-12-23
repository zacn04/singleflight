// singleflight • OpenCode 2.5 TUI plugin. Installed by singleflight sessions enable.
// Uses only the root session ID. No server hook, provider access or draft reads.
import { execFileSync } from "node:child_process"
import { Plugin } from "@opencode/plugin/tui"
import { createEffect, createRoot, createSignal, untrack } from "solid-js"

const binary = __SINGLEFLIGHT_BINARY__

export default Plugin.define({
  id: "singleflight",
  setup(ctx) {
    if (!process.env.SINGLEFLIGHT_RUN?.startsWith("opencode:")) return

    const { ui, keymap } = ctx
    const [delegating, setDelegating] = createSignal(false)
    const [blocked, setBlocked] = createSignal(false)
    let seen = false
    let warned = false

    function current() {
      const route = ui.router.current()
      if (route.type === "session") return ctx.data.session.root(route.sessionID) || route.sessionID
      if (route.type === "home") return ""
      return undefined
    }

    function check(id: string) {
      try {
        const reply = JSON.parse(execFileSync(binary, ["_hook", "opencode"], {
          input: JSON.stringify({ session_id: id, hook_event_name: id ? "SessionStart" : "NewSession" }),
          timeout: 2500, maxBuffer: 8192, encoding: "utf8", stdio: ["pipe", "pipe", "ignore"],
        }))
        if (reply.decision === "block") {
          void ui.dialog.alert({ title: "singleflight", message: reply.reason })
          return false
        }
        if (reply.systemMessage) throw new Error()
        warned = false
      } catch {
        if (!warned) ui.toast.show({ variant: "warning", message: "singleflight unavailable. Continuing locally. Run singleflight doctor." })
        warned = true
      }
      return true
    }

    // Let OpenCode handle every allowed command with its normal arguments,
    // shortcuts, prompt state and confirmation dialogs.
    function forward(id: string, input?: string) {
      if (delegating()) return false as const
      setDelegating(true)
      try { keymap.dispatch(id, input) }
      finally { setDelegating(false) }
    }

    keymap.layer(() => ({
      mode: "base", priority: 1000,
      enabled: !delegating() && ui.router.current().type === "session",
      commands: (["new", "clear", "fork"] as const).map(name => ({
        id: "session." + name, title: name[0].toUpperCase() + name.slice(1) + " session",
        group: "Session", palette: true as const, slash: { name },
        run(input?: string) {
          if (check("")) return forward("session." + name, input)
        },
      })),
    }))

    // A picker, tab or another plugin can navigate directly. Leave that page
    // and its draft intact. Check again when the user tries to submit.
    keymap.layer(() => ({
      mode: "base", priority: 1000, enabled: !delegating() && blocked(),
      commands: [{
        id: "prompt.submit", title: "Submit prompt", bind: "enter",
        run() {
          const id = current()
          if (id !== undefined && !check(id)) return
          setBlocked(false)
          return forward("prompt.submit")
        },
      }],
    }))

    return createRoot(dispose => {
      let previous: string | undefined
      createEffect(() => {
        const id = current()
        if (id === previous) return
        previous = id
        if (id) seen = true
        // The initial home screen already owns its launch reservation.
        untrack(() => setBlocked(seen && id !== undefined && !check(id)))
      })
      return dispose
    })
  },
})
