# agentic-manager verification map

This directory is the maintained source for verifying the user-facing behavior of agentic-manager, the terminal UI for Claude Code, Codex, OpenCode and Antigravity sessions. Read the index before driving the TUI, then use the matching feature file as the recipe.

## Baseline preconditions

- Launch with `.claude/skills/verify-agentic-manager/scripts/verify.sh launch <run>`. The run gets its own HOME with one fixture session per tool.
- Run `.claude/skills/verify-agentic-manager/scripts/verify.sh doctor <run>` and require `doctor: ok`.
- Never drive a run that was not launched for the attempt at hand. Mutating scenarios change the fixtures, so each attempt gets a new run.
- Filters use ids, which no other session shares. Plain words are a trap: the filter also matches the project folder path, and that path contains the run name.

## Driving conventions

- Start every scenario by waiting for `All sessions`, then filter on a unique id, not on a tool name.
- Before any change (`n`, `d`, Enter on a preview) check the filter line and the selected uuid in the footer.
- Read stored values with `inspect` steps. Do not trust the status line alone.
- Run every drive through `.claude/skills/verify-agentic-manager/scripts/verify.sh drive <run> <scenario.json>`.
- Run `cleanup <run>` after every drive, including failed ones. Evidence is kept.

## Proof and skip reporting

- Each drive saves a screen snapshot for each `snapshot` step and a failure screen when a step fails.
- Each drive saves `steps.jsonl`, `summary.json` (with the build revision and binary sha256) and the raw terminal transcript.
- Store checks come from `inspect` steps, which read the tool's own files and databases.
- Report a path that could not be reached with the step that failed and the state that blocked it.

## Feature entry contract

Each feature file starts with an H1 title and one paragraph describing the user-visible behavior. It then uses exactly four H2 sections in this order: `Sub-features`, `How to get to it (user POV)`, `Driving it with the pty harness`, `Gotchas`.

## Features

- [Browse sessions](./browse-sessions.md) covers the list of all four tools and the `/` filter.
- [Rename session](./rename-session.md) covers renaming in each tool, and the refusal while `agy` runs.
- [Preview conversation](./preview-conversation.md) covers the preview for every tool.
- [Move project](./move-project.md) covers the `m` dialog that re-points a Claude project at a new path.
- [Delete session](./delete-session.md) covers the confirm menu, cancel, and delete for every tool.
- [Open session](./open-session.md) covers `r`, which opens a session in its own tool.
