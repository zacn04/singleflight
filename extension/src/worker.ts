// All tab state is scoped to this browser run. A sleeping MV3 worker can
// recover it, but no tab IDs or per-profile salt are written to disk here.
namespace WorkerBridge {
  type Tab = {
    owner: string;
    app?: Site;
    key?: string;
    active?: string;
    ticket?: string;
    target?: string;
    held?: boolean;
  };
  const origins: Record<Site, string> = {
    chatgpt: "https://chatgpt.com", claude_web: "https://claude.ai", gemini: "https://gemini.google.com"
  };
  const offline: Decision = { state: "unavailable" };
  const ok: Decision = { state: "ok" };
  const storage = chrome.storage.session;
  const name = (id: number) => "tab:" + id;
  const random = () => crypto.randomUUID().replaceAll("-", "");

  async function tab(id: number): Promise<Tab | undefined> {
    return (await storage.get(name(id)))[name(id)] as Tab | undefined;
  }
  async function save(id: number, record: Tab) {
    await storage.set({ [name(id)]: record });
  }
  async function key(message: RouteMessage, owner: string): Promise<string> {
    let salt = (await storage.get("salt")).salt;
    if (!salt) {
      salt = random();
      await storage.set({ salt });
    }
    const suffix = message.kind === "d" ? owner : "";
    return message.kind + await Routes.digest([salt, message.app, message.digest, suffix].join("/"));
  }

  async function native(data: object): Promise<Decision> {
    let timer: ReturnType<typeof setTimeout> | undefined;
    try {
      const answer = await Promise.race([
        chrome.runtime.sendNativeMessage("org.singleflight.host", data),
        new Promise<Decision>(resolve => { timer = setTimeout(() => resolve(offline), 2500); })
      ]);
      return answer?.state ? answer : offline;
    } catch {
      return offline;
    } finally {
      clearTimeout(timer);
    }
  }

  async function find(target: string | undefined, except: number): Promise<number | undefined> {
    if (!target) return;
    for (const [key, record] of Object.entries(await storage.get(null))) {
      if (!key.startsWith("tab:") || key === name(except)) continue;
      if ((record as Tab)?.active === target) return Number(key.slice(4));
    }
    return;
  }

  async function leave(id: number, forget: boolean): Promise<Decision> {
    const record = await tab(id);
    if (!record) return ok;
    const result = await native({ op: "leave", owner: record.owner });
    if (forget || result.state === "ok") await storage.remove(name(id));
    return result;
  }

  async function apply(id: number, message: RouteMessage): Promise<Decision> {
    if (!/^[a-f0-9]{32}$/.test(message.digest) || !["c", "d"].includes(message.kind)) return offline;
    let record = await tab(id);
    if (!record) {
      if (message.action === "renew") return { state: "released" };
      // Save the owner before invoking the host. A lost reply, timeout or
      // worker restart must not orphan a draft under a new random owner.
      await chrome.tabs.get(id);
      record = { owner: random() };
      await save(id, record);
    }
    const next = await key(message, record.owner);
    const same = record.key === next && record.app === message.app;
    if (message.action === "renew" && !same) return { state: "released" };
    const promote = message.action === "check" && message.promote && record.active &&
      record.key?.startsWith("d") && message.kind === "c" && record.app === message.app;
    const result = await native({
      op: message.action === "renew" ? "renew" : "acquire",
      app: message.app, key: next, owner: record.owner,
      from: promote ? record.key : undefined,
      ticket: same && message.action === "override" ? record.ticket : undefined
    });
    if (result.state === "unavailable") return result;
    const active = result.state === "allowed" ? result.id : undefined;
    const target = result.state === "blocked" ? result.sessions?.find(s => s.browser)?.id : undefined;
    await save(id, {
      owner: record.owner, key: next, app: message.app, active, target,
      ticket: result.ticket, held: Boolean(active || (record.held && result.state === "blocked"))
    });
    if (target) result.canReturn = (await find(target, id)) !== undefined;
    // The content script only needs to know whether an override is offered.
    if (result.ticket) result.ticket = "offered";
    return result;
  }

  async function openIdea(): Promise<Decision> {
    await chrome.windows.create({
      url: chrome.runtime.getURL("idea.html"), type: "popup",
      focused: true, width: 480, height: 310
    });
    return ok;
  }

  async function extensionPage(message: PageAction, url: string): Promise<Decision> {
    if (url === chrome.runtime.getURL("idea.html") && message.action === "park" &&
        typeof message.idea === "string" && message.idea.length <= 2048) {
      return native({ op: "park", idea: message.idea });
    }
    if (url !== chrome.runtime.getURL("popup.html")) return offline;
    if (message.action === "open-idea") return openIdea();
    const [current] = await chrome.tabs.query({ active: true, lastFocusedWindow: true });
    const id = current?.id;
    if (message.action === "status") {
      const view = await native({ op: "status" });
      view.canRelease = id !== undefined && Boolean((await tab(id))?.held);
      return view;
    }
    if (message.action === "release-tab" && id !== undefined) {
      const result = await leave(id, false);
      if (result.state === "ok") {
        await chrome.tabs.sendMessage(id, { action: "released" }).catch(() => {});
      }
      return result;
    }
    return offline;
  }

  async function handle(message: ContentAction | PageAction, sender: chrome.runtime.MessageSender): Promise<Decision> {
    if (!message || sender.id !== chrome.runtime.id || !sender.url) return offline;
    if (sender.url.startsWith(chrome.runtime.getURL(""))) {
      return extensionPage(message as PageAction, sender.url);
    }
    const id = sender.tab?.id;
    const origin = new URL(sender.url).origin;
    if (id === undefined || sender.frameId !== 0 || !Object.values(origins).includes(origin) ||
        (sender.documentLifecycle && sender.documentLifecycle !== "active")) return offline;
    switch (message.action) {
      case "check": case "override": case "renew":
        if (origins[message.app] !== origin) return offline;
        return apply(id, message);
      case "leave": return leave(id, true);
      case "open-idea": return openIdea();
      case "return": {
        const dest = await find((await tab(id))?.target, id);
        if (dest === undefined) return offline;
        const current = await chrome.tabs.sendMessage(dest, { action: "probe" }).catch(() => null);
        if (!current?.inScope) return offline;
        const focused = await chrome.tabs.update(dest, { active: true });
        if (!focused) return offline;
        await chrome.windows.update(focused.windowId, { focused: true });
        return ok;
      }
      default: return offline;
    }
  }

  // Serialize read/modify/write of storage.session, including close vs.
  // admission. The Go lock separately covers every browser and CLI process.
  let queue = Promise.resolve();
  function serial(work: () => Promise<void>) {
    queue = queue.then(work).catch(() => {});
  }
  chrome.runtime.onMessage.addListener((message, sender, respond) => {
    serial(async () => {
      try { respond(await handle(message, sender)); } catch { respond(offline); }
    });
    return true;
  });
  chrome.tabs.onRemoved.addListener(id => {
    serial(async () => { await leave(id, true); });
  });
  // A refresh must not release a slot. After a full navigation, only check
  // tabs we already know. No tabs, history or webNavigation permission.
  chrome.tabs.onUpdated.addListener((id, changes) => {
    if (changes.status !== "complete") return;
    serial(async () => {
      if (!await tab(id)) return;
      const answer = await chrome.tabs.sendMessage(id, { action: "probe" }).catch(() => null);
      if (!answer?.inScope) await leave(id, true);
    });
  });
}
