# Preview conversation

Preview conversation shows the text messages of a Claude Code session inside the TUI without opening Claude. Escape or `q` returns to the list. Other tools have no preview, and the TUI says so.

## Sub-features

- `preview-open` opens the last messages of a Claude session with Enter.
- `preview-back` returns to the list with Escape.
- `preview-refused` shows that the other tools have no preview.

## How to get to it (user POV)

- Select a Claude session in the list and press Enter.
- In the preview, press `j` or `k` to scroll, `g` or `G` for the top and bottom, and Escape or `q` to go back.

## Driving it with the pty harness

Preconditions:

- A fresh run with a passing doctor: `.claude/skills/verify-agentic-manager/scripts/verify.sh launch preview-1`, then `.claude/skills/verify-agentic-manager/scripts/verify.sh doctor preview-1`.

- **Open a Claude preview.** Filter on `11111111`, check the selected uuid, press Enter. The result: the header `✳ preview` appears and the message `reply to claude fixture one` is shown.
- **Back to the list.** Press Escape. The result: the header `✳ Claude sessions` returns and `✳ preview` is gone.
- **OpenCode is refused.** Filter on `ses_fixt`, check the selected id, press Enter. The result: the status reads `opencode sessions: only rename (n) is supported`, and no preview opens.
- **Run it.** `.claude/skills/verify-agentic-manager/scripts/verify.sh drive preview-1 .claude/skills/verify-agentic-manager/scenarios/preview-conversation.json`. It has 26 steps.

## Gotchas

- The footer always shows `enter preview`, so a bare `preview` check passes on the list. Check the header `✳ preview` instead.
- The previews show user and assistant text only. Tool calls and tool results are skipped on purpose.
- Only the last 200 messages of a transcript are shown.
