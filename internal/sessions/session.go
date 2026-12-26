package sessions

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const NoTitle = "(no title)"

type Session struct {
	Harness Harness
	Project string
	Path    string
	UUID    string
	CWD     string
	MTime   time.Time
	Size    int64
	Title   string
}

type jsonLine struct {
	Type        string `json:"type"`
	Summary     string `json:"summary"`
	IsMeta      bool   `json:"isMeta"`
	Cwd         string `json:"cwd"`
	CustomTitle string `json:"customTitle"`
	AITitle     string `json:"aiTitle"`
	Message     struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type titleFile struct {
	CustomTitle string `json:"customTitle"`
	By          string `json:"by,omitempty"`
	At          string `json:"at,omitempty"`
}

func titlePath(transcript string) string {
	return filepath.Join(strings.TrimSuffix(transcript, ".jsonl"), "custom-title.json")
}

func userText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}

	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &blocks) == nil {
		var parts []string

		for _, b := range blocks {
			if strings.EqualFold(b.Type, "text") {
				parts = append(parts, b.Text)
			}
		}

		return strings.Join(parts, " ")
	}

	return ""
}

func isNoise(t string) bool {
	return strings.HasPrefix(t, "<") || strings.HasPrefix(t, "[Request interrupted")
}

type metaScan struct {
	custom, ai, first, cwd string
}

func (m *metaScan) add(line []byte) {
	var o jsonLine
	if json.Unmarshal(line, &o) != nil {
		return
	}

	if m.cwd == "" {
		m.cwd = o.Cwd
	}

	switch {
	case o.Type == "custom-title":
		m.custom = o.CustomTitle
	case o.Type == "ai-title":
		m.ai = o.AITitle
	case m.first != "":
	case o.Type == "summary":
		m.first = o.Summary
	case o.Type == "user" && !o.IsMeta:
		if t := strings.Join(strings.Fields(userText(o.Message.Content)), " "); !isNoise(t) {
			m.first = t
		}
	}
}

func (m *metaScan) done(i int) bool {
	return i >= 300 || (m.first != "" && m.cwd != "")
}

func readMeta(path string) (title, cwd string) {
	f, err := os.Open(path)
	if err != nil {
		return NoTitle, ""
	}
	defer closeQuietly(f)

	var m metaScan

	r := bufio.NewReaderSize(f, 1<<20)
	for i := 0; ; i++ {
		line, err := r.ReadBytes('\n')
		isTitle := bytes.HasPrefix(line, []byte(`{"type":"custom-title"`)) ||
			bytes.HasPrefix(line, []byte(`{"type":"ai-title"`))

		if isTitle || !m.done(i) {
			m.add(line)
		}

		if err != nil {
			break
		}
	}

	if m.custom == "" {
		var side titleFile
		if b, err := os.ReadFile(titlePath(path)); err == nil && json.Unmarshal(b, &side) == nil {
			m.custom = side.CustomTitle
		}
	}

	for _, t := range []string{m.custom, m.ai, m.first} {
		if t != "" {
			return t, m.cwd
		}
	}

	return NoTitle, m.cwd
}

func Scan(projectFilter string) []Session {
	out := scanClaude(projectFilter)
	f := strings.ToLower(projectFilter)

	for _, src := range []func() []Session{scanCodex, scanOpenCode, scanAgy} {
		for _, s := range src() {
			if f == "" || strings.Contains(strings.ToLower(s.CWD), f) {
				out = append(out, s)
			}
		}
	}

	slices.SortFunc(out, func(a, b Session) int { return b.MTime.Compare(a.MTime) })

	return out
}

func SameSession(a, b Session) bool {
	return a.Harness == b.Harness && a.UUID == b.UUID && a.Path == b.Path
}

func scanClaude(projectFilter string) []Session {
	entries, err := os.ReadDir(ProjectsDir)
	if err != nil {
		return nil
	}

	filter := strings.ToLower(projectFilter)

	var out []Session

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}

		name := e.Name()
		if filter != "" && !strings.Contains(strings.ToLower(name), filter) {
			continue
		}

		files, err := os.ReadDir(filepath.Join(ProjectsDir, name))
		if err != nil {
			continue
		}

		for _, f := range files {
			if f.IsDir() || !strings.HasSuffix(f.Name(), ".jsonl") {
				continue
			}

			path := filepath.Join(ProjectsDir, name, f.Name())

			info, err := f.Info()
			if err != nil {
				continue
			}

			title, cwd := readMeta(path)
			out = append(out, Session{
				Project: name,
				Path:    path,
				UUID:    strings.TrimSuffix(f.Name(), ".jsonl"),
				CWD:     cwd,
				MTime:   info.ModTime(),
				Size:    info.Size(),
				Title:   title,
			})
		}
	}

	slices.SortFunc(out, func(a, b Session) int { return b.MTime.Compare(a.MTime) })

	return out
}

func HumanSize(n int64) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%.1fM", float64(n)/float64(1<<20))
	}

	return fmt.Sprintf("%.0fK", float64(n)/1024)
}

func sidecarDir(s Session) string {
	dir := strings.TrimSuffix(s.Path, ".jsonl")
	if filepath.Base(dir) != s.UUID {
		return ""
	}

	if st, err := os.Lstat(dir); err != nil || !st.IsDir() {
		return ""
	}

	return dir
}

func Archive(s Session) (string, error) {
	dir := filepath.Join(archiveDir, s.Project)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}

	dest, suffix := filepath.Join(dir, filepath.Base(s.Path)), ""
	if _, err := os.Stat(dest); err == nil {
		suffix = fmt.Sprintf(".%d", time.Now().Unix())
		dest += suffix
	}

	side := sidecarDir(s)
	if err := os.Rename(s.Path, dest); err != nil {
		return "", err
	}

	if side != "" {
		if err := os.Rename(side, filepath.Join(dir, s.UUID+suffix)); err != nil {
			return dest, fmt.Errorf("transcript archived, its folder was not: %w", err)
		}
	}

	return dest, nil
}

func ShortID(uuid string) string {
	if len(uuid) > 8 {
		return uuid[:8]
	}

	return uuid
}

func Delete(s Session) (int, error) {
	switch s.Harness {
	case Claude:
		return deleteClaude(s)
	case Codex:
		return deleteWithTool(s, "delete", "--force", s.UUID)
	case OpenCode:
		return deleteWithTool(s, "session", "delete", s.UUID)
	case Agy:
		if procRunning("agy") {
			return 0, ErrAgyBusy
		}

		return deleteAgy(s)
	default:
		return 0, fmt.Errorf("cannot delete a session of unknown tool %d", s.Harness)
	}
}

func deleteClaude(s Session) (int, error) {
	side := sidecarDir(s)
	if err := os.Remove(s.Path); err != nil {
		return 0, err
	}

	if side != "" {
		_ = os.RemoveAll(side)
	}

	return 1, nil
}

func deleteWithTool(s Session, args ...string) (int, error) {
	kids := Subagents(s)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, s.Harness.String(), args...)
	cmd.WaitDelay = time.Second

	out, err := cmd.CombinedOutput()
	if err == nil {
		return 1 + kids, nil
	}

	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if last := lines[len(lines)-1]; last != "" {
		err = fmt.Errorf("%s (%w)", last, err)
	}

	return 0, err
}
