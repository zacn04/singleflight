namespace Menu {
  const status = document.querySelector("h1")!;
  const list = document.querySelector("ul")!;
  const release = document.querySelector<HTMLButtonElement>("#release")!;
  const idea = document.querySelector<HTMLButtonElement>("#idea")!;
  const note = document.querySelector("p")!;

  async function request(action: "status" | "release-tab" | "open-idea"): Promise<Decision> {
    try { return await chrome.runtime.sendMessage({ action }); }
    catch { return { state: "unavailable" }; }
  }
  async function refresh() {
    const v = await request("status");
    note.hidden = true;
    list.replaceChildren();
    release.hidden = !v.canRelease;
    idea.disabled = v.state === "unavailable";
    if (v.state === "unavailable") {
      status.textContent = "Coordinator offline";
      note.textContent = "Tabs are unguarded. Run singleflight doctor, then retry from the tab.";
      note.hidden = false;
      return;
    }
    status.textContent = v.state === "disabled" ? "Limits disabled" : v.available + "/" + v.total + " slots available";
    for (const s of v.sessions ?? []) {
      const item = document.createElement("li");
      const age = s.seconds < 60 ? s.seconds + "s" : Math.floor(s.seconds / 60) + "m";
      item.textContent = s.name + " · " + age + (s.override ? " · override" : "");
      list.append(item);
    }
    if (v.focus_seconds) {
      note.textContent = "Focus mode · " + Math.ceil(v.focus_seconds / 60) + "m remaining";
      note.hidden = false;
    }
  }
  release.addEventListener("click", async () => {
    release.disabled = true;
    if ((await request("release-tab")).state === "ok") await refresh();
    else { note.hidden = false; note.textContent = "Couldn’t release the tab. Run singleflight status."; }
    release.disabled = false;
  });
  idea.addEventListener("click", () => { void request("open-idea"); });
  void refresh();
}
