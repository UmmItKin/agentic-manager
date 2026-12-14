# Delete session

Delete session removes one Claude Code session: its transcript and its `<id>/` folder. Pressing `d` opens a confirm menu that defaults to Delete, so the choice has to be made on purpose. Deleting cannot be undone. Archive and move are not covered by this map.

## Sub-features

- `delete-confirm` opens the confirm menu for the selected session.
- `delete-cancel` cancels with Escape, and the file stays.
- `delete-run` deletes the transcript and its folder when Delete is chosen.

## How to get to it (user POV)

- Select a Claude session and press `d`. The menu shows `Delete` (selected) and `Cancel`.
- Press Enter to confirm the selected option, Escape to cancel, or `y` to delete at once.

## Driving it with the pty harness

Preconditions:

- A fresh run with a passing doctor: `.claude/skills/verify-agentic-manager/scripts/verify.sh launch delete-1`, then `.claude/skills/verify-agentic-manager/scripts/verify.sh doctor delete-1`. Deletion is permanent, so use a new run for each attempt.

- **Open the menu.** Filter on `22222222` and check the selected uuid, then press `d`. The result: `Delete session?` appears.
- **Cancel.** Press Escape. The result: the status reads `cancelled`, and the store check `claude-exists` returns `true`.
- **Delete.** Press `d` again, then Enter. The result: the status reads `deleted 22222222`, and `claude-exists` returns `false`.
- **Run it.** `.claude/skills/verify-agentic-manager/scripts/verify.sh drive delete-1 .claude/skills/verify-agentic-manager/scenarios/delete-session.json`. It has 19 steps.

## Gotchas

- Enter on the menu deletes when Delete is highlighted, which is the default. Check that the menu is open before pressing Enter.
- A cancelled delete must leave the file exactly where it was. Confirm with the store check, not only the status line.
- Delete is refused for the other three tools, with the same status line as the other Claude-only keys.
