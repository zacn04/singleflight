namespace ChatSurface {
  let current: Route | null = null;
  let revision = 0;
  let mode: Decision["state"] | "pending" = "ready";
  let linkUntil = 0;
  // Only the current document can offer to reopen its last admitted chat.
  // This path stays in this isolated JS context and excludes query/fragment.
  let last: { id: string; path: string } | undefined;

  async function ask(message: ContentAction): Promise<Decision> {
    try {
      return await chrome.runtime.sendMessage(message) ?? { state: "unavailable" };
    } catch {
      return { state: "unavailable" };
    }
  }

  function notice(text: string, button: string) {
    Intervention.notice(text, button, () => { void check("check"); });
  }

  async function check(action: RouteMessage["action"], promote = false) {
    const route = current;
    if (!route) return;
    const seq = ++revision;
    mode = "pending";
    const digest = await Routes.digest(route.identity);
    if (seq !== revision) return;
    const view = await ask({ action, app: route.app, kind: route.kind, digest, promote });
    if (seq !== revision || !Routes.same(route, Routes.parse(location.origin, location.pathname))) return;
    mode = view.state;
    if (view.state === "allowed") {
      if (view.id && route.kind === "c") last = { id: view.id, path: location.pathname };
      Intervention.clear();
    } else if (view.state === "disabled") {
      last = undefined;
      Intervention.clear();
    } else if (view.state === "released") {
      notice("singleflight · This tab is no longer counted.", "Rejoin");
    } else if (view.state === "blocked") {
      const original = last;
      const canReopen = original && view.sessions?.some(s => s.id === original.id);
      Intervention.show(view, {
        retry: () => { void check("check"); },
        override: () => { void check("override"); },
        idea: async () => (await ask({ action: "open-idea" })).state === "ok",
        back: view.canReturn ? async () => (await ask({ action: "return" })).state === "ok" : undefined,
        original: canReopen ? () => {
          // Only upon an explicit click. Never replace this tab or its draft.
          window.open(location.origin + original.path, "_blank", "noopener,noreferrer");
          return true;
        } : undefined
      });
    } else {
      notice("singleflight is offline. This tab is unguarded. Run singleflight doctor.", "Retry");
    }
  }

  function navigate(type: string, force = false) {
    const next = Routes.parse(location.origin, location.pathname);
    if (!force && Routes.same(current, next)) return;
    const previous = current;
    current = next;
    revision++;
    Intervention.clear();
    if (!next) {
      if (previous) void ask({ action: "leave" });
      mode = "ready";
      last = undefined;
      return;
    }
    const promote = Routes.promotion(previous, next, type, performance.now() < linkUntil);
    linkUntil = 0;
    void check("check", promote);
  }

  // Only a navigation hint, never the target URL, link text or pressed key.
  document.addEventListener("click", event => {
    if (event.isTrusted) linkUntil = event.composedPath().some(el => el instanceof HTMLAnchorElement)
      ? performance.now() + 2500 : 0;
  }, true);
  const nav = (window as Window & { navigation?: EventTarget }).navigation;
  nav?.addEventListener("currententrychange", event => {
    navigate((event as Event & { navigationType?: string }).navigationType ?? "change");
  });
  window.addEventListener("popstate", () => navigate("traverse"));
  window.addEventListener("pageshow", event => { if (event.persisted) navigate("traverse", true); });
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible" && mode !== "pending" && mode !== "released") {
      navigate("visible", true);
    }
  });
  chrome.runtime.onMessage.addListener((message, _sender, reply) => {
    if (message?.action === "released" && current) {
      revision++;
      mode = "released";
      notice("singleflight · This tab is no longer counted.", "Rejoin");
    }
    reply({ inScope: Boolean(Routes.parse(location.origin, location.pathname)) });
  });
  function start() {
    navigate("load");
    // Visibility is the only activity signal. Background leases age out.
    window.setInterval(() => {
      if (document.visibilityState !== "visible" || !current) return;
      if (mode === "allowed") void check("renew");
    }, 25000);
    // Fallback for older isolated worlds without the Navigation API.
    if (!nav) window.setInterval(() => navigate("change"), 750);
  }
  if (document.documentElement) start();
  else document.addEventListener("DOMContentLoaded", start, { once: true });
}
