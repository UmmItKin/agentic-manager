package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"
)

const hint = "j/k move  g/G  enter preview  / filter  a archive  n rename  b backup  i import  m move  d delete  r resume  R refresh  q quit"

var (
	projectsDir = filepath.Join(homeDir(), ".claude", "projects")
	archiveDir  = filepath.Join(homeDir(), ".claude", "session-archive")
	sessionsDir = filepath.Join(homeDir(), ".claude", "sessions")
)

func homeDir() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return h
}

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

// One JSONL line; the message content is either a string or a list of blocks.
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
			if b.Type == "text" {
				parts = append(parts, b.Text)
			}
		}
		return strings.Join(parts, " ")
	}
	return ""
}

// readMeta returns the display title and the session's first working directory.
// Like /resume, a custom title wins over an AI title, wherever each one appears;
// then come the summary and the first user message. Title records sit near the
// end of the file, so every line is read but only the useful ones are parsed.
func readMeta(path string) (title, cwd string) {
	f, err := os.Open(path)
	if err != nil {
		return "(no title)", ""
	}
	defer f.Close()
	var custom, ai, first string
	r := bufio.NewReaderSize(f, 1<<20)
	for i := 0; ; i++ {
		line, err := r.ReadBytes('\n')
		isTitle := bytes.HasPrefix(line, []byte(`{"type":"custom-title"`)) ||
			bytes.HasPrefix(line, []byte(`{"type":"ai-title"`))
		if isTitle || (i < 300 && (first == "" || cwd == "")) {
			var o jsonLine
			if json.Unmarshal(line, &o) == nil {
				if cwd == "" {
					cwd = o.Cwd
				}
				switch {
				case o.Type == "custom-title":
					custom = o.CustomTitle
				case o.Type == "ai-title":
					ai = o.AITitle
				case first != "":
				case o.Type == "summary":
					first = o.Summary
				case o.Type == "user" && !o.IsMeta:
					t := strings.Join(strings.Fields(userText(o.Message.Content)), " ")
					if !strings.HasPrefix(t, "<") && !strings.HasPrefix(t, "[Request interrupted") {
						first = t
					}
				}
			}
		}
		if err != nil {
			break
		}
	}
	if custom == "" {
		var side titleFile
		if b, err := os.ReadFile(titlePath(path)); err == nil && json.Unmarshal(b, &side) == nil {
			custom = side.CustomTitle
		}
	}
	for _, t := range []string{custom, ai, first} {
		if t != "" {
			return t, cwd
		}
	}
	return "(no title)", cwd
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
	sort.Slice(out, func(i, j int) bool { return out[i].mtime.After(out[j].mtime) })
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
	sort.Slice(out, func(i, j int) bool { return out[i].mtime.After(out[j].mtime) })
	return out
}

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
	if err := os.MkdirAll(dir, 0o755); err != nil {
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

func short(uuid string) string {
	if len(uuid) > 8 {
		return uuid[:8]
	}
	return uuid
}

// tail keeps the end of a long path, marked with a leading "…", and cuts at a
// "/" so no folder name is shown half.
func tail(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	t := string(r[len(r)-(n-1):])
	if i := strings.Index(t, "/"); i >= 0 {
		t = t[i:]
	}
	return "…" + t
}

// prettyPath collapses the home directory to "~".
func prettyPath(p string) string {
	home := homeDir()
	if home != "" && strings.HasPrefix(p, home) {
		return "~" + p[len(home):]
	}
	return p
}

// Truncate to a terminal width, counting CJK runes as two columns.
func clip(s string, w int) string {
	if w <= 0 {
		return ""
	}
	return runewidth.Truncate(s, w, "")
}

// put draws text at (x, y), clipped at maxX, and returns the next free column.
func put(scr tcell.Screen, x, y, maxX int, style tcell.Style, text string) int {
	for _, r := range clip(text, maxX-x) {
		w := runewidth.RuneWidth(r)
		if w < 1 {
			w = 1
		}
		scr.SetContent(x, y, r, nil, style)
		x += w
	}
	return x
}

func fill(scr tcell.Screen, x, y, maxX int, style tcell.Style) {
	for ; x < maxX; x++ {
		scr.SetContent(x, y, ' ', nil, style)
	}
}

type mode int

const (
	modeNormal mode = iota
	modeFilter
	modeConfirm
	modePreview
	modeRename
	modeMove
	modeBackup
	modeImport
)

type previewLine struct {
	text  string
	style tcell.Style
}

// Tokyo Night dark palette with a Claude-style terracotta accent.
var (
	colBg      = tcell.ColorDefault // the terminal's own background, so a blurred or transparent window shows through
	colFg      = tcell.NewHexColor(0xc0caf5)
	colComment = tcell.NewHexColor(0x565f89)
	colBlue    = tcell.NewHexColor(0x7aa2f7)
	colCyan    = tcell.NewHexColor(0x7dcfff)
	colGreen   = tcell.NewHexColor(0x9ece6a)
	colYellow  = tcell.NewHexColor(0xe0af68)
	colPurple  = tcell.NewHexColor(0xbb9af7)
	colAccent  = tcell.NewHexColor(0xd97757)
	colRed     = tcell.NewHexColor(0xf7768e)
	colSelBg   = tcell.NewHexColor(0x292e42)
	colModalBg = tcell.NewHexColor(0x16161e)

	styleNormal = tcell.StyleDefault.Background(colBg).Foreground(colFg)
	styleBold   = styleNormal.Bold(true)
	styleDim    = styleNormal.Foreground(colComment)
	styleHeader = styleNormal.Foreground(colComment)
	styleTitle  = styleNormal.Foreground(colAccent).Bold(true)
	styleID     = styleNormal.Foreground(colBlue)
	styleDate   = styleNormal.Foreground(colYellow)
	styleYellow = styleNormal.Foreground(colYellow)
	styleSize   = styleNormal.Foreground(colGreen)
	stylePath   = styleNormal.Foreground(colPurple)
	styleAccent = styleNormal.Foreground(colAccent)
	styleCyan   = styleNormal.Foreground(colCyan)
	styleRed    = styleNormal.Foreground(colRed).Bold(true)
	styleUser   = styleNormal.Foreground(colCyan).Bold(true)
	styleClaude = styleNormal.Foreground(colAccent).Bold(true)

	styleBackdrop = tcell.StyleDefault.Background(tcell.ColorDefault).Foreground(tcell.NewHexColor(0x343850))

	styleModalBg    = tcell.StyleDefault.Background(colModalBg)
	styleModal      = styleModalBg.Foreground(colFg)
	styleModalTitle = styleModalBg.Foreground(colRed).Bold(true)
	styleModalDim   = styleModalBg.Foreground(colComment)
	styleModalSel   = tcell.StyleDefault.Background(colSelBg).Foreground(colFg)
	styleBorder     = styleModalBg.Foreground(colRed)
)

type app struct {
	full      []session
	view      []session
	cur       int
	offset    int
	filter    string
	tool      int // 0 shows every tool, n shows harness n-1; Tab cycles it
	input     string
	mode      mode
	pending   *session
	confirm   int
	kids      int // agy subagent conversations that a delete would take with it
	status    string
	project   string
	moveFrom  string
	importErr string // why Enter did nothing, shown inside the dialog
	cands     []string
	preview   []previewLine
	pvOffset  int
	pvRows    int
}

func (a *app) reload() {
	a.full = scan(a.project)
	a.applyFilter()
	a.clamp()
}

func (a *app) applyFilter() {
	f := strings.ToLower(a.filter)
	a.view = make([]session, 0, len(a.full))
	for _, s := range a.full {
		if a.tool != 0 && int(s.harness) != a.tool-1 {
			continue
		}
		if f == "" || strings.Contains(strings.ToLower(s.title+" "+s.project+" "+s.uuid+" "+s.harness.String()), f) {
			a.view = append(a.view, s)
		}
	}
}

// nextTool moves to the next tool that has sessions, or back to all, so Tab
// never lands on a tool that is not installed.
func (a *app) nextTool() {
	for n := 0; n <= int(hAgy)+1; n++ {
		a.tool = (a.tool + 1) % (int(hAgy) + 2)
		if a.tool == 0 {
			return
		}
		for _, s := range a.full {
			if int(s.harness) == a.tool-1 {
				return
			}
		}
	}
}

func (a *app) clamp() {
	if len(a.view) == 0 {
		a.cur = 0
		return
	}
	if a.cur < 0 {
		a.cur = 0
	}
	if a.cur >= len(a.view) {
		a.cur = len(a.view) - 1
	}
}

func (a *app) selected() (session, bool) {
	if a.cur < 0 || a.cur >= len(a.view) {
		return session{}, false
	}
	return a.view[a.cur], true
}

func (a *app) move(d int) {
	a.cur += d
	a.clamp()
}

func (a *app) remove(s session) {
	for i := range a.full {
		if sameSession(a.full[i], s) {
			a.full = append(a.full[:i], a.full[i+1:]...)
			break
		}
	}
	a.applyFilter()
	a.clamp()
}

func (a *app) run(scr tcell.Screen) {
	scr.HideCursor()
	for {
		a.draw(scr)
		switch ev := scr.PollEvent().(type) {
		case *tcell.EventResize:
			scr.Sync()
		case *tcell.EventKey:
			if a.key(scr, ev) {
				return
			}
		}
	}
}

// key handles one key event; it returns true when the UI should quit.
func (a *app) key(scr tcell.Screen, ev *tcell.EventKey) bool {
	if ev.Key() == tcell.KeyCtrlC {
		return true
	}
	switch a.mode {
	case modeFilter:
		a.filterKey(ev)
		return false
	case modeConfirm:
		a.confirmKey(ev)
		return false
	case modePreview:
		a.previewKey(ev)
		return false
	case modeRename:
		a.renameKey(ev)
		return false
	case modeMove:
		a.moveKey(ev)
		return false
	case modeBackup:
		a.backupKey(ev)
		return false
	case modeImport:
		a.importKey(ev)
		return false
	}
	return a.normalKey(scr, ev)
}

func (a *app) normalKey(scr tcell.Screen, ev *tcell.EventKey) bool {
	a.status = ""
	switch ev.Key() {
	case tcell.KeyUp:
		a.move(-1)
	case tcell.KeyDown:
		a.move(1)
	case tcell.KeyEnter:
		if s, ok := a.selected(); ok && (s.harness == hAgy || a.claudeOnly(s)) {
			w, _ := scr.Size()
			a.preview = buildPreview(s, w)
			a.pvOffset = 0
			a.mode = modePreview
		}
	case tcell.KeyHome:
		a.cur = 0
	case tcell.KeyEnd:
		a.cur = len(a.view) - 1
		a.clamp()
	case tcell.KeyTab:
		a.nextTool()
		a.cur, a.offset = 0, 0
		a.applyFilter()
	case tcell.KeyEsc:
		return true
	case tcell.KeyRune:
		switch ev.Rune() {
		case 'q':
			return true
		case 'j':
			a.move(1)
		case 'k':
			a.move(-1)
		case 'g':
			a.cur = 0
		case 'G':
			a.cur = len(a.view) - 1
			a.clamp()
		case '/':
			a.mode = modeFilter
			a.input = ""
		case 'a':
			a.archiveSelected()
		case 'm':
			if s, ok := a.selected(); ok && a.claudeOnly(s) {
				old := projectPath(s.project)
				if projectRunning(s.project, old) {
					a.status = errProjectRunning.Error()
					break
				}
				a.pending = &s
				a.moveFrom = old
				a.input = prettyPath(old)
				a.mode = modeMove
			}
		case 'i':
			a.importErr = ""
			os.MkdirAll(expandPath(backupDir), 0o755) // so the folder exists and Tab can list it
			a.input = backupDir + "/"
			a.mode = modeImport
		case 'b':
			if s, ok := a.selected(); ok {
				if _, err := backupRoots(s); err != nil {
					a.status = err.Error()
					break
				}
				a.pending = &s
				a.input = backupDefault(s)
				a.mode = modeBackup
			}
		case 'n':
			if s, ok := a.selected(); ok {
				if err := canRename(s); err != nil {
					a.status = err.Error()
					break
				}
				a.pending = &s
				a.input = s.title
				if s.title == "(no title)" {
					a.input = ""
				}
				a.mode = modeRename
			}
		case 'd':
			if s, ok := a.selected(); ok && (s.harness == hAgy || a.claudeOnly(s)) {
				a.pending = &s
				a.confirm = 0
				a.kids = 0
				if s.harness == hAgy {
					a.kids = agySubagents(s.uuid)
				}
				a.mode = modeConfirm
			}
		case 'r':
			if s, ok := a.selected(); ok && a.claudeOnly(s) {
				a.resume(scr, s)
			}
		case 'R':
			a.reload()
			a.status = fmt.Sprintf("%d sessions", len(a.full))
		}
	}
	return false
}

func (a *app) filterKey(ev *tcell.EventKey) {
	switch ev.Key() {
	case tcell.KeyEnter:
		a.filter = a.input
		a.input = ""
		a.mode = modeNormal
		a.applyFilter()
		a.clamp()
	case tcell.KeyEsc:
		a.mode = modeNormal
		a.input = ""
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		r := []rune(a.input)
		if len(r) > 0 {
			a.input = string(r[:len(r)-1])
		}
	case tcell.KeyRune:
		a.input += string(ev.Rune())
	}
}

func (a *app) confirmKey(ev *tcell.EventKey) {
	s := a.pending
	if s == nil {
		a.mode = modeNormal
		return
	}
	cancel := func() {
		a.pending = nil
		a.mode = modeNormal
		a.status = "cancelled"
	}
	switch ev.Key() {
	case tcell.KeyEsc:
		cancel()
	case tcell.KeyEnter:
		a.pending = nil
		a.mode = modeNormal
		if a.confirm == 0 {
			a.deleteSession(*s)
		} else {
			a.status = "cancelled"
		}
	case tcell.KeyUp:
		if a.confirm > 0 {
			a.confirm--
		}
	case tcell.KeyDown:
		if a.confirm < 1 {
			a.confirm++
		}
	case tcell.KeyRune:
		switch ev.Rune() {
		case 'k':
			if a.confirm > 0 {
				a.confirm--
			}
		case 'j':
			if a.confirm < 1 {
				a.confirm++
			}
		case 'y', 'Y':
			a.pending = nil
			a.mode = modeNormal
			a.deleteSession(*s)
		case 'n', 'N', 'q':
			cancel()
		}
	}
}

func (a *app) deleteSession(s session) {
	if s.harness == hAgy {
		if procRunning("agy") {
			a.status = errAgyBusy.Error()
			return
		}
		n, err := deleteAgy(s)
		if n > 0 {
			a.reload()
			a.status = fmt.Sprintf("deleted %s and %d subagent conversations", short(s.uuid), n-1)
		}
		if err != nil {
			a.status = "delete failed: " + err.Error()
		}
		return
	}
	side := sidecarDir(s)
	if err := os.Remove(s.path); err != nil {
		a.status = "delete failed: " + err.Error()
		return
	}
	if side != "" {
		os.RemoveAll(side)
	}
	a.remove(s)
	a.status = "deleted " + short(s.uuid)
}

var errRunning = errors.New("session is running; rename it inside Claude with /rename")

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
	}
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
			f.Close()
			return err
		}
		if last[0] != '\n' {
			buf.WriteByte('\n')
		}
	}
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.Encode(titleRecord{Type: "custom-title", CustomTitle: title, SessionID: s.uuid})
	enc.Encode(titleRecord{Type: "agent-name", AgentName: title, SessionID: s.uuid})
	_, werr := f.Write(buf.Bytes())
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return werr
	}
	os.Chtimes(s.path, info.ModTime(), info.ModTime())

	p := titlePath(s.path)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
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

func (a *app) setTitle(s session, title string) {
	for i := range a.full {
		if sameSession(a.full[i], s) {
			a.full[i].title = title
			break
		}
	}
	a.applyFilter()
}

// editInput applies one key to the one-line text field in a.input and
// reports whether the key accepted or cancelled the edit.
func (a *app) editInput(ev *tcell.EventKey) (accept, cancel bool) {
	switch ev.Key() {
	case tcell.KeyEnter:
		return true, false
	case tcell.KeyEsc:
		return false, true
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		r := []rune(a.input)
		if len(r) > 0 {
			a.input = string(r[:len(r)-1])
		}
	case tcell.KeyCtrlU:
		a.input = ""
	case tcell.KeyRune:
		a.input += string(ev.Rune())
	}
	return false, false
}

func (a *app) renameKey(ev *tcell.EventKey) {
	s := a.pending
	if s == nil {
		a.mode = modeNormal
		return
	}
	accept, cancel := a.editInput(ev)
	switch {
	case cancel:
		a.pending = nil
		a.mode = modeNormal
		a.status = "cancelled"
	case accept:
		a.pending = nil
		a.mode = modeNormal
		title := strings.Join(strings.Fields(a.input), " ")
		if title == "" {
			a.status = "cancelled"
			return
		}
		if err := renameSession(*s, title); err != nil {
			a.status = "rename failed: " + err.Error()
			return
		}
		a.setTitle(*s, title)
		a.status = "renamed " + short(s.uuid)
	}
}

var errProjectRunning = errors.New("a session in this project is running; close Claude first")

// projectKey is how Claude Code names a project folder: every character that
// is not an ASCII letter or digit becomes "-".
var nonAlnum = regexp.MustCompile(`[^A-Za-z0-9]`)

func projectKey(path string) string { return nonAlnum.ReplaceAllString(path, "-") }

// expandPath turns "~/x" or a relative path into a clean absolute path.
func expandPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "~" || strings.HasPrefix(p, "~/") {
		p = filepath.Join(homeDir(), p[1:])
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	return filepath.Clean(p)
}

// projectPath returns the folder a project was created for: the first
// working directory in its transcripts whose key is the project's folder name.
func projectPath(project string) string {
	files, _ := filepath.Glob(filepath.Join(projectsDir, project, "*.jsonl"))
	for _, f := range files {
		if _, cwd := readMeta(f); cwd != "" && projectKey(cwd) == project {
			return cwd
		}
	}
	return ""
}

// projectRunning reports whether a live Claude Code process works in the project.
func projectRunning(project, path string) bool {
	live := liveSessions()
	if len(live) == 0 {
		return false
	}
	files, _ := filepath.Glob(filepath.Join(projectsDir, project, "*.jsonl"))
	own := map[string]bool{}
	for _, f := range files {
		own[strings.TrimSuffix(filepath.Base(f), ".jsonl")] = true
	}
	for _, li := range live {
		if own[li.SessionID] || (path != "" && (li.Cwd == path || strings.HasPrefix(li.Cwd, path+"/"))) {
			return true
		}
	}
	return false
}

func jsonEscape(s string) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.Encode(s)
	b := bytes.TrimSpace(buf.Bytes())
	return b[1 : len(b)-1]
}

// replaceCwd rewrites "cwd" values that equal from or lie under it. It works
// on the raw bytes so every other byte of the transcript stays as it was, and
// it matches only real keys: a copy quoted inside a tool result has backslashes.
func replaceCwd(data []byte, from, to string) ([]byte, bool) {
	prefix := append([]byte(`"cwd":"`), jsonEscape(from)...)
	repl := append([]byte(`"cwd":"`), jsonEscape(to)...)
	var out []byte
	changed := false
	rest := data
	for {
		i := bytes.Index(rest, prefix)
		if i < 0 {
			break
		}
		end := i + len(prefix)
		out = append(out, rest[:i]...)
		if end < len(rest) && (rest[end] == '"' || rest[end] == '/') {
			out = append(out, repl...)
			changed = true
		} else {
			out = append(out, prefix...)
		}
		rest = rest[end:]
	}
	if !changed {
		return data, false
	}
	return append(out, rest...), true
}

// savedFile is a transcript as it was before a move, kept so a failed move can
// put it back exactly.
type savedFile struct {
	path  string
	data  []byte
	mode  os.FileMode
	mtime time.Time
}

// writeAtomic replaces a transcript's content through a temp file in the same
// folder, keeping its mode and modification time.
func writeAtomic(path string, data []byte, mode os.FileMode, mtime time.Time) error {
	tmp := path + ".mv.tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	os.Chtimes(tmp, mtime, mtime)
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// restore puts every saved transcript back as it was before the move.
func restore(saved []savedFile) error {
	var first error
	for _, sf := range saved {
		if err := writeAtomic(sf.path, sf.data, sf.mode, sf.mtime); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// moveProject re-points a project at newPath, as if the folder had always been
// opened from there: the project folder is renamed to the new key (memory and
// per-session folders go with it) and the "cwd" paths in its transcripts are
// rewritten. Nothing outside ~/.claude/projects is touched, and the repo
// folder itself is not moved. It returns the new folder name and the number of
// transcripts rewritten.
func moveProject(project, newPath string) (string, int, error) {
	newPath = expandPath(newPath)
	if newPath == "" || newPath == "/" {
		return "", 0, errors.New("empty path")
	}
	newKey := projectKey(newPath)
	if newKey == project {
		return "", 0, errors.New("that is the project's current path")
	}
	oldPath := projectPath(project)
	if projectRunning(project, oldPath) {
		return "", 0, errProjectRunning
	}
	src := filepath.Join(projectsDir, project)
	dst := filepath.Join(projectsDir, newKey)
	if _, err := os.Lstat(dst); err == nil {
		return "", 0, errors.New("a project for that path already exists")
	}
	files, _ := filepath.Glob(filepath.Join(src, "*.jsonl"))
	subagents, _ := filepath.Glob(filepath.Join(src, "*", "subagents", "*.jsonl"))
	// Read every transcript before anything changes. An unreadable one refuses
	// the move, and the kept bytes let a failed move put the others back.
	var saved []savedFile
	for _, f := range append(files, subagents...) {
		info, err := os.Stat(f)
		if err != nil {
			return "", 0, fmt.Errorf("cannot read %s; the project was not moved: %w", filepath.Base(f), err)
		}
		data, err := os.ReadFile(f)
		if err != nil {
			return "", 0, fmt.Errorf("cannot read %s; the project was not moved: %w", filepath.Base(f), err)
		}
		saved = append(saved, savedFile{f, data, info.Mode().Perm(), info.ModTime()})
	}
	// Rewrite the transcripts, then rename the folder. A failure at either step
	// puts every changed transcript back, so the project is either fully moved
	// or unchanged, and the same move can be retried.
	var changed []savedFile
	fail := func(cause error) (string, int, error) {
		if rerr := restore(changed); rerr != nil {
			return "", 0, fmt.Errorf("could not move (%v), and could not restore the transcripts (%v); check the files under %s", cause, rerr, src)
		}
		return "", 0, fmt.Errorf("could not move (%v); the project and its transcripts are unchanged, so retry the move", cause)
	}
	if oldPath != "" {
		for _, sf := range saved {
			out, touched := replaceCwd(sf.data, oldPath, newPath)
			if !touched {
				continue
			}
			if err := writeAtomic(sf.path, out, sf.mode, sf.mtime); err != nil {
				return fail(err)
			}
			changed = append(changed, sf)
		}
	}
	if err := os.Rename(src, dst); err != nil {
		return fail(err)
	}
	return newKey, len(changed), nil
}

// completeDir completes the last path segment of p against the folders on
// disk, like Tab in a shell: one match is finished with "/", several extend to
// their common prefix. It returns the new text and the matching folder names.
func completeDir(p string) (string, []string) { return completePath(p, false) }

// completePath is completeDir that also offers files when files is true.
func completePath(p string, files bool) (string, []string) {
	if p == "~" {
		return "~/", nil
	}
	i := strings.LastIndex(p, "/")
	if i < 0 {
		return p, nil
	}
	dir, prefix := p[:i+1], p[i+1:]
	entries, err := os.ReadDir(expandPath(dir))
	if err != nil {
		return p, nil
	}
	var names []string
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, prefix) || (strings.HasPrefix(name, ".") && !strings.HasPrefix(prefix, ".")) {
			continue
		}
		if st, err := os.Stat(filepath.Join(expandPath(dir), name)); err == nil && (files || st.IsDir()) {
			names = append(names, name)
		}
	}
	switch len(names) {
	case 0:
		return p, nil
	case 1:
		if st, err := os.Stat(filepath.Join(expandPath(dir), names[0])); err == nil && !st.IsDir() {
			return dir + names[0], nil
		}
		return dir + names[0] + "/", nil
	}
	common := names[0]
	for _, n := range names[1:] {
		for !strings.HasPrefix(n, common) {
			common = common[:len(common)-1]
		}
	}
	if len(common) > len(prefix) {
		return dir + common, names
	}
	return p, names
}

func (a *app) backupKey(ev *tcell.EventKey) {
	s := a.pending
	if s == nil {
		a.mode = modeNormal
		return
	}
	if ev.Key() == tcell.KeyTab {
		a.input, _ = completeDir(a.input)
		return
	}
	accept, cancel := a.editInput(ev)
	switch {
	case cancel:
		a.pending = nil
		a.mode = modeNormal
		a.status = "cancelled"
	case accept:
		a.pending = nil
		a.mode = modeNormal
		if strings.TrimSpace(a.input) == "" {
			a.status = "cancelled"
			return
		}
		dest, n, err := backupSession(*s, a.input)
		if err != nil {
			a.status = "backup failed: " + err.Error()
			return
		}
		a.status = fmt.Sprintf("backed up %d files to %s", n, prettyPath(dest))
	}
}

// importKey asks which .tar.gz to import. Backups hold paths relative to the
// home folder, so the files always go back under ~.
func (a *app) importKey(ev *tcell.EventKey) {
	a.importErr = ""
	if ev.Key() == tcell.KeyTab {
		a.input, _ = completePath(a.input, true)
		return
	}
	accept, cancel := a.editInput(ev)
	switch {
	case cancel:
		a.mode = modeNormal
		a.status = "cancelled"
	case accept:
		in := strings.TrimSpace(a.input)
		if in == "" {
			a.mode = modeNormal
			a.status = "cancelled"
			return
		}
		if st, err := os.Stat(expandPath(in)); err != nil {
			a.importErr = "no such file: " + prettyPath(expandPath(in))
			return
		} else if st.IsDir() {
			a.importErr = "that is a folder; press Tab to pick the .tar.gz inside"
			return
		}
		a.mode = modeNormal
		n, agy, err := importArchive(in, "~")
		a.reload()
		if err != nil {
			a.status = "import failed: " + err.Error()
			return
		}
		a.status = fmt.Sprintf("imported %d file(s) under ~", n)
		if agy {
			a.status += " (agy lists conversations from its database, so those will not show up)"
		}
	}
}

func (a *app) moveKey(ev *tcell.EventKey) {
	s := a.pending
	if s == nil {
		a.mode = modeNormal
		return
	}
	if ev.Key() == tcell.KeyTab {
		a.input, a.cands = completeDir(a.input)
		return
	}
	a.cands = nil
	accept, cancel := a.editInput(ev)
	switch {
	case cancel:
		a.pending = nil
		a.mode = modeNormal
		a.status = "cancelled"
	case accept:
		a.pending = nil
		a.mode = modeNormal
		if strings.TrimSpace(a.input) == "" {
			a.status = "cancelled"
			return
		}
		newKey, n, err := moveProject(s.project, a.input)
		a.reload()
		if err != nil {
			a.status = "move failed: " + err.Error()
			return
		}
		a.status = fmt.Sprintf("moved to %s (%d transcripts updated)", newKey, n)
	}
}

// drawMove overlays the move-project prompt with the new folder name as a preview.
func (a *app) drawMove(scr tcell.Screen, w, h int) {
	s := a.pending
	if s == nil {
		return
	}
	count := 0
	for _, x := range a.full {
		if x.project == s.project {
			count++
		}
	}
	old := prettyPath(a.moveFrom)
	if old == "" {
		old = "(unknown)"
	}
	np := expandPath(a.input)
	hint, hintStyle := "-> "+projectKey(np), styleModalDim
	if strings.TrimSpace(a.input) == "" {
		hint = ""
	} else if projectKey(np) == s.project {
		hint, hintStyle = "same as the current path", styleModalWarn
	} else if _, err := os.Lstat(filepath.Join(projectsDir, projectKey(np))); err == nil {
		hint, hintStyle = "a project for that path already exists", styleModalWarn
	} else if _, err := os.Stat(np); err != nil {
		hint, hintStyle = "folder does not exist yet; "+hint, styleModalWarn
	}
	lines := []dlgLine{
		{"Move project", styleModalAccent, false},
		{"", styleModal, false},
		{fmt.Sprintf("%d sessions  %s", count, s.project), styleModalDim, false},
	}
	lines = append(lines, wrapRows("from  ", old, w, styleModal)...)
	lines = append(lines, wrapRows("to    > ", a.input+"_", w, styleModal)...)
	lines = append(lines, wrapRows("      ", hint, w, hintStyle)...)
	if len(a.cands) > 0 {
		shown := a.cands
		more := ""
		if len(shown) > 6 {
			shown, more = shown[:6], "  ..."
		}
		lines = append(lines, dlgLine{"      " + strings.Join(shown, "/  ") + "/" + more, styleModalAccent, false})
	}
	lines = append(lines,
		dlgLine{"", styleModal, false},
		dlgLine{"[Tab] Complete    [Enter] Move    [Esc] Cancel", styleModalDim, false},
	)
	if !drawDialog(scr, w, h, lines, styleBorderAccent, 58) {
		put(scr, 0, h-1, w, styleCyan, "move to: "+tailWidth(a.input, w-11)+"_")
	}
}

// claudeOnly reports whether s is a Claude session. The other tools support
// rename only, so every other action refuses them rather than touch their files.
func (a *app) claudeOnly(s session) bool {
	if s.harness == hClaude {
		return true
	}
	a.status = s.harness.String() + " sessions: only rename (n) is supported"
	if s.harness == hAgy {
		a.status = "agy sessions: only rename (n), preview and delete (d) are supported"
	}
	return false
}

func (a *app) archiveSelected() {
	s, ok := a.selected()
	if !ok || !a.claudeOnly(s) {
		return
	}
	dest, err := archiveSession(s)
	if err != nil {
		a.status = "archive failed: " + err.Error()
		return
	}
	a.remove(s)
	a.status = "archived " + short(s.uuid) + " -> " + dest
}

// resumeDir is the folder to start claude in. claude finds a session by id
// from anywhere, but it carries on in the directory it was started in, so
// starting elsewhere would make the session's tools run in the wrong folder.
func resumeDir(s session) string {
	if s.cwd != "" && projectKey(s.cwd) == s.project {
		return s.cwd
	}
	return projectPath(s.project)
}

func (a *app) resume(scr tcell.Screen, s session) {
	dir := resumeDir(s)
	if dir == "" {
		a.status = "resume failed: cannot tell which folder this project belongs to"
		return
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		a.status = "resume failed: " + prettyPath(dir) + " does not exist (press m to move the project)"
		return
	}
	if err := scr.Suspend(); err != nil {
		a.status = "suspend failed: " + err.Error()
		return
	}
	cmd := exec.Command("claude", "--resume", s.uuid)
	cmd.Dir = dir
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err := cmd.Run()
	if rerr := scr.Resume(); rerr != nil {
		a.status = "resume screen failed: " + rerr.Error()
		return
	}
	scr.Sync()
	a.reload()
	if err != nil {
		a.status = "resume failed: " + err.Error()
		return
	}
	a.status = "returned from session"
}

type message struct {
	role string
	text string
}

// readConversation collects the last limit text messages of a session.
func readConversation(path string, limit int) []message {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	var msgs []message
	for {
		line, err := r.ReadString('\n')
		if line != "" {
			var o jsonLine
			if json.Unmarshal([]byte(line), &o) == nil && (o.Type == "user" || o.Type == "assistant") && !o.IsMeta {
				t := strings.Join(strings.Fields(userText(o.Message.Content)), " ")
				if t != "" && !strings.HasPrefix(t, "<") && !strings.HasPrefix(t, "[Request interrupted") {
					role := "you"
					if o.Type == "assistant" {
						role = "claude"
					}
					msgs = append(msgs, message{role: role, text: t})
				}
			}
		}
		if err != nil {
			break
		}
	}
	if limit > 0 && len(msgs) > limit {
		msgs = msgs[len(msgs)-limit:]
	}
	return msgs
}

// wrap breaks text into lines of at most width terminal columns.
func wrap(text string, width int) []string {
	if width < 1 {
		width = 1
	}
	var lines []string
	runes := []rune(text)
	for len(runes) > 0 {
		w, i := 0, 0
		for i < len(runes) {
			rw := runewidth.RuneWidth(runes[i])
			if rw < 1 {
				rw = 1
			}
			if w+rw > width {
				break
			}
			w += rw
			i++
		}
		if i == 0 {
			i = 1
		}
		lines = append(lines, string(runes[:i]))
		runes = runes[i:]
	}
	return lines
}

func buildPreview(s session, width int) []previewLine {
	w := width - 3
	if w < 10 {
		w = 10
	}
	out := []previewLine{{fmt.Sprintf("✳ preview  %s  %s", short(s.uuid), s.title), styleTitle}}
	out = append(out, previewLine{"", styleNormal})
	var msgs []message
	if s.harness == hAgy {
		msgs = readAgy(s.uuid, 200)
	} else {
		msgs = readConversation(s.path, 200)
	}
	for _, m := range msgs {
		roleStyle := styleClaude
		if m.role == "agy" || m.role == "task" {
			roleStyle = harnessStyle(hAgy)
		}
		if m.role == "you" {
			roleStyle = styleUser
		}
		out = append(out, previewLine{m.role, roleStyle})
		for _, ln := range wrap(m.text, w) {
			out = append(out, previewLine{"  " + ln, styleNormal})
		}
		out = append(out, previewLine{"", styleNormal})
	}
	if len(msgs) == 0 {
		out = append(out, previewLine{"(no messages)", styleDim})
	}
	return out
}

func (a *app) previewKey(ev *tcell.EventKey) {
	switch ev.Key() {
	case tcell.KeyEsc, tcell.KeyEnter:
		a.mode = modeNormal
	case tcell.KeyUp:
		a.previewScroll(-1)
	case tcell.KeyDown:
		a.previewScroll(1)
	case tcell.KeyPgUp:
		a.previewScroll(-10)
	case tcell.KeyPgDn:
		a.previewScroll(10)
	case tcell.KeyHome:
		a.pvOffset = 0
	case tcell.KeyEnd:
		a.pvOffset = len(a.preview)
		a.clampPreview()
	case tcell.KeyRune:
		switch ev.Rune() {
		case 'q':
			a.mode = modeNormal
		case 'j':
			a.previewScroll(1)
		case 'k':
			a.previewScroll(-1)
		case 'g':
			a.pvOffset = 0
		case 'G':
			a.pvOffset = len(a.preview)
			a.clampPreview()
		}
	}
}

func (a *app) previewScroll(d int) {
	a.pvOffset += d
	a.clampPreview()
}

// clampPreview keeps the body (everything after the header line) in range.
func (a *app) clampPreview() {
	maxOff := len(a.preview) - 1 - a.pvRows
	if maxOff < 0 {
		maxOff = 0
	}
	if a.pvOffset < 0 {
		a.pvOffset = 0
	}
	if a.pvOffset > maxOff {
		a.pvOffset = maxOff
	}
}

func (a *app) drawPreview(scr tcell.Screen, w, h int) {
	rows := h - 2
	a.pvRows = rows
	a.clampPreview()
	if len(a.preview) > 0 {
		put(scr, 0, 0, w, styleTitle, a.preview[0].text)
	}
	for i := 0; i < rows; i++ {
		idx := 1 + a.pvOffset + i
		if idx >= len(a.preview) {
			break
		}
		pl := a.preview[idx]
		put(scr, 0, 1+i, w, pl.style, pl.text)
	}
	put(scr, 0, h-1, w, styleDim, "j/k scroll  g/G top/end  q back")
	scr.Show()
}

// harnessColor is each tool's own brand colour: Claude terracotta, Codex
// green, OpenCode orange-yellow, Antigravity (Gemini) blue.
func harnessColor(h harness) tcell.Color {
	return [...]tcell.Color{
		hClaude:   colAccent,
		hCodex:    tcell.NewHexColor(0x10a37f),
		hOpenCode: colYellow,
		hAgy:      tcell.NewHexColor(0x4d9bff),
	}[h]
}

func harnessStyle(h harness) tcell.Style {
	return styleNormal.Foreground(harnessColor(h)).Bold(true)
}

// drawRow paints one session line, column by column, in the Tokyo Night palette.
func (a *app) drawRow(scr tcell.Screen, y, w int, s session, selected bool) {
	bg := func(st tcell.Style) tcell.Style {
		if selected {
			return st.Background(colSelBg)
		}
		return st
	}
	proj := prettyPath(s.cwd)
	if proj == "" {
		proj = s.project
	}
	mark, markStyle := "  ", styleDim
	if selected {
		mark, markStyle = "❯ ", harnessStyle(s.harness)
	}
	x := 0
	x = put(scr, x, y, w, bg(markStyle), mark)
	x = put(scr, x, y, w, bg(harnessStyle(s.harness)), fmt.Sprintf("%-8s", s.harness.String()))
	x = put(scr, x, y, w, bg(styleNormal), "  ")
	x = put(scr, x, y, w, bg(styleID), fmt.Sprintf("%-8s", short(s.uuid)))
	x = put(scr, x, y, w, bg(styleNormal), "  ")
	x = put(scr, x, y, w, bg(styleDate), fmt.Sprintf("%-16s", s.mtime.Format("2006-01-02 15:04")))
	x = put(scr, x, y, w, bg(styleNormal), "  ")
	x = put(scr, x, y, w, bg(styleSize), fmt.Sprintf("%6s", humanSize(s.size)))
	x = put(scr, x, y, w, bg(styleNormal), "  ")
	x = put(scr, x, y, w, bg(stylePath), fmt.Sprintf("%-24s", tail(proj, 24)))
	x = put(scr, x, y, w, bg(styleNormal), "  ")
	titleStyle := styleNormal
	if s.title == "(no title)" {
		titleStyle = styleDim
	}
	x = put(scr, x, y, w, bg(titleStyle), s.title)
	if selected {
		fill(scr, x, y, w, styleNormal.Background(colSelBg))
	}
}

func (a *app) draw(scr tcell.Screen) {
	scr.Clear()
	w, h := scr.Size()
	if w < 20 || h < 4 {
		scr.Show()
		return
	}
	if a.mode == modePreview {
		a.drawPreview(scr, w, h)
		return
	}

	title, titleStyle := "✳ All sessions", styleTitle
	if a.tool != 0 {
		h := harness(a.tool - 1)
		title, titleStyle = "✳ "+h.String()+" sessions", styleTitle.Foreground(harnessColor(h))
	}
	put(scr, 0, 0, w, titleStyle, title)
	head := fmt.Sprintf("  %-8s  %-8s  %-16s  %6s  %-24s  %s", "from", "id", "date", "size", "project", "title")
	put(scr, 0, 1, w, styleHeader, head)

	rows := h - 4
	if a.cur < a.offset {
		a.offset = a.cur
	}
	if a.cur >= a.offset+rows {
		a.offset = a.cur - rows + 1
	}
	if a.offset > 0 && a.offset > len(a.view)-1 {
		a.offset = max(len(a.view)-1, 0)
	}

	for i := 0; i < rows; i++ {
		idx := a.offset + i
		if idx >= len(a.view) {
			break
		}
		a.drawRow(scr, 2+i, w, a.view[idx], idx == a.cur)
	}
	if len(a.view) == 0 {
		put(scr, 0, 2, w, styleDim, "no matching sessions")
	}

	put(scr, 0, h-2, w, styleDim, hint)
	switch a.mode {
	case modeFilter:
		x := put(scr, 0, h-1, w, styleDim, "filter: ")
		x = put(scr, x, h-1, w, styleYellow, a.input)
		put(scr, x, h-1, w, styleDim, "_")
	default:
		if a.status != "" {
			put(scr, 0, h-1, w, styleCyan, a.status)
			break
		}
		x := 0
		if a.filter != "" {
			x = put(scr, x, h-1, w, styleDim, "filter: ")
			x = put(scr, x, h-1, w, styleYellow, a.filter)
			x = put(scr, x, h-1, w, styleDim, "  ")
		}
		if s, ok := a.selected(); ok {
			x = put(scr, x, h-1, w, styleID, s.uuid)
			x = put(scr, x, h-1, w, styleDim, "  ")
			p := prettyPath(s.cwd)
			if p == "" {
				p = prettyPath(s.path)
			}
			put(scr, x, h-1, w, stylePath, p)
		}
	}
	switch a.mode {
	case modeConfirm:
		a.drawConfirm(scr, w, h)
	case modeRename:
		a.drawRename(scr, w, h)
	case modeMove:
		a.drawMove(scr, w, h)
	case modeBackup:
		a.drawBackup(scr, w, h)
	case modeImport:
		a.drawImport(scr, w, h)
	}
	scr.Show()
}

// dimBackdrop fades everything already drawn. Terminals cannot blur text, so
// flattening it to one low-contrast colour keeps the focus on the dialog.
func dimBackdrop(scr tcell.Screen, w, h int) {
	for y := 0; y < h; y++ {
		for x := 0; x < w; {
			str, _, cw := scr.Get(x, y)
			scr.Put(x, y, str, styleBackdrop)
			x += max(cw, 1)
		}
	}
}

type dlgLine struct {
	text     string
	style    tcell.Style
	selected bool
}

var (
	styleModalAccent  = styleModalBg.Foreground(colAccent).Bold(true)
	styleBorderAccent = styleModalBg.Foreground(colAccent)
	styleModalWarn    = styleModalBg.Foreground(colYellow)
)

// drawDialog dims the screen and draws a centered, bordered box. It reports
// false, drawing nothing, when the terminal is too small for the box.
func drawDialog(scr tcell.Screen, w, h int, lines []dlgLine, border tcell.Style, minInner int) bool {
	inner := minInner
	for _, ln := range lines {
		if n := runewidth.StringWidth(ln.text); n > inner {
			inner = n
		}
	}
	if inner > w-8 {
		inner = w - 8
	}
	if inner < 20 {
		inner = 20
	}
	bw := inner + 4
	if bw > w {
		bw = w
	}
	bh := len(lines) + 2
	if w < 24 || h < bh+2 {
		return false
	}
	x0 := (w - bw) / 2
	y0 := (h - bh) / 2
	dimBackdrop(scr, w, h)
	for y := y0; y < y0+bh; y++ {
		// A wide rune straddling the left edge would hide the border.
		if _, _, cw := scr.Get(x0-1, y); cw == 2 {
			scr.SetContent(x0-1, y, ' ', nil, styleBackdrop)
		}
		for x := x0; x < x0+bw; x++ {
			scr.SetContent(x, y, ' ', nil, styleModalBg)
		}
	}
	scr.SetContent(x0, y0, '╭', nil, border)
	scr.SetContent(x0+bw-1, y0, '╮', nil, border)
	scr.SetContent(x0, y0+bh-1, '╰', nil, border)
	scr.SetContent(x0+bw-1, y0+bh-1, '╯', nil, border)
	for x := x0 + 1; x < x0+bw-1; x++ {
		scr.SetContent(x, y0, '─', nil, border)
		scr.SetContent(x, y0+bh-1, '─', nil, border)
	}
	for y := y0 + 1; y < y0+bh-1; y++ {
		scr.SetContent(x0, y, '│', nil, border)
		scr.SetContent(x0+bw-1, y, '│', nil, border)
	}
	for i, ln := range lines {
		end := put(scr, x0+2, y0+1+i, x0+bw-1, ln.style, ln.text)
		if ln.selected {
			fill(scr, end, y0+1+i, x0+bw-1, ln.style)
		}
	}
	return true
}

// drawConfirm overlays a centered prompt screen over the list.
func (a *app) drawConfirm(scr tcell.Screen, w, h int) {
	s := a.pending
	if s == nil {
		return
	}
	cwd := prettyPath(s.cwd)
	if cwd == "" {
		cwd = prettyPath(s.path)
	}
	lines := []dlgLine{
		{"Delete session?", styleModalTitle, false},
		{"", styleModal, false},
		{short(s.uuid) + "  " + s.title, styleModal, false},
		{cwd, styleModal, false},
		{prettyPath(s.path), styleModalDim, false},
		{"", styleModal, false},
	}
	if a.kids > 0 {
		lines = append(lines[:len(lines)-1], dlgLine{fmt.Sprintf("%d subagent conversations go with it.", a.kids), styleModalDim, false}, lines[len(lines)-1])
	}
	for i, opt := range []string{"Delete", "Cancel"} {
		mark, st := "  ", styleModal
		if i == a.confirm {
			mark, st = "> ", styleModalSel
		}
		lines = append(lines, dlgLine{mark + opt, st, i == a.confirm})
	}
	lines = append(lines,
		dlgLine{"", styleModal, false},
		dlgLine{"[↑/↓] Select    [Enter] Confirm    [Esc] Cancel", styleModalDim, false},
	)
	if !drawDialog(scr, w, h, lines, styleBorder, 0) {
		q := fmt.Sprintf("delete %s %s? [y/N]", short(s.uuid), s.title)
		put(scr, 0, h-1, w, styleRed, q)
	}
}

// drawRename overlays the rename prompt with a one-line text field.
func (a *app) drawRename(scr tcell.Screen, w, h int) {
	s := a.pending
	if s == nil {
		return
	}
	where := prettyPath(s.cwd)
	if where == "" {
		where = prettyPath(s.path)
	}
	lines := []dlgLine{
		{"Rename session", styleModalAccent, false},
		{"", styleModal, false},
	}
	lines = append(lines, wrapRows("", short(s.uuid)+"  "+where, w, styleModalDim)...)
	lines = append(lines, dlgLine{"", styleModal, false})
	lines = append(lines, wrapRows("> ", a.input+"_", w, styleModal)...)
	lines = append(lines,
		dlgLine{"", styleModal, false},
		dlgLine{"[Enter] Save    [Esc] Cancel", styleModalDim, false},
	)
	if !drawDialog(scr, w, h, lines, styleBorderAccent, 58) {
		put(scr, 0, h-1, w, styleCyan, "rename: "+tailWidth(a.input, w-10)+"_")
	}
}

// tailWidth keeps the end of s that fits in w terminal columns.
func (a *app) drawBackup(scr tcell.Screen, w, h int) {
	s := a.pending
	if s == nil {
		return
	}
	lines := []dlgLine{
		{"Back up session", styleModalAccent, false},
		{"", styleModal, false},
	}
	lines = append(lines, wrapRows("", short(s.uuid)+"  "+s.harness.String()+"  "+s.title, w, styleModalDim)...)
	lines = append(lines, dlgLine{"Save as a .tar.gz at this path:", styleModalDim, false})
	lines = append(lines, wrapRows("> ", a.input+"_", w, styleModal)...)
	lines = append(lines,
		dlgLine{"", styleModal, false},
		dlgLine{"[Enter] Save    [Tab] Complete folder    [Esc] Cancel", styleModalDim, false},
	)
	if !drawDialog(scr, w, h, lines, styleBorderAccent, 58) {
		put(scr, 0, h-1, w, styleCyan, "backup to: "+tailWidth(a.input, w-13)+"_")
	}
}

func (a *app) drawImport(scr tcell.Screen, w, h int) {
	lines := []dlgLine{
		{"Import session backup", styleModalAccent, false},
		{"", styleModal, false},
		{"Path of the backup (.tar.gz) to restore:", styleModalDim, false},
	}
	lines = append(lines, wrapRows("> ", a.input+"_", w, styleModal)...)
	if a.importErr != "" {
		lines = append(lines, wrapRows("", a.importErr, w, styleModalWarn)...)
	}
	lines = append(lines,
		dlgLine{"", styleModal, false},
		dlgLine{"[Enter] Import    [Tab] Complete    [Esc] Cancel", styleModalDim, false},
	)
	if !drawDialog(scr, w, h, lines, styleBorderAccent, 58) {
		put(scr, 0, h-1, w, styleCyan, "import: "+tailWidth(a.input, w-10)+"_")
	}
}

func tailWidth(s string, w int) string {
	r := []rune(s)
	used, i := 0, len(r)
	for i > 0 {
		rw := max(runewidth.RuneWidth(r[i-1]), 1)
		if used+rw > w {
			break
		}
		used += rw
		i--
	}
	return string(r[i:])
}

// dlgTextWidth is how wide dialog text may be: it grows with the screen up to
// 80 columns and shrinks with it down to 20.
func dlgTextWidth(w int) int { return max(20, min(w-8, 80)) }

// wrapWidth cuts s into rows at most w columns wide. It cuts at any rune, so
// a path with no spaces still wraps.
func wrapWidth(s string, w int) []string {
	var rows []string
	var cur strings.Builder
	used := 0
	for _, r := range s {
		rw := max(runewidth.RuneWidth(r), 1)
		if used+rw > w && used > 0 {
			rows = append(rows, cur.String())
			cur.Reset()
			used = 0
		}
		cur.WriteRune(r)
		used += rw
	}
	return append(rows, cur.String())
}

// wrapRows draws prefix then text as dialog rows that wrap to the screen. Rows
// after the first are indented under the text.
func wrapRows(prefix, text string, w int, style tcell.Style) []dlgLine {
	pw := runewidth.StringWidth(prefix)
	var rows []dlgLine
	for i, part := range wrapWidth(text, max(dlgTextWidth(w)-pw, 4)) {
		p := strings.Repeat(" ", pw)
		if i == 0 {
			p = prefix
		}
		rows = append(rows, dlgLine{p + part, style, false})
	}
	return rows
}

func main() {
	var projectFilter string
	flag.StringVar(&projectFilter, "p", "", "only project folders whose name contains this text")
	flag.StringVar(&projectFilter, "project", "", "alias of -p")
	flag.Parse()

	a := &app{project: projectFilter}
	a.reload()
	if len(a.full) == 0 {
		fmt.Fprintf(os.Stderr, "no sessions under %s\n", projectsDir)
		os.Exit(1)
	}

	scr, err := tcell.NewScreen()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := scr.Init(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer scr.Fini()
	scr.SetStyle(tcell.StyleDefault.Background(colBg).Foreground(colFg))
	a.run(scr)
}
