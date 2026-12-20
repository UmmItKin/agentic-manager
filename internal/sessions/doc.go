// Package sessions finds, reads and changes the sessions of Claude Code,
// Codex, OpenCode and Antigravity (agy).
//
// It owns everything that touches a tool's files or database: listing
// sessions, reading a conversation, renaming, deleting, archiving, moving a
// Claude project to a new folder, and backing sessions up to a .tar.gz and
// restoring them. It knows nothing about the terminal.
package sessions
