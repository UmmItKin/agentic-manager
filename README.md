# claude-session-manager

A small terminal UI for the sessions Claude Code stores under
`~/.claude/projects/` — the same list `/resume` shows, with filtering,
archiving, deleting, previewing and resuming.

It is one imperative event loop over tcell: draw, poll a key, mutate the
state, draw again. No UI framework. The colours are a Tokyo Night dark
palette with a Claude-style terracotta accent.

## Build and run

```sh
go build -o claude-session .
./claude-session             # every project
./claude-session -p <name>   # only project folders whose name matches
```

Install it on `PATH`:

```sh
install -m755 claude-session ~/.local/bin/
```

## Keys

| Key | Action |
| --- | --- |
| `j` / `k`, arrows | move |
| `g` / `G` | first / last |
| `Enter` | preview the conversation (`j`/`k` scroll, `q` back) |
| `/` | filter by title, project or id (Enter applies, Esc cancels) |
| `n` | rename: edit the title (same records as `/rename`; refused while the session is running) |
| `m` | move: re-point the selected session's whole project to another folder path. The project folder under `~/.claude/projects/` is renamed to the new path's name (memory goes with it) and the `cwd` paths in its transcripts are rewritten. `Tab` completes the folder path. The repo folder itself is not moved. Refused while a session in the project is running |
| `a` | archive: move the session file to `~/.claude/session-archive/<project>/` |
| `d` | delete the session file (menu: `↑`/`↓` select, `Enter` confirm, `Esc` cancel) |
| `r` | resume: run `claude --resume <session-id>`, then return to the list |
| `R` | rescan |
| `q` | quit |

Archiving is reversible: move the file back into
`~/.claude/projects/<project>/`. Deleting is not.

## Tests

```sh
go test ./...
```
