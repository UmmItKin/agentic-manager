# agentic-manager

A terminal UI to browse, preview, rename, move and clean up your [Claude Code](https://claude.com/claude-code) sessions.

![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
![TUI](https://img.shields.io/badge/TUI-tcell-7aa2f7)
![Platform](https://img.shields.io/badge/platform-Linux-1a1b26)
![Theme](https://img.shields.io/badge/theme-Tokyo%20Night-d97757)

It reads the sessions of [Claude Code](https://claude.com/claude-code), [Codex](https://github.com/openai/codex), [OpenCode](https://opencode.ai) and Antigravity (`agy`) in one list.

## Features

- **Browse** every session with its tool, id, date, size, project path and title
- **Preview** a conversation from any of the four tools without opening the tool
- **Filter** by title, project, id or tool
- **Rename** a session in any of the four tools (for Claude, the way `/rename` does)
- **Move** a project to a new folder path, with Tab completion
- **Back up** a session to a `.tar.gz`, asking where to save it
- **Import** a backup: asks which `.tar.gz`, then puts its files back under `~`
- **Archive** a Claude session, with its tool results and subagent logs
- **Delete** a session in any of the four tools, with its subagent sessions
- **Open** a session in its own tool, from its project folder

## Look

Each tool has its own color in the list: Claude terracotta, Codex green, OpenCode yellow, Antigravity blue. The list draws no background of its own, so a transparent terminal, and the blur your compositor puts behind it, shows through. Long project paths are cut at a folder and start with `…`.

## Install

```sh
git clone https://github.com/UmmItKin/agentic-manager && cd agentic-manager
just install
```

Without [just](https://github.com/casey/just):

```sh
go build -o agentic-manager ./cmd/agentic-manager && install -m755 agentic-manager ~/.local/bin/
```

## Usage

```sh
agentic-manager
agentic-manager -p <name>
```

| Key | Action |
| --- | --- |
| `j` `k` `↑` `↓` | move |
| `g` `G` | first / last |
| `Enter` | preview the conversation |
| `Tab` | show one tool at a time: all, claude, codex, opencode, agy |
| `/` | filter |
| `n` | rename (all four tools) |
| `i` | import a backup (asks for the `.tar.gz`, restores in place) |
| `b` | back up to a `.tar.gz` (Claude, Codex, agy; asks for the path, Tab completes folders) |
| `m` | move the project to another path (Claude only) |
| `a` | archive (Claude only) |
| `d` | delete (asks first) |
| `r` | open in its own tool |
| `R` | rescan |
| `q` | quit |

## How it works

| Action | What changes on disk |
| --- | --- |
| Rename | Appends `custom-title` and `agent-name` records to the transcript and writes `<id>/custom-title.json`. The file's modification time is kept. |
| Move | Renames the project folder under `~/.claude/projects/` to the new path's key, so memory comes along, and rewrites the `cwd` paths in its transcripts. Nothing else in a transcript is touched. Your repo folder is not moved. |
| Archive | Moves the transcript and its `<id>/` folder to `~/.claude/session-archive/<project>/`. Move them back to undo. |
| Backup | Writes the session's files to a `.tar.gz`, by default `~/Downloads/agentic-manager-bak/<tool>-<id>-<date>.tar.gz`. The dialog lets you change the path. Files are stored relative to your home folder, so `tar xzf <file> -C ~` puts them back. It never overwrites an existing file and never changes the session. Claude: the transcript and its `<id>/` folder. Codex: the rollout file. Antigravity: the conversation database, `brain/<id>/` and `annotations`, with its subagent conversations. The list entries other tools keep in databases are not included, and OpenCode is not supported. |
| Import | Reads a backup `.tar.gz`, then writes its files back under your home folder, where they came from. Checks every entry first and refuses the whole import if one would overwrite an existing file or climb out of the folder. Keeps file times, so sessions stay in order. Only plain files are accepted. |
| Delete | Removes the transcript and its `<id>/` folder. Not reversible. |
| Delete, Codex | Runs `codex delete --force <id>`. Codex removes the transcript, its database rows and the sessions of its subagents. The dialog says how many. Not reversible. |
| Delete, OpenCode | Runs `opencode session delete <id>`. OpenCode removes the session, its messages and its child sessions. The dialog says how many. OpenCode may leave its background server running, as it does when you run the command yourself. Not reversible. |
| Delete, Antigravity | Removes the conversation's rows from `conversation_summaries`, `conversations_fts` and `conversation_parents`, then its `conversations/<id>.db`, `brain/<id>/` and `annotations/<id>.pbtxt`. The subagent conversations under it go too, and the dialog says how many. Deleting a subagent conversation on its own also removes its entry in the parent's `subagents` folder. Any delete is refused while `agy` is running. Not reversible. |
| Rename, Codex | Appends a `thread_name` record to `~/.codex/session_index.jsonl`, the same record Codex writes. Nothing else changes. |
| Rename, OpenCode | Sets `title` in `session_v2` in `~/.local/share/opencode/opencode.db`, and in the older `session` table if the database has one. `time_updated` is kept, so the session stays in place. |
| Rename, Antigravity | Sets `title` in `conversation_summaries` and in the search index `conversations_fts` in `~/.gemini/antigravity-cli/conversation_summaries.db`. |
| Open | Changes nothing itself. Runs `claude --resume <id>`, `codex resume <id>`, `opencode --session <id>` or `agy --conversation <id>`, and rescans the list when that tool exits. |

Rename and move are refused while a Claude process is running in that session or project, because a running Claude would overwrite the change or interleave its own writes. Antigravity rename is refused while `agy` is running, for the same reason. Codex and OpenCode are not blocked: Codex only appends to its index, and OpenCode writes its title in one transaction.

Preview, open, rename and delete work for all four tools. Archive and move work on Claude sessions only.

Claude finds a session only from its project folder, so opening one is refused when that folder is gone. The other tools start in the session's folder, or in the current folder if the session's folder is gone.

After you open an Antigravity session, its shared server may keep running. Rename and delete are then still refused. Run `agy server stop` first.

**Checked and not checked:** OpenCode: its own `opencode session list` shows the new title. Codex: `codex resume <name>` did not find a newly renamed session while the Codex app-server was already running. A restart may fix that; it has not been tried. Antigravity: checked on a copy of its database, not in the `agy` interface. Open and delete: checked with OpenCode 2.6.7 and Codex 0.180.0 on made-up sessions in an empty home folder. Opening an Antigravity conversation was checked only as far as its login screen, with `agy` 1.6.4.

A move onto a path that already has a project is refused rather than merged.

## Development

```sh
just check
just run
just hooks
```

The UI is a single imperative event loop over [tcell](https://github.com/gdamore/tcell): draw, poll a key, update state, draw again.

Three layers. `main` only reads flags, `internal/tui` draws and handles keys, and `internal/sessions` does everything that touches a tool's files, with no terminal code.

| Path | Holds |
| --- | --- |
| `cmd/agentic-manager/main.go` | flags, then `tui.Run` |
| `internal/tui/app.go`, `keys.go`, `actions.go` | UI state and the event loop, key handling per mode, what a key does to a session |
| `internal/tui/screen.go`, `dialog.go`, `preview.go`, `theme.go` | drawing: list rows, modal dialogs, the conversation preview, colors |
| `internal/sessions/session.go`, `paths.go`, `conversation.go` | the session model and scan, delete and archive, path helpers and completion, reading a conversation |
| `internal/sessions/rename.go`, `move.go`, `backup.go` | rename, move a project, back up and import |
| `internal/sessions/harness.go`, `codex.go`, `opencode.go`, `agy.go` | the other tools: shared parts, then one file per tool |

Each `_test.go` sits next to the file it covers. `internal/sessions/helpers_test.go` builds fake tool databases.
