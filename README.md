# claude-session-manager

A terminal UI to browse, preview, rename, move and clean up your [Claude Code](https://claude.com/claude-code) sessions.

![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
![TUI](https://img.shields.io/badge/TUI-tcell-7aa2f7)
![Platform](https://img.shields.io/badge/platform-Linux-1a1b26)
![Theme](https://img.shields.io/badge/theme-Tokyo%20Night-d97757)

It reads the same transcripts `/resume` lists (`~/.claude/projects/`), in one list across every project.

## Features

- **Browse** every session with id, date, size, project path and title
- **Preview** the conversation without opening Claude
- **Filter** by title, project or id
- **Rename** a session the way `/rename` does
- **Move** a project to a new folder path, with Tab completion
- **Archive** or **delete** sessions, with their tool results and subagent logs
- **Resume** a session from its own project folder

## Install

```sh
git clone https://github.com/UmmItKin/claude-session-manager && cd claude-session-manager
just install        # builds and copies claude-session to ~/.local/bin
```

Without [just](https://github.com/casey/just):

```sh
go build -o claude-session . && install -m755 claude-session ~/.local/bin/
```

## Usage

```sh
claude-session              # every project
claude-session -p <name>    # only projects whose folder name contains <name>
```

| Key | Action |
| --- | --- |
| `j` `k` `↑` `↓` | move |
| `g` `G` | first / last |
| `Enter` | preview the conversation |
| `/` | filter |
| `n` | rename |
| `m` | move the project to another path |
| `a` | archive |
| `d` | delete (asks first) |
| `r` | resume in Claude |
| `R` | rescan |
| `q` | quit |

## How it works

| Action | What changes on disk |
| --- | --- |
| Rename | Appends `custom-title` and `agent-name` records to the transcript and writes `<id>/custom-title.json`. The file's modification time is kept. |
| Move | Renames the project folder under `~/.claude/projects/` to the new path's key, so memory comes along, and rewrites the `cwd` paths in its transcripts. Nothing else in a transcript is touched. Your repo folder is not moved. |
| Archive | Moves the transcript and its `<id>/` folder to `~/.claude/session-archive/<project>/`. Move them back to undo. |
| Delete | Removes the transcript and its `<id>/` folder. Not reversible. |

Rename and move are refused while a Claude process is running in that session or project, because a running Claude would overwrite the change or interleave its own writes.

A move onto a path that already has a project is refused rather than merged.

## Development

```sh
just check    # gofmt, vet, test, build
just run      # build and open the TUI
```

The UI is a single imperative event loop over [tcell](https://github.com/gdamore/tcell): draw, poll a key, update state, draw again.
