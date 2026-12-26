# Changelog

All notable changes to this project. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## Unreleased

### Added
- Tab switches between Claude Code, Codex, OpenCode and Antigravity sessions.
- Preview of a conversation for all four tools.
- Delete and rename for Antigravity sessions. Subagent conversations are hidden from the list and go with their parent.
- Delete for Codex and OpenCode sessions, through each tool's own command.
- `r` opens a session in its own tool. Only Claude Code still needs the project folder to exist.
- `b` backs a session up to a `.tar.gz` under `~/Downloads/agentic-manager-bak/`.
- `i` imports such an archive. It restores under `~`, never overwrites a file, and refuses unsafe paths.
- Dialog text wraps to the screen width.
- Brand colors per tool, and a terminal background that stays transparent.
- MIT license, `.golangci.yml`, and a pre-commit hook for formatting, vet, lint and tests.

### Fixed
- Rename works on a new OpenCode 2 database, which has no `session` table.
- Enter cancels the one-line delete prompt of a small terminal, as its `[y/N]` says. It deleted the session before.

### Changed
- The single `main.go` is split into `cmd/agentic-manager`, `internal/tui` and `internal/sessions`, with the same behavior. Install with `go install github.com/UmmItKin/agentic-manager/cmd/agentic-manager@latest`.
