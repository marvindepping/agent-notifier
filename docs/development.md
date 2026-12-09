# Developing Agent Notifier

## Requirements

- Go 1.26 or later.
- On macOS: Xcode Command Line Tools. The macOS build uses cgo for the UserNotifications framework; set `MACOSX_DEPLOYMENT_TARGET=13.0` so the binary runs on macOS 13 and later.
- Linux and Windows build without cgo.

## Layout

| Path | Role |
| --- | --- |
| `cmd/agent-notifier` | CLI and entry points. The `hook` path is kept minimal; `work`, `click`, `deliver` and `permission` are internal commands. |
| `internal/app` | The pipeline. `Hook` spools the event and starts the worker. `Work`/`Prepare` turn an envelope into a banner. `Click` carries out a click. |
| `internal/agents` and its agent packages | Native payload decoding, per-agent filters, transcript text and the Claude "done" gate. |
| `internal/event` | The agent-neutral event, the title format and `Prose` (markdown to plain text). |
| `internal/origin` | Where a session lives: editor and window folder, terminal, tmux, tty and ancestor processes. |
| `internal/click`, `internal/focus` | Signed click data, and what a click does on each OS. |
| `internal/notify`, `internal/macapp`, `internal/macbundle` | Banners per OS. macOS posts through `~/Applications/Agent Notifier.app`, which is built, ad-hoc signed and refreshed by `macbundle`. |
| `internal/setup` | User-level hook registration, OpenCode's embedded terminal plugin, and OS integration. The JSON editor preserves key order and indentation. |
| `internal/codextrust` | Talks to `codex app-server`: lists hooks, records and removes trust, guarded by a byte backup. |
| `internal/config`, `internal/spool`, `internal/logx`, `internal/detach` | Settings (`os.UserConfigDir()/agent-notifier`) and state (the user cache dir; `$XDG_STATE_HOME/agent-notifier` on Linux), the private hand-over files, the log, and starting detached processes. |
| `assets/` | Icon sources (`icon.svg`, `icon-macos.svg`) and the generated files `scripts/icons.sh` writes. |

## Process model

1. Native command hooks and OpenCode's terminal plugin run `agent-notifier hook <agent> <kind>` with JSON on stdin. Grok's window hooks carry a distinct kind so a hook imported into its terminal cannot deliver the event twice. Antigravity's two dedicated commands emit a fixed passive JSON decision for Stop and PreToolUse before spooling their input.
2. The hook process:
   - reads stdin, bounded in size and by a 2.5 s watchdog;
   - records the agent's tty, ancestor process IDs and, for CLIs with a known print mode, whether that mode was requested;
   - writes a private spool file;
   - starts `agent-notifier work <file>` in a new session with no inherited streams;
   - exits 0 without output.
3. The worker:
   - applies settings and filters, and holds Claude's "done" while waking background work runs;
   - reads the chat title;
   - works out where the session lives;
   - signs the click data;
   - posts the banner. On macOS it hands a note file to `Agent Notifier.app deliver`;
   - if configured, publishes the filtered event to ntfy alongside desktop delivery. The HTTP request has a three-second timeout and sends only the topic and display text. A mobile request failure is logged independently of the desktop result.
     Configured lock and input-idle rules are checked just before the request. Either enabled rule can allow delivery, and unavailable state cannot satisfy a rule.
4. A click comes back:
   - macOS relaunches `Agent Notifier.app`, whose notification delegate receives it;
   - on Windows, the `agent-notifier://` protocol handler runs `agent-notifier click`;
   - on Linux, the waiting worker receives D-Bus `ActionInvoked`.

## Checks

```sh
go mod tidy -diff
go vet ./...
go test -race ./...
for target in linux/amd64 linux/arm64 windows/amd64 windows/arm64; do
  GOOS=${target%/*} GOARCH=${target#*/} CGO_ENABLED=0 go vet ./...
  GOOS=${target%/*} GOARCH=${target#*/} CGO_ENABLED=0 go build -o /dev/null ./cmd/agent-notifier
done
```

Tests keep all state in temporary folders through these environment variables:
- `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `COPILOT_HOME`, `GROK_HOME`, `OPENCODE_CONFIG_DIR` and a temporary home for Antigravity and Grok's window hooks
- `AGENT_NOTIFIER_CONFIG_DIR`, `AGENT_NOTIFIER_STATE_DIR`, `AGENT_NOTIFIER_APP_DIR`

`cmd/agent-notifier/hook_test.go` runs the real binary to prove the hook contract: exit 0, no stdout, quick return, a worker holding no pipes.

The adapter fixtures follow the [Copilot CLI hook reference](https://docs.github.com/en/copilot/reference/hooks-reference), [OpenCode V2 terminal plugin API](https://opencode.ai/docs/build/plugins/cli/), [Antigravity hook protocol](https://antigravity.google/docs/hooks/), [Grok terminal hooks](https://docs.grok.com/build/features/hooks) and [Grok Agents Window hooks](https://docs.grok.com/build/agents-window/hooks). The OpenCode callback test runs as part of the Go tests when Node.js is available.

## Checking against the real Codex

Codex's hook formats, trust and config writes are checked against the real program, never only against assumptions:
- `codex app-server` answers JSON-RPC on stdin/stdout: `initialize`, `initialized`, `hooks/list`, `config/read`, `config/value/write`.
- `codex app-server generate-json-schema --out <dir>` writes the current protocol schema.
- Run it with `CODEX_HOME` pointing at a temporary folder.
- The copy bundled with the VS Code extension works as well (`~/.vscode/extensions/openai.chatgpt-*/bin/*/codex`). Its terminal UI needs `--no-daemon`.

## Releases

CI checks the module files and runs vet and race-enabled tests on macOS, Linux and Windows. It also checks the four Linux and Windows cross-builds. The reusable release workflow builds six archives on macOS and checks their contents, license notices and checksums. For each OS, separate x86-64 and ARM64 runners install the matching archive through the README installer, check the installed version, repeat setup and uninstall. A version tag publishes the same tested archives after these jobs pass, with release notes generated by GitHub. Pull requests and pushes to main exercise the same packaging path in snapshot mode.

To check the archives locally on macOS, run `goreleaser release --snapshot --clean` in a scratch copy and then `python3 scripts/check-release.py dist`. When dependency or Go toolchain licenses change, update `THIRD_PARTY_NOTICES.txt`.

To try the README install path against those archives, serve `dist/` together with `install.sh` locally, and pass the mirror to the script:

```sh
curl -fsSL http://127.0.0.1:8765/install.sh | AGENT_NOTIFIER_DOWNLOAD_BASE=http://127.0.0.1:8765 sh
```

## Icons

`scripts/icons.sh` regenerates `icon.icns`, `icon.ico`, `icon-256.png` and `icon-512.png` from the SVG sources. It needs `rsvg-convert`, ImageMagick and macOS `iconutil`.
