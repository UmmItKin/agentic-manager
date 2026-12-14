# Rename session

Rename session sets the title a user sees for one session in its own tool. Claude Code gets `custom-title` records in its transcript. Codex gets a `thread_name` line in its session index. OpenCode gets `title` in its database. Antigravity gets `title` in its summary database and search index. The new title shows in the list at once and stays after the TUI quits.

## Sub-features

- `rename-claude` renames a Claude Code session and writes its transcript and `custom-title.json`.
- `rename-codex` renames a Codex session through its session index.
- `rename-opencode` renames an OpenCode session in both of its tables.
- `rename-agy` renames an Antigravity session in its summary table and search index.
- `rename-agy-refused` shows that rename is refused while an `agy` process runs.

## How to get to it (user POV)

- Select a session in the list and press `n`. A `Rename session` dialog opens with the current title. Press Ctrl-U to clear it, type the new title, press Enter to save, or Escape to cancel.
- The footer shows the selected session's id. Check it before you press `n`.

## Driving it with the pty harness

Preconditions:

- A fresh run with a passing doctor: `.claude/skills/verify-agentic-manager/scripts/verify.sh launch rename-1`, then `.claude/skills/verify-agentic-manager/scripts/verify.sh doctor rename-1`. Rename changes fixtures, so use a new run for each attempt.
- No `agy` process is running, for the `rename-agy` scenario only. When one runs, use `rename-agy-refused` instead.

- **Claude.** The scenario filters on `11111111`, checks the filter line, the selected uuid and the title, presses `n`, clears the field, types `renamed claude one` and presses Enter. The result: the status reads `renamed 11111111`, and the store check `claude-title` returns `renamed claude one`.
- **Codex.** Filter on `01f00000`, then `n`, then `renamed codex`. The result: status `renamed 01f00000`, and the index check `codex-index` returns `renamed codex`.
- **OpenCode.** Filter on `ses_fixt`, then `n`, then `renamed opencode`. The result: status `renamed ses_fixt`, and both `opencode-title` and `opencode-title-legacy` return `renamed opencode`.
- **Run all three.** `.claude/skills/verify-agentic-manager/scripts/verify.sh drive rename-1 .claude/skills/verify-agentic-manager/scenarios/rename-session.json`. The run has 45 steps and passes when every step is `ok`.
- **Antigravity.** Only when no `agy` process is running on the machine (the TUI refuses otherwise; an `agy` you did not start is not this verification's to stop). Then run `.claude/skills/verify-agentic-manager/scripts/verify.sh drive agy-1 .claude/skills/verify-agentic-manager/scenarios/rename-agy.json`. The result: `agy-title` returns `renamed agy` and `agy-search` finds 2 rows.
- **Refused while agy runs.** Run `.claude/skills/verify-agentic-manager/scripts/verify.sh drive agy-refused-1 .claude/skills/verify-agentic-manager/scenarios/rename-agy-refused.json`. The result: the status reads `agy is running; close it before renaming its sessions`, no dialog opens, and the store still has `agy fixture`.

## Gotchas

- Claude's rename is refused while a Claude process owns the session. The fixtures have no such process, so this does not apply to the verification run.
- The `rename-agy` scenario fails on a machine where any `agy` process runs. That is the product working as designed, and the scenario then needs `rename-agy-refused` instead.
- Codex: the index line is verified. Whether `codex resume <new name>` finds it while the Codex app-server is already running has not been confirmed. Test that by restarting the app-server, which can disturb live Codex sessions, so ask first.
- Never press `r` in a drive. It runs the real `claude --resume`, which is outside the fixtures.
