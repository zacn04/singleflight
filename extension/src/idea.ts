// The idea input is extension-owned. No host page can observe its keys.
namespace Parking {
  const form = document.querySelector("form")!;
  const input = document.querySelector("input")!;
  const note = document.querySelector("p")!;
  const button = document.querySelector("button")!;
  form.addEventListener("submit", async event => {
    event.preventDefault();
    if (button.disabled) return;
    const idea = input.value.trim();
    if (!idea || new TextEncoder().encode(idea).length > 2048) {
      note.textContent = "Enter one line of up to 2,048 bytes.";
      return;
    }
    button.disabled = true;
    input.readOnly = true;
    try {
      const response = await chrome.runtime.sendMessage({ action: "park", idea });
      if (response?.state === "ok") { window.close(); return; }
    } catch { /* Preserve text on failure. */ }
    note.textContent = "Couldn’t confirm the save. Check singleflight ideas before retrying.";
    button.disabled = false;
    input.readOnly = false;
    input.focus();
  });
}
