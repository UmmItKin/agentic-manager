# Contributing

## Build and check

```sh
just build
just check
just golangci
just hooks
```

The pre-commit hook runs `gofmt`, `go vet`, `golangci-lint` (when installed) and `go test`. A change should leave all of them clean, and `staticcheck ./...` too.

## Layout

Three layers: `cmd/agentic-manager` (flags), `internal/tui` (screen and keys) and `internal/sessions` (everything that touches a tool's files, with no terminal code). The README has the file table. Tests sit next to the code they cover.

## Changing `moveProject`

Its step order is formally verified. Read `.claude/skills/formal-verify-move-project/SKILL.md` first, and run `sh .claude/skills/formal-verify-move-project/scripts/run.sh` after the change.

## Changing the UI

`.claude/skills/verify-agentic-manager/` drives the real terminal UI in a pseudo-terminal on a fake home. Run its scenarios after a change to keys, dialogs or a tool's data handling.

## Commits

One line, Conventional Commits (`feat:`, `fix:`, `refactor:`, `docs:`, `test:`, `build:`). One change per commit.
