// Only pathname structure matters. Never inspect the query, fragment,
// page text, response stream, title, or the contents of a composer.
namespace Routes {
  const part = "[A-Za-z0-9_-]+";
  const chat = new RegExp("^/(?:g/" + part + "/)?c/(" + part + ")$");
  const gpt = new RegExp("^/g/(" + part + ")$");
  const claude = new RegExp("^/chat/(" + part + ")$");
  const gemini = new RegExp("^/(?:u/[0-9]+/)?app(?:/(" + part + "))?$");

  export function parse(origin: string, pathname: string): Route | null {
    const path = pathname.replace(/\/$/, "");
    if (origin === "https://chatgpt.com") {
      const id = path.match(chat)?.[1];
      if (id) return { app: "chatgpt", kind: "c", identity: id };
      const custom = path.match(gpt)?.[1];
      if (!path || custom) return { app: "chatgpt", kind: "d", identity: custom ?? "" };
    }
    if (origin === "https://claude.ai") {
      const id = path.match(claude)?.[1];
      if (id) return { app: "claude_web", kind: "c", identity: id };
      if (path === "/new") return { app: "claude_web", kind: "d", identity: "" };
    }
    if (origin === "https://gemini.google.com") {
      const match = path.match(gemini);
      if (match) return { app: "gemini", kind: match[1] ? "c" : "d", identity: path };
    }
    return null;
  }

  export function same(a: Route | null, b: Route | null): boolean {
    return a?.app === b?.app && a?.kind === b?.kind && a?.identity === b?.identity;
  }

  export function promotion(
    from: Route | null, to: Route, type: string, followedLink: boolean
  ): boolean {
    // A same-document draft becoming an ID is normally the first send.
    // Following a conversation link or traversing history is a switch.
    return from?.app === to.app && from.kind === "d" && to.kind === "c" &&
      (type === "push" || type === "replace") && !followedLink;
  }

  export async function digest(value: string): Promise<string> {
    const bytes = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(value));
    return Array.from(new Uint8Array(bytes, 0, 16), b => b.toString(16).padStart(2, "0")).join("");
  }
}
