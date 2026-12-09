<p align="center">
  <img src="assets/icon-256.png" width="128" height="128" alt="Agent Notifier icon: a bell with a terminal prompt">
</p>

<h1 align="center">Agent Notifier</h1>

<p align="center">Desktop notifications for coding agents. Click a banner to return to work.</p>

<p align="center">
  <a href="https://github.com/marvindepping/agent-notifier/actions/workflows/ci.yml"><img src="https://github.com/marvindepping/agent-notifier/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/marvindepping/agent-notifier/releases/latest"><img src="https://img.shields.io/github/v/release/marvindepping/agent-notifier" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/marvindepping/agent-notifier" alt="MIT license"></a>
</p>

Agent Notifier shows a desktop notification when an agent finishes a turn or needs your attention. It supports Claude Code, Codex, GitHub Copilot CLI, OpenCode V2, Google Antigravity and Grok Build. The Go binary runs locally when an event arrives. OpenCode uses a small plugin in its terminal UI. Desktop delivery runs locally, and you can also send notifications to your phone via [ntfy](#mobile-notifications-with-ntfy).

```
[Claude] ✅ Fix the login redirect
The redirect now keeps the original URL. Tests pass, and the old cookie fallback is gone.
```

Agent Notifier supports macOS, Windows and Linux. See [platform status](#platform-status) for desktop test coverage.

## Install

macOS and Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/marvindepping/agent-notifier/main/install.sh | sh
```

This downloads the latest release, verifies its SHA-256 checksum, installs it to `~/.local/bin` (set `AGENT_NOTIFIER_INSTALL_DIR` to change that) and runs `agent-notifier install`.

Windows (PowerShell):

```powershell
irm https://raw.githubusercontent.com/marvindepping/agent-notifier/main/install.ps1 | iex
```

This installs to `%LOCALAPPDATA%\Programs\agent-notifier`, adds that directory to your user PATH if needed and runs `agent-notifier install`. Existing PATH entries keep their variable references.

For a manual install, download the archive for your operating system and CPU from
[GitHub Releases](https://github.com/marvindepping/agent-notifier/releases/latest),
verify it against `checksums.txt`, and extract the executable into a folder on
your PATH. Run `agent-notifier install` from that location to set up notifications.

With Go 1.26 or later (on macOS, the Xcode Command Line Tools are needed for cgo):

```sh
go install github.com/marvindepping/agent-notifier/cmd/agent-notifier@latest
agent-notifier install
```

Check that it works:

```sh
agent-notifier test
```

On Linux desktops, the test command waits for you to click or dismiss its notification (up to 30 minutes). Normal agent hooks return immediately.

### Requirements

- macOS 13 or later, Windows 10 or later, or Linux with a desktop notification service.
- A current version of a supported agent with hooks or plugins enabled.

### Supported events

| Agent | Finished | Question | Permission |
| --- | :---: | :---: | :---: |
| Claude Code, Codex | ✓ | ✓ | ✓ |
| GitHub Copilot CLI | ✓ | ✓ | ✓ |
| OpenCode V2 terminal UI | ✓ | ✓ | ✓ |
| Google Antigravity | ✓ | ✓ | — |
| Grok Build terminal UI | ✓ | ✓ | ✓ |
| Grok Build Agents Window (local) | ✓ | — | — |

Questions and permissions use the agent's explicit requests for user input. Antigravity reports completion when the run finishes normally and background work is idle. OpenCode reports events for session families open in the terminal UI.

### What `agent-notifier install` changes

By default, the installer looks for existing agent configuration directories. You can also select agents explicitly, for example `agent-notifier install --copilot --opencode`. Run the installer again after adding another agent.

- Claude Code: appends four hooks to `~/.claude/settings.json`. Your other hooks stay, and the previous file is kept as a backup next to it.
- Codex: the same in `~/.codex/hooks.json`. Codex runs only hooks you have trusted, so the installer offers to record that trust; see [Codex hook trust](#codex-hook-trust).
- GitHub Copilot CLI uses `~/.copilot/hooks/agent-notifier.json` (under `COPILOT_HOME` when set). Restart Copilot CLI to load the hooks.
- OpenCode V2 loads Agent Notifier's plugin from `plugins/agent-notifier/` in its configuration directory, normally `~/.config/opencode/`. Reopen the terminal UI after installation.
- Google Antigravity reads two Agent Notifier groups in `~/.gemini/config/hooks.json`. The CLI, App and IDE share this file.
- Grok Build terminal hooks use `~/.grok/hooks/agent-notifier.json` (under `GROK_HOME` when set). Use `--grok` for the terminal and `--grok-window` for the local Agents Window. The window shares `~/.cursor/hooks.json` with older Cursor versions, which can run the same hooks if enabled. Select the window explicitly on Windows, Linux or a Mac upgraded from Cursor. A fresh macOS installation in `Grok Build.app` is detected automatically.
- macOS: creates `~/Applications/Agent Notifier.app`, which posts the banners, and asks once for notification permission. Setup preserves unrelated or damaged apps at that path. If setup reports a conflict, move the existing app aside and run the installer again.
- Windows: registers Agent Notifier as a notification sender and the `agent-notifier://` link that carries clicks back.
- Linux: installs the icon and a hidden desktop entry. If a target file already exists with different contents, setup reports its path and preserves the file. Uninstall also preserves files you customized.

The release binaries are not notarized by Apple or signed for Windows. On macOS the commands above install without a Gatekeeper prompt; a file downloaded in a browser needs a confirmation first.

## Where a click takes you

| The session runs in | A click |
| --- | --- |
| a Claude Code or Codex chat in VS Code, Cursor, Windsurf or VSCodium | brings the project's window forward and opens that chat |
| a CLI in the editor's terminal | brings the project's window forward |
| Terminal.app or iTerm2 on macOS | selects the exact tab |
| another macOS terminal | brings the terminal forward |
| tmux | also selects the session's pane |
| Windows Terminal or a console window | brings that window forward |
| Linux on X11 with `xdotool` installed | brings the terminal window forward |

For Copilot CLI, the OpenCode terminal UI, Antigravity and Grok Build, a click targets the originating terminal or application window when the host exposes it. It does not select an internal conversation tab.

On Wayland, a click cannot raise another window, and WSL shows banners through Windows without click handling. On macOS, selecting a Terminal or iTerm2 tab needs your permission once; after an Agent Notifier update macOS may ask again, because the app is signed on your machine.

## Settings

`agent-notifier config` lists every setting with its current value, and `agent-notifier config set <name> <value>` changes one:

```sh
agent-notifier config set sounds.done Glass
agent-notifier config set min_duration 30s
agent-notifier config set show_message false
```

| Setting | Default | Effect |
| --- | --- | --- |
| `sound` | `true` | Play a sound with each banner. |
| `sounds.done`, `sounds.question`, `sounds.permission` | see below | The sound for each event. `agent-notifier sounds` lists the names; `none` silences one event. |
| `events.done`, `events.question`, `events.permission` | `true` | Show a banner for this event. |
| `agents.claude`, `agents.codex`, `agents.copilot`, `agents.opencode`, `agents.antigravity`, `agents.grok` | `true` | Show banners for the selected agent. |
| `show_message` | `true` | Show the agent's message. Turn off to show only the event, for example while sharing your screen. |
| `min_duration` | `0s` | Skip "done" for turns shorter than this, such as `30s`. Applies to agents with a turn-start hook. Antigravity completion banners ignore this setting. |
| `subagents` | `false` | Also notify for subagents and helper threads when the harness identifies them. |
| `scripted` | `false` | Also notify for recognized non-interactive runs, including `claude -p`, `codex exec`, `copilot -p`, `agy -p` and `grok -p`. Detection of the latter three uses the running CLI's command-line flags when available. |

The default sounds are `Hero`, `Funk` and `Glass` on macOS, `Default`, `IM` and `Reminder` on Windows, and `complete`, `message-new-instant` and `dialog-warning` from the sound theme on Linux. The volume is your system's alert volume.

`agent-notifier mute` pauses notifications on both desktop and mobile for an hour, `agent-notifier mute 20m` for twenty minutes, and `agent-notifier unmute` ends the pause. Desktop banners follow your computer's Focus or Do Not Disturb mode. Add Agent Notifier to the Focus's allowed apps to let it through.

### Mobile notifications with ntfy

Install the ntfy app on iOS or Android and subscribe to a topic on your chosen server. For `ntfy.sh`, use an access-controlled topic or generate a hard-to-guess topic name. Anyone who knows an open topic's name can read and publish messages. [ntfy setup](https://docs.ntfy.sh/) · [Topic names](https://docs.ntfy.sh/publish/#picking-a-topic) · [Access control](https://docs.ntfy.sh/config/#access-control)

Set `ntfy.topic` to that name with `agent-notifier config set ntfy.topic <topic>`. Then run `agent-notifier test done` to send a sample to both devices.

| Setting | Default | Effect |
| --- | --- | --- |
| `ntfy.topic` | empty | Topic name. Clear it with `agent-notifier config set ntfy.topic ""` to turn mobile delivery off. |
| `ntfy.server` | `https://ntfy.sh` | Server URL, such as `https://ntfy.example.com`. HTTP is supported on loopback. |
| `ntfy.mode` | `summary` | `summary` sends the agent name and event. `full` sends the desktop title and body, including chat or project names. For agent events, the body follows `show_message`. |
| `ntfy.token_file` | empty | For a protected topic, point this at a private file containing an [ntfy access token](https://docs.ntfy.sh/publish/#access-tokens) with publish permission. Use an absolute path. |
| `ntfy.locked_only` | `false` | Allow mobile notifications while the screen is locked. |
| `ntfy.idle_only` | `false` | Allow mobile notifications after the configured time without user input. |
| `ntfy.idle_minutes` | `2` | Minutes without keyboard or pointer input required by the idle rule. |

With both rules off, all eligible events go to ntfy. If you enable one or both rules, any enabled rule can allow mobile delivery. Agent Notifier checks the rules when an event arrives, including the mobile sample from `agent-notifier test`. Desktop banners follow the regular settings.

```sh
agent-notifier config set ntfy.locked_only true
agent-notifier config set ntfy.idle_only true
agent-notifier config set ntfy.idle_minutes 2
```

On macOS, the lock screen counts once the system requires authentication, including after any password grace period.

On Linux, the lock rule needs a graphical desktop that reports its lock state to logind. The idle rule uses the GNOME Mutter input counter or `xssstate` (from `suckless-tools` on Debian and Ubuntu) on X11 when available. Other graphical sessions can report idle through logind. In that case the threshold starts when the desktop reports its idle state, so delivery may start later. WSL, headless systems and unsupported desktops may report neither state.

Use an access-controlled topic for `full` mode. Agent Notifier sends the preview text to the configured server. If you self-host and use iOS, configure an upstream server for [instant notifications](https://docs.ntfy.sh/config/#ios-instant-notifications).

## Commands

```
agent-notifier install [--claude] [--codex] [--copilot] [--opencode] [--antigravity] [--grok] [--grok-window]
                       [--no-hooks] [--trust-codex|--no-trust-codex]
agent-notifier uninstall
agent-notifier test [done|question|permission]
agent-notifier config [get <name> | set <name> <value> | reset | path]
agent-notifier sounds
agent-notifier mute [duration] | unmute
agent-notifier status
agent-notifier version
```

## Codex hook trust

Codex runs a hook only after you trust it. `agent-notifier install` finds Codex, on your PATH or bundled with the VS Code or Cursor extension, and asks once whether to trust Agent Notifier's hooks.

On yes, Agent Notifier tests the change on a private copy and backs up the current configuration. Codex records the trust itself, and Agent Notifier asks Codex to verify it. If that check fails, Agent Notifier asks Codex to undo its change when the configuration still matches the expected result. If another edit intervenes or recovery needs your attention, the error gives the location of the original backup, when one exists.

On no, the installer prints the command for reviewing the hooks in Codex yourself. `--trust-codex` and `--no-trust-codex` answer the question in advance.

## Troubleshooting

- `agent-notifier status` shows the installed hooks, the notification permission, and where the settings and the log are.
- No banners on macOS: check System Settings → Notifications → Agent Notifier, and whether a Focus is on.
- No banners from Codex: run `agent-notifier install` again; it reports whether Codex trusts the hooks.
- For Grok's terminal, `grok inspect --json` shows the loaded hooks and whether they are waiting for workspace trust.
- For mobile delivery errors, run `agent-notifier test done` or check the log for an `ntfy` entry.
- The log lists every banner Agent Notifier showed and every one it skipped, with the reason.

## How it works

Agents run `agent-notifier hook <agent> <event>` with the event as JSON on stdin. The hook writes the event to a private file, starts a detached worker and returns silently with exit code 0. Antigravity has separate entry points that return the acknowledgements its protocol requires. A turn start only records the time for `min_duration`.

The worker reads the session's title and the agent's message, applies the filters, finds out where the session runs and shows the banner through the system's notification service. A click carries data signed with a key that stays on your machine, and Agent Notifier acts only on known editors and validated paths. On Linux the worker waits up to 30 minutes for a click on its banner.

When ntfy is configured, the worker sends the mobile notification alongside the desktop banner. A failed mobile request is recorded in the log.

A Claude Code turn that ends while subagents, monitors or background commands are still running is a pause, not the end of the task, so Agent Notifier waits for the final stop. Development servers, watchers and log followers don't count, because they never end on their own.

More detail is in [docs/development.md](docs/development.md).

## Platform status

| | macOS | Windows | Linux |
| --- | --- | --- | --- |
| Banners, icon, sound | tested | implemented, untested | implemented, untested |
| Click back to an editor chat | tested | implemented, untested | implemented, untested |
| Click back to a terminal tab or window | implemented, untested | implemented, untested | implemented, untested |

## Uninstall

```sh
agent-notifier uninstall
```

This removes Agent Notifier's hooks, their Codex trust entries and the system integration. Your settings stay. If Codex trust cleanup fails, the command keeps its registrations so you can resolve the reported problem and retry. After a successful uninstall, delete the binary.

## Contributing

Reports from Windows and Linux are the most useful contribution right now; the issue template asks for what is needed. Before sending a change, run the checks in [docs/development.md](docs/development.md#checks).

Agent Notifier is MIT-licensed and written from scratch. Please don't copy code from notifier projects under other licenses.

## License

MIT. The release archives include [third-party notices](THIRD_PARTY_NOTICES.txt) for bundled components. Agent Notifier is an independent project. Product names and trademarks belong to their respective owners.
