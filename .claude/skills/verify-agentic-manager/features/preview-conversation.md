# Preview conversation

Preview conversation shows the text messages of a session inside the TUI without opening its tool. It works for Claude Code, Codex, OpenCode and Antigravity. Escape or `q` returns to the list.

## Sub-features

- `preview-open` opens the last messages of a session with Enter.
- `preview-back` returns to the list with Escape.
- `preview-other-tools` shows Codex and OpenCode messages without reasoning text.

## How to get to it (user POV)

- Select a session in the list and press Enter.
- In the preview, press `j` or `k` to scroll, `g` or `G` for the top and bottom, and Escape or `q` to go back.

## Driving it with the pty harness

Preconditions:

- A fresh run with a passing doctor: `.claude/skills/verify-agentic-manager/scripts/verify.sh launch preview-1`, then `.claude/skills/verify-agentic-manager/scripts/verify.sh doctor preview-1`.

- **Open a Claude preview.** Filter on `11111111`, check the selected uuid, press Enter. The result: the header `✳ preview` appears and the message `reply to claude fixture one` is shown.
- **Back to the list.** Press Escape. The result: the header `✳ All sessions` returns and `✳ preview` is gone.
- **Open an OpenCode preview.** Filter on `ses_fixt`, check the selected id, press Enter. The result: `opencode fixture question` and `opencode fixture reply` show, and the reasoning text does not. Escape returns to the list.
- **Codex.** `other-tools.json` opens the Codex preview. The result: `codex fixture question` and `codex fixture reply` show.
- **Run it.** `.claude/skills/verify-agentic-manager/scripts/verify.sh drive preview-1 .claude/skills/verify-agentic-manager/scenarios/preview-conversation.json`. It has 34 steps. It also opens the Claude session with `r`.

## Gotchas

- In the preview, `q` goes back to the list. End a scenario on the list, so that the final `q` quits.
- The footer always shows `enter preview`, so a bare `preview` check passes on the list. Check the header `✳ preview` instead.
- The previews show user and assistant text only. Tool calls and tool results are skipped on purpose.
- Only the last 200 messages of a transcript are shown.
