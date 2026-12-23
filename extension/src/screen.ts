declare const screenCSS: string;

// Only render trusted labels using textContent. The protected page and its
// composer stay mounted. No input element for ideas lives on a host page.
namespace Intervention {
  let host: HTMLElement | null = null;
  let dialog: HTMLDialogElement | null = null;
  let clock = 0;

  function element<K extends keyof HTMLElementTagNameMap>(tag: K, text?: string, cls?: string) {
    const el = document.createElement(tag);
    if (text) el.textContent = text;
    if (cls) el.className = cls;
    return el;
  }
  function button(label: string, run: () => void, cls = "") {
    const control = element("button", label, cls);
    control.type = "button";
    control.addEventListener("click", event => { if (event.isTrusted) run(); });
    return control;
  }
  function elapsed(s: number): string {
    if (s < 60) return s + "s";
    const two = (v: number) => String(v).padStart(2, "0");
    if (s < 3600) return Math.floor(s / 60) + "m " + two(s % 60) + "s";
    return Math.floor(s / 3600) + "h " + two(Math.floor(s / 60) % 60) + "m";
  }
  function mount() {
    clear();
    host = element("div");
    host.style.setProperty("all", "initial", "important");
    const shadow = host.attachShadow({ mode: "closed" });
    shadow.append(element("style", screenCSS));
    document.documentElement.append(host);
    return shadow;
  }
  export function clear() {
    window.clearInterval(clock);
    dialog?.close();
    host?.remove();
    dialog = host = null;
  }
  export function notice(message: string, label: string, action: () => void) {
    const root = mount();
    const box = element("div", "", "notice");
    box.setAttribute("role", "status");
    box.append(element("span", message), button(label, action, "link"), button("Dismiss", clear, "link"));
    root.append(box);
  }
  export type Actions = {
    retry: () => void;
    override: () => void;
    idea: () => Promise<boolean>;
    back?: () => Promise<boolean>;
    original?: () => boolean;
  };

  export function show(view: Decision, actions: Actions) {
    const root = mount();
    const panel = element("dialog");
    dialog = panel;
    panel.lang = "en";
    panel.dir = "ltr";
    panel.setAttribute("aria-labelledby", "title");
    panel.setAttribute("aria-describedby", "summary");
    const content = element("div", "", "column");
    const brand = element("div", "singleflight", "brand");
    const title = element("h1", "You already have something in flight.");
    title.id = "title";
    const info = element("dl");
    info.id = "summary";
    function row(label: string, value: string, cls = "") {
      const line = element("div");
      const field = element("dd", value, cls);
      line.append(element("dt", label), field);
      info.append(line);
      return field;
    }
    const active = view.sessions ?? [];
    const main = active.find(a => a.browser) ?? active[0];
    row("Active session", (main?.name ?? "In use") + (active.length > 1 ? "  +" + (active.length - 1) : ""), "name");
    const duration = row("Duration", "");
    row("Available slots", (view.available ?? 0) + "/" + view.total);
    if (view.reason === "category") row("Limit reached", "Browser chats");
    const focus = view.focus_seconds ? row("Focus remaining", "") : null;

    const prompts = element("section");
    prompts.append(element("h2", "While you wait"));
    const list = element("ul");
    for (const text of [
      "Predict the result.", "Review the implementation.",
      "Write down your next hypothesis.", "Derive the solution independently.", "Take a break."
    ]) list.append(element("li", text));
    prompts.append(list);

    const controls = element("div", "", "controls");
    const foot = element("div", "", "foot");
    const hint = element("p", "", "hint");
    hint.setAttribute("role", "status");
    const retry = button("Check again", actions.retry);
    if (actions.back) {
      controls.append(button("Return to session", async () => {
        if (!await actions.back?.()) hint.textContent = "The original tab moved or closed. Check again.";
      }, "primary"));
    } else if (actions.original) {
      controls.append(button("Open original chat", () => {
        if (!actions.original?.()) hint.textContent = "Use the browser’s Back button to return to the original chat.";
      }, "primary"));
    } else {
      if (main && !main.browser) hint.textContent = "Return to " + main.name + " in your terminal, then check again.";
      else hint.textContent = "Return to the original chat or release its slot from the extension menu.";
      retry.className = "primary";
      controls.append(retry);
    }
    controls.append(button("Save idea for later", async () => {
      if (!await actions.idea()) hint.textContent = "Couldn’t open the idea window. Use singleflight park in your terminal.";
    }));
    if (!retry.parentElement) {
      retry.className = "link";
      foot.append(retry);
    }

    const extra = button("Override", actions.override, "link");
    if (view.ticket) foot.append(extra);
    const since = Date.now();
    const update = () => {
      const delta = Math.max(0, Math.floor((Date.now() - since) / 1000));
      duration.textContent = elapsed((main?.seconds ?? 0) + delta);
      if (focus) focus.textContent = elapsed(Math.max(0, (view.focus_seconds ?? 0) - delta));
      const left = Math.max(0, (view.wait_seconds ?? 0) - delta);
      extra.disabled = left > 0;
      extra.textContent = left ? "Override in " + elapsed(left) : "Override once";
      if (!chrome.runtime?.id) clear();
    };
    content.append(brand, title, info, prompts, controls, foot, hint);
    panel.append(content);
    root.append(panel);
    panel.addEventListener("cancel", event => {
      // Keep Escape from interacting with a draft behind the intervention.
      if (chrome.runtime?.id) {
        event.preventDefault();
        hint.textContent = "Switch tabs or use Back to return. This page is still open.";
      } else clear();
    });
    panel.showModal();
    update();
    clock = window.setInterval(update, 1000);
  }
}
