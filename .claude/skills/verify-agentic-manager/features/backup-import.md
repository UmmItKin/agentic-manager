# Backup and import

`b` backs up the selected session to a `.tar.gz`, after a dialog asks for the path. `i` imports a backup: a dialog asks which `.tar.gz`, and its files go back under `~`. Neither changes an existing session, and an import never overwrites a file.

## How to get to it (user POV)

- Select a Claude, Codex or agy session and press `b`. The dialog suggests `~/Downloads/agentic-manager-bak/<tool>-<id>-<date>.tar.gz`. Edit it, press Enter.
- Press `i` anywhere in the list. The dialog asks for the archive. Its files go back where they were.

## Driving it with the pty harness

- Start a fresh run: `.claude/skills/verify-agentic-manager/scripts/verify.sh launch bi-1`.
- Run `.claude/skills/verify-agentic-manager/scripts/verify.sh drive bi-1 .claude/skills/verify-agentic-manager/scenarios/backup-import.json`. It has 41 steps: press Enter on the default folder and see the "that is a folder" error inside the dialog, type a path longer than the dialog and check that it wraps with its start and end both visible, back up `claude fixture one` to `~/bk/one.tar.gz`, delete the session, import the backup, then import again.
- The result: the status reads `backed up`, then `imported`, the store check `claude-exists` is `false` after the delete and `true` after the import, and the second import is refused with `already exists`.

## Gotchas

- Paths in the status line are cut at the terminal width, so a refusal names the file, not its whole path.
- Dialog text wraps at the screen width (up to 80 columns), so a long path shows in full on several rows. The pty is fixed at 120 columns, so narrow screens are covered by `TestWrapRowsFollowTheScreenAndKeepEveryRune` only.
- agy and Codex keep their list entries in databases that a backup does not hold, so restored agy files do not appear in the list.
