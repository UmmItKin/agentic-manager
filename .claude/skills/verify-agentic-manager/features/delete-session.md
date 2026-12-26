# Delete session

Delete session removes one session of any tool. For Claude Code it removes the transcript and its `<id>/` folder. For Codex and OpenCode the app runs the tool's own delete command. For Antigravity the app deletes it. Pressing `d` opens a confirm menu that defaults to Delete, so the choice has to be made on purpose. Deleting cannot be undone. Archive and move work on Claude sessions only.

## Sub-features

- `delete-confirm` opens the confirm menu for the selected session.
- `delete-cancel` cancels with Escape, and the file stays.
- `delete-run` deletes the transcript and its folder when Delete is chosen.
- `delete-other-tools` deletes a Codex, OpenCode or Antigravity session, and its subagent sessions.

## How to get to it (user POV)

- Select a session and press `d`. The menu shows `Delete` (selected) and `Cancel`. With subagent sessions it also says how many go with it.
- Press Enter to confirm the selected option, Escape to cancel, or `y` to delete at once.

## Driving it with the pty harness

Preconditions:

- A fresh run with a passing doctor: `.claude/skills/verify-agentic-manager/scripts/verify.sh launch delete-1`, then `.claude/skills/verify-agentic-manager/scripts/verify.sh doctor delete-1`. Deletion is permanent, so use a new run for each attempt.

- **Open the menu.** Filter on `22222222` and check the selected uuid, then press `d`. The result: `Delete session?` appears.
- **Cancel.** Press Escape. The result: the status reads `cancelled`, and the store check `claude-exists` returns `true`.
- **Delete.** Press `d` again, then Enter. The result: the status reads `deleted 22222222`, and `claude-exists` returns `false`.
- **Run it.** `.claude/skills/verify-agentic-manager/scripts/verify.sh drive delete-1 .claude/skills/verify-agentic-manager/scenarios/delete-session.json`. It has 19 steps.
- **Other tools.** Run `.claude/skills/verify-agentic-manager/scripts/verify.sh drive delete-2 .claude/skills/verify-agentic-manager/scenarios/other-tools.json` on a fresh run. The result: each status reads `deleted <id> and <n> subagent conversations`, the row is gone, and the store check is empty. For Codex and OpenCode, `tool-call` returns the delete command.

## Gotchas

- Enter on the menu deletes when Delete is highlighted, which is the default. Check that the menu is open before pressing Enter.
- On a small terminal the menu becomes a one-line `[y/N]` prompt. There Enter cancels and only `y` deletes.
- A cancelled delete must leave the file exactly where it was. Confirm with the store check, not only the status line.
- The Codex and OpenCode stubs do the deleting in a drive, so the drive proves the command sent, not what the real tool removes.
- Antigravity delete is refused while any `agy` process runs on the machine.
