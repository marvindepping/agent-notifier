import { spawn } from "node:child_process"
import { Plugin } from "@opencode/plugin/tui"

const binary = __AGENT_NOTIFIER_BINARY__

function deliver(kind, payload) {
  const hook = spawn(binary, ["hook", "opencode", kind], {
    stdio: ["pipe", "ignore", "ignore"],
    windowsHide: true,
  })
  // An uninstalled or interrupted Agent Notifier must never affect the TUI.
  hook.on("error", () => {})
  hook.stdin.on("error", () => {})
  hook.stdin.end(JSON.stringify(payload))
  hook.unref()
}

function assistantText(messages = []) {
  for (let i = messages.length - 1; i >= 0; i--) {
    const message = messages[i]
    if (message.type === "user") break
    if (message.type === "assistant") {
      return (message.content ?? []).filter(part => part.type === "text").map(part => part.text).join("\n")
    }
  }
  return ""
}

export default Plugin.define({
  id: "agent-notifier.tui",
  setup(context) {
    const sessions = context.data.session
    function forward(kind, data, message) {
      const id = data?.form?.sessionID ?? data?.sessionID
      if (!id) return
      const session = sessions.get(id)
      if (!session) return

      // A server can feed multiple TUIs. Only observe families open in this one.
      const root = sessions.root(id)
      if (!root) return
      const route = context.ui.router.current()
      const current = route?.type === "session" && sessions.root(route.sessionID) === root
      if (!current && !context.ui.tabs.list().some(tab => tab.sessionID === root)) return

      deliver(kind, {
        session_id: id,
        subagent: Boolean(session.parentID),
        cwd: session.location?.directory ?? "",
        title: (session.title ?? "").slice(0, 512),
        message: (message(data, id) ?? "").slice(0, 8192),
      })
    }
    function listen(type, kind, message) {
      return context.data.on(type, event => {
        try {
          forward(kind, event?.data, message)
        } catch {
          // A disposed cache, malformed event or failed spawn must not interrupt OpenCode.
        }
      })
    }
    const remove = [
      listen("session.execution.started", "start", () => ""),
      listen("session.execution.succeeded", "done", (_, id) => assistantText(sessions.message.list(id))),
      listen("permission.asked", "permission", data =>
        data.message || [data.action, ...(data.resources ?? [])].filter(Boolean).join(" ")),
      listen("form.created", "question", ({ form }) => {
        // The question tool puts the full question in description and the short tab label in title.
        return (form.fields ?? []).filter(field => !field.hidden)
          .map(field => field.description || field.title).filter(Boolean).join("\n") || form.title
      }),
    ]
    return () => remove.forEach(unsubscribe => unsubscribe())
  },
})
