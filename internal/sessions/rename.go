package sessions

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

var errRunning = errors.New("session is running; rename it inside Claude with /rename")

type liveSession struct {
	PID       int    `json:"pid"`
	SessionID string `json:"sessionId"`
	Cwd       string `json:"cwd"`
}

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

func isRunning(uuid string) bool {
	for _, li := range liveSessions() {
		if li.SessionID == uuid {
			return true
		}
	}

	return false
}

type titleRecord struct {
	Type        string `json:"type"`
	CustomTitle string `json:"customTitle,omitempty"`
	AgentName   string `json:"agentName,omitempty"`
	SessionID   string `json:"sessionId"`
}

func Rename(s Session, title string) error {
	title = strings.Join(strings.Fields(title), " ")
	if title == "" {
		return errors.New("empty title")
	}

	if err := CanRename(s); err != nil {
		return err
	}

	switch s.Harness {
	case Codex:
		return renameCodex(s, title)
	case OpenCode:
		return renameOpenCode(s, title)
	case Agy:
		return renameAgy(s, title)
	default:
		return renameClaude(s, title)
	}
}

func renameClaude(s Session, title string) error {
	info, err := os.Stat(s.Path)
	if err != nil {
		return err
	}

	f, err := os.OpenFile(s.Path, os.O_RDWR|os.O_APPEND, 0)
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
	_ = enc.Encode(titleRecord{Type: "custom-title", CustomTitle: title, SessionID: s.UUID})
	_ = enc.Encode(titleRecord{Type: "agent-name", AgentName: title, SessionID: s.UUID})

	_, werr := f.Write(buf.Bytes())
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}

	if werr != nil {
		return werr
	}

	_ = os.Chtimes(s.Path, info.ModTime(), info.ModTime())

	return writeTitleFile(s, title)
}

func writeTitleFile(s Session, title string) error {
	p := titlePath(s.Path)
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
