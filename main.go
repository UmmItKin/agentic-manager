package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
)

var (
	projectsDir = filepath.Join(homeDir(), ".claude", "projects")
	archiveDir  = filepath.Join(homeDir(), ".claude", "session-archive")
)

func homeDir() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return h
}

type session struct {
	project string
	path    string
	uuid    string
	mtime   time.Time
	size    int64
	title   string
}

// One JSONL line; the message content is either a string or a list of blocks.
type jsonLine struct {
	Type    string `json:"type"`
	Summary string `json:"summary"`
	IsMeta  bool   `json:"isMeta"`
	Message struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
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
			if b.Type == "text" {
				parts = append(parts, b.Text)
			}
		}
		return strings.Join(parts, " ")
	}
	return ""
}

// First summary line, else the first user message, else "(no title)".
func titleOf(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return "(no title)"
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	for i := 0; i < 300; i++ {
		line, err := r.ReadString('\n')
		if line != "" {
			var o jsonLine
			if json.Unmarshal([]byte(line), &o) == nil {
				if o.Type == "summary" && o.Summary != "" {
					return o.Summary
				}
				if o.Type == "user" && !o.IsMeta {
					t := strings.Join(strings.Fields(userText(o.Message.Content)), " ")
					if t != "" && !strings.HasPrefix(t, "<") && !strings.HasPrefix(t, "[Request interrupted") {
						return t
					}
				}
			}
		}
		if err != nil {
			break
		}
	}
	return "(no title)"
}

func scan(projectFilter string) []session {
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
			out = append(out, session{
				project: name,
				path:    path,
				uuid:    strings.TrimSuffix(f.Name(), ".jsonl"),
				mtime:   info.ModTime(),
				size:    info.Size(),
				title:   titleOf(path),
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].mtime.After(out[j].mtime) })
	return out
}

func humanSize(n int64) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%.1fM", float64(n)/float64(1<<20))
	}
	return fmt.Sprintf("%.0fK", float64(n)/1024)
}

func archiveSession(s session) (string, error) {
	dir := filepath.Join(archiveDir, s.project)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(dir, filepath.Base(s.path))
	if _, err := os.Stat(dest); err == nil {
		dest += fmt.Sprintf(".%d", time.Now().Unix())
	}
	return dest, os.Rename(s.path, dest)
}

func short(uuid string) string {
	if len(uuid) > 8 {
		return uuid[:8]
	}
	return uuid
}

func tail(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		r = r[len(r)-n:]
	}
	return string(r)
}

// Truncate then pad to a terminal width, counting CJK runes as two columns.
func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = runewidth.Truncate(s, w, "")
	if pad := w - runewidth.StringWidth(s); pad > 0 {
		s += strings.Repeat(" ", pad)
	}
	return s
}

type mode int

const (
	modeNormal mode = iota
	modeFilter
	modeConfirm
)

type resumedMsg struct{ err error }

var (
	boldStyle      = lipgloss.NewStyle().Bold(true)
	dimStyle       = lipgloss.NewStyle().Faint(true)
	selStyle       = lipgloss.NewStyle().Reverse(true)
	underlineStyle = lipgloss.NewStyle().Underline(true)
)

type model struct {
	full          []session
	view          []session
	cur           int
	offset        int
	filter        string
	input         string
	mode          mode
	status        string
	pending       *session
	width         int
	height        int
	projectFilter string
}

func newModel(projectFilter string) *model {
	m := &model{projectFilter: projectFilter}
	m.reload()
	return m
}

func (m *model) Init() tea.Cmd { return nil }

func (m *model) reload() {
	m.full = scan(m.projectFilter)
	m.applyFilter()
	m.clamp()
}

func (m *model) applyFilter() {
	if m.filter == "" {
		m.view = m.full
		return
	}
	f := strings.ToLower(m.filter)
	m.view = make([]session, 0, len(m.full))
	for _, s := range m.full {
		if strings.Contains(strings.ToLower(s.title+" "+s.project+" "+s.uuid), f) {
			m.view = append(m.view, s)
		}
	}
}

func (m *model) clamp() {
	if len(m.view) == 0 {
		m.cur = 0
		return
	}
	if m.cur < 0 {
		m.cur = 0
	}
	if m.cur >= len(m.view) {
		m.cur = len(m.view) - 1
	}
}

func (m *model) selected() (session, bool) {
	if m.cur < 0 || m.cur >= len(m.view) {
		return session{}, false
	}
	return m.view[m.cur], true
}

func (m *model) removeFromFull(s session) {
	for i := range m.full {
		if m.full[i].path == s.path {
			m.full = append(m.full[:i], m.full[i+1:]...)
			break
		}
	}
	m.applyFilter()
	m.clamp()
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case resumedMsg:
		m.reload()
		if msg.err != nil {
			m.status = "resume failed: " + msg.err.Error()
		} else {
			m.status = "returned from session"
		}
	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m *model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	switch m.mode {
	case modeFilter:
		switch k {
		case "enter":
			m.filter = m.input
			m.input = ""
			m.mode = modeNormal
			m.applyFilter()
			m.clamp()
		case "esc":
			m.mode = modeNormal
			m.input = ""
		case "backspace", "ctrl+h":
			r := []rune(m.input)
			if len(r) > 0 {
				m.input = string(r[:len(r)-1])
			}
		case "ctrl+c":
			return m, tea.Quit
		default:
			if len(msg.Runes) > 0 {
				m.input += string(msg.Runes)
			}
		}
		return m, nil
	case modeConfirm:
		if s := m.pending; s != nil && (k == "y" || k == "Y") {
			if err := os.Remove(s.path); err != nil {
				m.status = "delete failed: " + err.Error()
			} else {
				m.status = "deleted " + short(s.uuid)
				m.removeFromFull(*s)
			}
		} else {
			m.status = "cancelled"
		}
		m.pending = nil
		m.mode = modeNormal
		return m, nil
	}

	m.status = ""
	switch k {
	case "q", "esc", "ctrl+c":
		return m, tea.Quit
	case "j", "down":
		if m.cur < len(m.view)-1 {
			m.cur++
		}
	case "k", "up":
		if m.cur > 0 {
			m.cur--
		}
	case "g":
		m.cur = 0
	case "G":
		if len(m.view) > 0 {
			m.cur = len(m.view) - 1
		}
	case "/":
		m.mode = modeFilter
		m.input = m.filter
	case "R":
		m.reload()
		m.status = fmt.Sprintf("%d sessions", len(m.full))
	case "a":
		if s, ok := m.selected(); ok {
			if dest, err := archiveSession(s); err != nil {
				m.status = "archive failed: " + err.Error()
			} else {
				m.status = "archived " + short(s.uuid) + " -> " + dest
				m.removeFromFull(s)
			}
		}
	case "d":
		if s, ok := m.selected(); ok {
			m.pending = &s
			m.mode = modeConfirm
		}
	case "r":
		if s, ok := m.selected(); ok {
			cmd := exec.Command("claude", "--resume", s.uuid)
			return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
				return resumedMsg{err: err}
			})
		}
	}
	return m, nil
}

func (m *model) View() string {
	if m.width <= 0 {
		return ""
	}
	w := m.width
	var b strings.Builder
	b.WriteString(boldStyle.Render("Claude sessions"))
	b.WriteByte('\n')
	head := fmt.Sprintf("%-8s  %-16s  %6s  %-24s  %s", "id", "date", "size", "project", "title")
	b.WriteString(underlineStyle.Render(fit(head, w)))
	b.WriteByte('\n')
	rows := m.height - 4
	if rows < 1 {
		rows = 1
	}
	if m.cur < m.offset {
		m.offset = m.cur
	}
	if m.cur >= m.offset+rows {
		m.offset = m.cur - rows + 1
	}
	for i := 0; i < rows; i++ {
		idx := m.offset + i
		if idx >= len(m.view) {
			break
		}
		s := m.view[idx]
		line := fmt.Sprintf("%-8s  %-16s  %6s  %-24s  %s",
			short(s.uuid), s.mtime.Format("2006-01-02 15:04"), humanSize(s.size), tail(s.project, 24), s.title)
		line = fit(line, w)
		if idx == m.cur {
			line = selStyle.Render(line)
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	if len(m.view) == 0 {
		b.WriteString(dimStyle.Render("no matching sessions"))
		b.WriteByte('\n')
	}
	f1 := "j/k move  g/G top/bottom  / filter  a archive  d delete  r resume  R refresh  q quit"
	f2 := ""
	switch m.mode {
	case modeFilter:
		f2 = "filter: " + m.input + "_"
	case modeConfirm:
		if m.pending != nil {
			f2 = "delete " + short(m.pending.uuid) + " " + m.pending.title + "? [y/N]"
		}
	default:
		f2 = m.status
		if f2 == "" {
			if m.filter != "" {
				f2 = "filter: " + m.filter + "  "
			}
			if s, ok := m.selected(); ok {
				f2 += s.uuid + "  " + s.path
			}
		}
	}
	b.WriteString(dimStyle.Render(fit(f1, w)))
	b.WriteByte('\n')
	b.WriteString(dimStyle.Render(fit(f2, w)))
	return b.String()
}

func main() {
	var projectFilter string
	flag.StringVar(&projectFilter, "p", "", "only project folders whose name contains this text")
	flag.StringVar(&projectFilter, "project", "", "alias of -p")
	flag.Parse()

	m := newModel(projectFilter)
	if len(m.full) == 0 {
		fmt.Fprintf(os.Stderr, "no sessions under %s\n", projectsDir)
		os.Exit(1)
	}
	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
