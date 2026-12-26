# Open session

Open session starts the selected session in its own tool. The TUI steps aside while the tool runs, then shows the list again with `returned from session`.

## Sub-features

- `open-codex` runs `codex resume <id>`.
- `open-opencode` runs `opencode --session <id>`.
- `open-agy` runs `agy --conversation <id>`.
- `open-claude` runs `claude --resume <id>`. `preview-conversation.json` covers it.

## How to get to it (user POV)

- Select a session in the list and press `r`.
- Quit the tool to return to the list.

## Driving it with the pty harness

Preconditions:

- A fresh run with a passing doctor: `.claude/skills/verify-agentic-manager/scripts/verify.sh launch open-1`, then `.claude/skills/verify-agentic-manager/scripts/verify.sh doctor open-1`. No `agy` process is running.

- **Open.** Filter on the id, check the selected id, press `r`. The result: the status reads `returned from session`, and the store check `tool-call` returns the command for that tool.
- **Run it.** `.claude/skills/verify-agentic-manager/scripts/verify.sh drive open-1 .claude/skills/verify-agentic-manager/scenarios/other-tools.json`. It has 90 steps.

## Gotchas

- The stubs exit at once, so a drive does not show that a real tool starts.
- The status line hides the selected id. Press `g` to clear it before the next change.
