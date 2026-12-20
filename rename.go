package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// errRunning is why a Claude session cannot be renamed from here while it runs.
var errRunning = errors.New("session is running; rename it inside Claude with /rename")

// liveSession is a running Claude process, as recorded in its file in the
// sessions folder.
type liveSession struct {
	PID       int    `json:"pid"`
	SessionID string `json:"sessionId"`
	Cwd       string `json:"cwd"`
}

// liveSessions lists the Claude Code processes registered under ~/.claude/sessions.
func liveSessions() []liveSession {
	files, _ := filepath.Glob(filepath.Join(sessionsDir, "*.json"))

	var out []liveSession

	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}

		var li liveSession
		if json.Unmarshal(b, &li) != nil || li.SessionID == "" || li.PID <= 0 {
			continue
		}

		if err := syscall.Kill(li.PID, 0); err == nil || err == syscall.EPERM {
			out = append(out, li)
		}
	}

	return out
}

// isRunning reports whether a live Claude Code process owns the session. A
// running Claude keeps its title in memory and writes it back on exit, so
// touching its transcript would be undone or interleave with its writes.
func isRunning(uuid string) bool {
	for _, li := range liveSessions() {
		if li.SessionID == uuid {
			return true
		}
	}

	return false
}

// titleRecord is a title line in the transcript, in Claude Code's own key order.
type titleRecord struct {
	Type        string `json:"type"`
	CustomTitle string `json:"customTitle,omitempty"`
	AgentName   string `json:"agentName,omitempty"`
	SessionID   string `json:"sessionId"`
}

// renameSession sets a user title in the session's own tool. The caller checks
// canRename first; this checks that the title is not empty. For Claude it
// records the title the way /rename does: custom-title and agent-name lines are
// appended to the transcript, plus <uuid>/custom-title.json. The file's
// modification time is kept, so a rename does not count as activity.
func renameSession(s session, title string) error {
	title = strings.Join(strings.Fields(title), " ")
	if title == "" {
		return errors.New("empty title")
	}

	if err := canRename(s); err != nil {
		return err
	}

	switch s.harness {
	case hCodex:
		return renameCodex(s, title)
	case hOpenCode:
		return renameOpenCode(s, title)
	case hAgy:
		return renameAgy(s, title)
	default:
		return renameClaude(s, title)
	}
}

// renameClaude appends the title records to the transcript, keeping its
// modification time so the list order does not change, then writes the sidecar
// title file.
func renameClaude(s session, title string) error {
	info, err := os.Stat(s.path)
	if err != nil {
		return err
	}

	f, err := os.OpenFile(s.path, os.O_RDWR|os.O_APPEND, 0)
	if err != nil {
		return err
	}

	var buf bytes.Buffer

	if info.Size() > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, info.Size()-1); err != nil {
			_ = f.Close()
			return err
		}

		if last[0] != '\n' {
			buf.WriteByte('\n')
		}
	}

	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(titleRecord{Type: "custom-title", CustomTitle: title, SessionID: s.uuid})
	_ = enc.Encode(titleRecord{Type: "agent-name", AgentName: title, SessionID: s.uuid})

	_, werr := f.Write(buf.Bytes())
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}

	if werr != nil {
		return werr
	}

	_ = os.Chtimes(s.path, info.ModTime(), info.ModTime()) // keeps the list order, so a failure is harmless

	return writeTitleFile(s, title)
}

// writeTitleFile atomically writes the sidecar file Claude Code reads the title from.
func writeTitleFile(s session, title string) error {
	p := titlePath(s.path)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return err
	}

	b, err := json.Marshal(titleFile{CustomTitle: title, By: "user", At: time.Now().UTC().Format("2006-01-02T15:04:05.000Z")})
	if err != nil {
		return err
	}

	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}

	return os.Rename(tmp, p)
}
