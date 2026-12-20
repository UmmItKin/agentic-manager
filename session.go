package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// noTitle is shown for a session that has no title yet.
const noTitle = "(no title)"

// session is one conversation of one tool, as the list shows it.
type session struct {
	harness harness
	project string
	path    string
	uuid    string
	cwd     string
	mtime   time.Time
	size    int64
	title   string
}

// jsonLine is one line of a transcript. Message content is either a string or
// a list of blocks.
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

// titleFile is <uuid>/custom-title.json, which Claude Code keeps beside the transcript.
type titleFile struct {
	CustomTitle string `json:"customTitle"`
	By          string `json:"by,omitempty"`
	At          string `json:"at,omitempty"`
}

// titlePath is where Claude Code keeps a transcript's custom title, inside its sidecar folder.
func titlePath(transcript string) string {
	return filepath.Join(strings.TrimSuffix(transcript, ".jsonl"), "custom-title.json")
}

// userText returns the text of a user message, whether it is a plain string or a list of blocks.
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
			if b.Type == "text" {
				parts = append(parts, b.Text)
			}
		}

		return strings.Join(parts, " ")
	}

	return ""
}

// isNoise reports text that is not a real prompt: a tag the tool injected, or
// the notice left when the user interrupts a turn.
func isNoise(t string) bool {
	return strings.HasPrefix(t, "<") || strings.HasPrefix(t, "[Request interrupted")
}

// metaScan gathers the title candidates and the working directory from the
// records of one transcript.
type metaScan struct {
	custom, ai, first, cwd string
}

// add reads one transcript line into the scan.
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

// done reports that the scan no longer needs the lines at index i, other than
// title records.
func (m *metaScan) done(i int) bool {
	return i >= 300 || (m.first != "" && m.cwd != "")
}

// readMeta returns the display title and the session's first working directory.
// Like /resume, a custom title wins over an AI title, wherever each one appears;
// then come the summary and the first user message. Title records sit near the
// end of the file, so every line is read but only the useful ones are parsed.
func readMeta(path string) (title, cwd string) {
	f, err := os.Open(path)
	if err != nil {
		return noTitle, ""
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

	return noTitle, m.cwd
}

// scan lists sessions from every supported tool, newest first. The project
// filter matches a Claude project folder name, or the working directory for
// the other tools.
func scan(projectFilter string) []session {
	out := scanClaude(projectFilter)
	f := strings.ToLower(projectFilter)

	for _, src := range []func() []session{scanCodex, scanOpenCode, scanAgy} {
		for _, s := range src() {
			if f == "" || strings.Contains(strings.ToLower(s.cwd), f) {
				out = append(out, s)
			}
		}
	}

	slices.SortFunc(out, func(a, b session) int { return b.mtime.Compare(a.mtime) }) // newest first

	return out
}

// sameSession reports whether two rows are one session. Other tools keep many
// sessions in one file, so the path alone does not identify a session.
func sameSession(a, b session) bool {
	return a.harness == b.harness && a.uuid == b.uuid && a.path == b.path
}

// scanClaude reads Claude Code's transcripts under ~/.claude/projects.
func scanClaude(projectFilter string) []session {
	entries, err := os.ReadDir(projectsDir)
	if err != nil {
		return nil
	}

	filter := strings.ToLower(projectFilter)

	var out []session

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}

		name := e.Name()
		if filter != "" && !strings.Contains(strings.ToLower(name), filter) {
			continue
		}

		files, err := os.ReadDir(filepath.Join(projectsDir, name))
		if err != nil {
			continue
		}

		for _, f := range files {
			if f.IsDir() || !strings.HasSuffix(f.Name(), ".jsonl") {
				continue
			}

			path := filepath.Join(projectsDir, name, f.Name())

			info, err := f.Info()
			if err != nil {
				continue
			}

			title, cwd := readMeta(path)
			out = append(out, session{
				project: name,
				path:    path,
				uuid:    strings.TrimSuffix(f.Name(), ".jsonl"),
				cwd:     cwd,
				mtime:   info.ModTime(),
				size:    info.Size(),
				title:   title,
			})
		}
	}

	slices.SortFunc(out, func(a, b session) int { return b.mtime.Compare(a.mtime) }) // newest first

	return out
}

// humanSize formats a byte count in K, or in M from 1 MiB.
func humanSize(n int64) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%.1fM", float64(n)/float64(1<<20))
	}

	return fmt.Sprintf("%.0fK", float64(n)/1024)
}

// sidecarDir is <uuid>/, where Claude Code keeps a session's tool results,
// subagent logs and custom title. It returns "" when the session has none.
func sidecarDir(s session) string {
	dir := strings.TrimSuffix(s.path, ".jsonl")
	if filepath.Base(dir) != s.uuid {
		return ""
	}

	if st, err := os.Lstat(dir); err != nil || !st.IsDir() {
		return ""
	}

	return dir
}

// archiveSession moves the transcript and its <uuid>/ folder into the archive.
func archiveSession(s session) (string, error) {
	dir := filepath.Join(archiveDir, s.project)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}

	dest, suffix := filepath.Join(dir, filepath.Base(s.path)), ""
	if _, err := os.Stat(dest); err == nil {
		suffix = fmt.Sprintf(".%d", time.Now().Unix())
		dest += suffix
	}

	side := sidecarDir(s)
	if err := os.Rename(s.path, dest); err != nil {
		return "", err
	}

	if side != "" {
		if err := os.Rename(side, filepath.Join(dir, s.uuid+suffix)); err != nil {
			return dest, fmt.Errorf("transcript archived, its folder was not: %w", err)
		}
	}

	return dest, nil
}

// short is the first 8 characters of an id.
func short(uuid string) string {
	if len(uuid) > 8 {
		return uuid[:8]
	}

	return uuid
}
