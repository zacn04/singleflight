type Site = "chatgpt" | "claude_web" | "gemini";
type Route = { app: Site; kind: "d" | "c"; identity: string };
type Active = {
  id: string;
  name: string;
  seconds: number;
  browser: boolean;
  override?: boolean;
};
type Decision = {
  state: "allowed" | "blocked" | "released" | "disabled" | "ready" | "ok" | "unavailable";
  sessions?: Active[];
  id?: string;
  total?: number;
  available?: number;
  reason?: "category" | "total";
  ticket?: string;
  wait_seconds?: number;
  focus_seconds?: number;
  canReturn?: boolean;
  canRelease?: boolean;
};
type RouteMessage = {
  action: "check" | "renew" | "override";
  app: Site;
  kind: "d" | "c";
  digest: string;
  promote?: boolean;
};
type ContentAction = RouteMessage | { action: "return" | "open-idea" | "leave" };
type PageAction = { action: "status" | "release-tab" | "open-idea" } | { action: "park"; idea: string };
