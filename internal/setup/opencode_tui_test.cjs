// Exercise the installed TUI callbacks without launching a notifier or an OpenCode server.
const assert = require("node:assert/strict")
const fs = require("node:fs")
const vm = require("node:vm")
const source = fs.readFileSync(__dirname + "/opencode_tui.js", "utf8")
const events = new Map()
const calls = []
let spawnFailure = false
const sessions = {
  get: id => ({ parentID: id === "child" ? "main" : undefined, title: "Test", location: { directory: "/project" } }),
  root: id => id === "child" ? "main" : id,
  message: { list: () => [{ type: "assistant", content: [{ type: "reasoning", text: "hidden" }, { type: "text", text: "Ready" }] }] },
}
const context = {
  data: {
    session: sessions,
    on(type, cb) { events.set(type, cb); return () => events.delete(type) },
  },
  ui: { router: { current: () => ({ type: "session", sessionID: "main" }) }, tabs: { list: () => [] } },
}
const globals = {
  __AGENT_NOTIFIER_BINARY__: "/local/Agent Notifier",
  Plugin: { define: plugin => plugin },
  spawn(bin, argv) {
    if (spawnFailure) throw new Error("spawn failed")
    assert.equal(bin, "/local/Agent Notifier")
    return {
      stdin: { on() {}, end(body) { calls.push([argv[2], JSON.parse(body)]) } },
      on() {}, unref() {},
    }
  },
}
const plugin = vm.runInNewContext(source.replace(/^import .*$/gm, "").replace("export default ", ""), globals)
const cleanup = plugin.setup(context)
const emit = (event, data) => events.get(event)({ data })
events.get("form.created")(null)
emit("form.created", { sessionID: "main" })
spawnFailure = true
emit("session.execution.succeeded", { sessionID: "main" })
spawnFailure = false
emit("session.execution.started", { sessionID: "main" })
emit("permission.asked", { sessionID: "child", action: "read", resources: ["project.txt"] })
emit("session.execution.succeeded", { sessionID: "some-other-terminal" })
emit("form.created", { form: { sessionID: "main", title: "Settings", fields: [{ title: "Port", description: "Which port?" }] } })
emit("session.execution.succeeded", { sessionID: "main" })
assert.deepEqual(calls.map(([kind, p]) => [kind, p.session_id, p.subagent, p.message]), [
  ["start", "main", false, ""], ["permission", "child", true, "read project.txt"],
  ["question", "main", false, "Which port?"], ["done", "main", false, "Ready"],
])
sessions.get = () => ({})
emit("form.created", { form: { sessionID: "main" } })
emit("permission.asked", { sessionID: "main", action: "read" })
assert.deepEqual(calls.slice(-2).map(([kind, p]) => [kind, p.cwd, p.message]), [
  ["question", "", ""], ["permission", "", "read"],
])
cleanup()
assert.equal(events.size, 0)
