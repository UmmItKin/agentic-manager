# Browse sessions

Browse sessions shows every Claude Code, Codex, OpenCode and Antigravity (`agy`) session in one list, newest first, with the tool, id, date, size, project path and title. A `/` filter narrows the list by title, project, id or tool.

## Sub-features

- `browse-all` lists the sessions of all four tools with their titles.
- `browse-filter` narrows the list with `/` and shows the filter in the footer.
- `browse-refresh` rescans the list with `R` after a change outside the TUI.

## How to get to it (user POV)

- Start `agentic-manager` (or `agentic-manager -p <name>` to show only projects whose folder name contains `<name>`).
- Press `/` in the list, type text, and press Enter to apply the filter.
- Press `R` in the list to rescan.

## Driving it with the pty harness

Preconditions:

- A run exists and its doctor passes: `.claude/skills/verify-agentic-manager/scripts/verify.sh launch browse-1`, then `.claude/skills/verify-agentic-manager/scripts/verify.sh doctor browse-1`.

- **Open the list.** The scenario waits for the title `Claude sessions`. The result: the list shows the fixture titles `claude fixture one`, `codex fixture thread`, `opencode fixture` and `agy fixture`. Run `.claude/skills/verify-agentic-manager/scripts/verify.sh drive browse-1 .claude/skills/verify-agentic-manager/scenarios/browse-sessions.json`.
- **Filter.** The scenario presses `/`, types `01f00000` (the Codex id) and presses Enter. The result: the footer reads `filter: 01f00000`, the Codex row stays, and the Claude and agy rows are gone.
- **Proof.** Snapshots `all-four-tools` and `filtered-codex` are saved under `.verify/evidence/browse-1/browse-sessions-<stamp>/screens/`.

## Gotchas

- Filter tokens are matched against the project folder path too. Pick a run name that does not contain the token you filter on: a run named `agy-1` makes every Claude session match `agy`.
- Use the id as the filter token, not the tool name, for the same reason.
- Titles are cut to the column width. Assert a title short enough to fit.
