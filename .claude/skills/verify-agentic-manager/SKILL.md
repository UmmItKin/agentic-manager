---
name: verify-agentic-manager
description: Drive the real agentic-manager terminal UI in a pseudo-terminal on an isolated fake HOME, and prove that browsing, renaming, previewing, opening and deleting sessions work for Claude Code, Codex, OpenCode and Antigravity (agy). Use when verifying a change to agentic-manager, its session handling, or its key bindings, or when asked to show the TUI works.
---

# Verify agentic-manager

The surface is one terminal UI, a Go program built on tcell. Users reach it as `agentic-manager`, which lists sessions from four tools and renames, previews, opens, deletes and moves them. A verification run starts the real binary in a pseudo-terminal, presses the keys a user presses, reads the rendered screen, and checks the tools' own files and databases.

Everything the TUI reads or writes comes from `$HOME`. Each run gets its own HOME under `.verify/runs/<run>/home`, seeded with one fixture session per tool, so the real `~/.claude`, `~/.codex`, `~/.local/share/opencode` and `~/.gemini` are never opened. Evidence goes to `.verify/evidence/<run>/` and survives cleanup.

The run's HOME also has `bin/` with stubs named `claude`, `codex`, `opencode` and `agy`. `drive` puts that folder first in `PATH`, so no real tool ever starts. A stub appends its name and arguments as one line to `<home>/tool-calls.log`. For `codex delete --force <id>` and `opencode session delete <id>` it also deletes the session and its subagent sessions from the fake database. It exits 0.

Needs: Python 3 with `venv` (the wrapper installs `pyte` into `.verify/venv` on first use), Go, and `git`. The machine needs no tmux.

## Launch

```sh
.claude/skills/verify-agentic-manager/scripts/verify.sh launch <run>
```

`<run>` is a short name such as `browse-1`. The command builds `.verify/bin/agentic-manager-verify` from the working tree, makes `.verify/runs/<run>/home` with the fixtures, and writes `state.json` with the build revision and the binary's sha256. It refuses to reuse a run name, so clean up first.

Fixtures, with the ids scenarios rely on:

| Tool | Session id | Title shown |
| --- | --- | --- |
| Claude Code | `11111111-1111-4111-8111-111111111111` | `claude fixture one` |
| Claude Code | `22222222-2222-4222-8222-222222222222` | `claude fixture two` |
| Codex | `01f00000-0000-7000-8000-000000000001` | `codex fixture thread` |
| OpenCode | `ses_fixture0000000000000001` | `opencode fixture` |
| Antigravity | `a6e10000-0000-4000-8000-000000000001` | `agy fixture` |

The Codex and OpenCode fixtures hold one question and one reply each. The OpenCode session has one subagent session, `ses_child00000000000000001`, which the list does not show.

## Doctor

```sh
.claude/skills/verify-agentic-manager/scripts/verify.sh doctor <run>
```

Read-only. It checks that the binary is unchanged since launch, that HOME is the run's own folder and not the real home, and that each tool's fixture and stub are present. It also says when an `agy` process is running on the machine. That process is not this run's, and it makes the Antigravity rename refuse. A failing check means do not drive the run.

## Drive

```sh
.claude/skills/verify-agentic-manager/scripts/verify.sh drive <run> .claude/skills/verify-agentic-manager/scenarios/<name>.json
```

A scenario is a JSON file of steps, run in order against the live TUI:

- `{"wait": "text"}` waits up to 10 s for text on the screen.
- `{"expect": "text"}` and `{"absent": "text"}` check the screen now.
- `{"type": "abc"}` types characters, `{"key": "ENTER"}` presses a named key. Named keys: `ENTER`, `ESC`, `TAB`, `BACKSPACE`, `UP`, `DOWN`, `CTRL-U`, `CTRL-C`. Any other key string is sent as typed.
- `{"snapshot": "name"}` saves the rendered screen.
- `{"inspect": "<check>", "arg": "...", "equals": "..."}` reads a stored value (`claude-title`, `claude-exists`, `codex-index`, `opencode-title`, `opencode-title-legacy`, `agy-title`, `agy-search`, `codex-title`, `claude-cwd`, `path-exists`, `tool-call`) and compares it. `path-exists` takes a glob under HOME. `tool-call` takes a tool name and reads the last line its stub logged, or an empty string.
- `{"sleep": 1}` pauses.

The run ends with `q`. The exit code must be 0. A failing step stops the scenario, saves `failure.txt`, and the drive exits 1.

The scenarios in `scenarios/` and what they cover:

- `browse-sessions.json`: all four tools in the list, and the `/` filter.
- `rename-session.json`: rename for Claude, Codex and OpenCode, with a store check after each.
- `rename-agy.json`: rename for Antigravity. Needs no `agy` process running.
- `rename-agy-refused.json`: the refusal while an `agy` process runs.
- `move-project.json`: the `m` dialog re-points a Claude project at a new path, with a store check that the folder and the transcript's cwd moved.
- `preview-conversation.json`: the Claude preview, Escape back, opening the Claude session with `r`, and the OpenCode preview.
- `other-tools.json`: for Codex, OpenCode and Antigravity, open with `r` and delete with `d`. It also previews Codex and OpenCode, and checks that `a` is refused. Needs no `agy` process running.
- `backup-import.json`: `b` backs up a session and `i` imports it again.
- `delete-session.json`: the confirm menu, cancel, and delete.

Mutating scenarios change the fixtures. Launch a new run for each one. Before every change (`n`, `d`, Enter on a preview) the scenarios check the filter line and the selected uuid in the footer, so a wrong row cannot be changed.

## Evidence

Each drive writes `.verify/evidence/<run>/<scenario>-<stamp>/`:

- `screens/NN-<name>.txt`, one rendered screen per snapshot, plus `NN-failure.txt` when a step fails.
- `steps.jsonl`, one line per step with its result and any value an `inspect` read.
- `summary.json`, with `ok`, `exit_code`, the build `revision`, and `binary_sha256`.
- `transcript.bin`, the raw bytes the TUI wrote to the terminal.

Evidence is kept by cleanup. Quote the evidence path in the report, and say which revision and which binary produced it.

## Cleanup

```sh
.claude/skills/verify-agentic-manager/scripts/verify.sh cleanup <run>
```

Cleanup stops only processes whose environment has this run's HOME, then removes `.verify/runs/<run>`. It never matches processes by name, and it leaves the evidence in place. Run it after every drive, including failed ones, so no TUI process or fixture is left behind.

## Helpers

- `scripts/verify.sh` is the entry point. It runs `scripts/verify.py` with the project's `.verify/venv`, creating the venv on first use.
- `scripts/verify.py` holds the subcommands `launch`, `doctor`, `drive`, `inspect` and `cleanup`. `verify.sh inspect <run> <check> <arg>` prints one stored value for debugging.

## Gotchas

- The filter matches the project folder path as well as title, id and tool. A run named `agy-1` makes every Claude session match the filter `agy`. Filter on ids, which are unique.
- The footer always contains `enter preview`, so checking for the word `preview` passes on the list. Check the header `✳ preview` instead.
- `r` in a drive runs the stub, not the real tool. Never remove `<home>/bin` from `PATH`.
- Codex: the rename is verified in the session index. Whether `codex resume <new name>` finds it while the Codex app-server is already running is not confirmed. A restart would test it, but would disturb live Codex sessions, so ask first.
- Antigravity: rename and delete are refused while any `agy` process runs, including one the user started. That is the intended behavior. Run `rename-agy` and `other-tools` only when none runs, and `rename-agy-refused` when one does.

## Feature map

The maintained map is in `features/`. Read `features/README.md` first, then the feature file for the change, and extend the map when a feature gains a user path.
