# Move project

Move project re-points a Claude Code project at a new folder path, as if it had always been opened from there. The project folder under `~/.claude/projects` is renamed to the new key, and the `cwd` paths in its transcripts are rewritten. The repo folder itself is not moved. The step order is formally verified, see the `formal-verify-move-project` skill.

## How to get to it (user POV)

- Select a Claude Code session and press `m`. A `Move project` dialog opens with the current path. Press Ctrl-U to clear it, type the new path, press Enter to move, or Escape to cancel. Tab completes folders.
- The move is refused while a session of the project is running.

## Driving it with the pty harness

- A fresh run: `.claude/skills/verify-agentic-manager/scripts/verify.sh launch move-1`. The move changes fixtures, so use a new run for each attempt.
- `.claude/skills/verify-agentic-manager/scripts/verify.sh drive move-1 .claude/skills/verify-agentic-manager/scenarios/move-project.json`. The run has 17 steps and passes when every step is `ok`.
- The scenario filters on `11111111`, presses `m`, types `~/moved-demo` and presses Enter. The result: the status reads `moved to`, the transcript sits under the new project folder, the old folder no longer holds it, and `claude-cwd` returns `moved-demo`.
