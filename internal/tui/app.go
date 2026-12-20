package tui

import (
	"fmt"
	"strings"

	"github.com/UmmItKin/agentic-manager/internal/sessions"

	"github.com/gdamore/tcell/v2"
)

// hint is the key help line under the list.
const hint = "j/k move  g/G  enter preview  / filter  a archive  n rename  b backup  i import  m move  d delete  r resume  R refresh  q quit"

// mode says which keys and which dialog are active.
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

// app is the whole UI state: the sessions, the cursor, and the state of the open dialog.
type app struct {
	full      []sessions.Session
	view      []sessions.Session
	cur       int
	offset    int
	filter    string
	tool      int // 0 shows every tool, n shows harness n-1; Tab cycles it
	input     string
	mode      mode
	pending   *sessions.Session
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

// reload rescans every tool and reapplies the filter.
func (a *app) reload() {
	a.full = sessions.Scan(a.project)
	a.applyFilter()
	a.clamp()
}

// applyFilter rebuilds the visible list from the text filter and the tool filter.
func (a *app) applyFilter() {
	f := strings.ToLower(a.filter)

	a.view = make([]sessions.Session, 0, len(a.full))
	for _, s := range a.full {
		if a.tool != 0 && int(s.Harness) != a.tool-1 {
			continue
		}

		if f == "" || strings.Contains(strings.ToLower(s.Title+" "+s.Project+" "+s.UUID+" "+s.Harness.String()), f) {
			a.view = append(a.view, s)
		}
	}
}

// nextTool moves to the next tool that has sessions, or back to all, so Tab
// never lands on a tool that is not installed.
func (a *app) nextTool() {
	for n := 0; n <= int(sessions.Agy)+1; n++ {
		a.tool = (a.tool + 1) % (int(sessions.Agy) + 2)
		if a.tool == 0 {
			return
		}

		for _, s := range a.full {
			if int(s.Harness) == a.tool-1 {
				return
			}
		}
	}
}

// clamp keeps the cursor and scroll offset inside the visible list.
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

// selected returns the session under the cursor, if the list is not empty.
func (a *app) selected() (sessions.Session, bool) {
	if a.cur < 0 || a.cur >= len(a.view) {
		return sessions.Session{}, false
	}

	return a.view[a.cur], true
}

// move moves the cursor by d rows.
func (a *app) move(d int) {
	a.cur += d
	a.clamp()
}

// remove drops a session from the list without rescanning.
func (a *app) remove(s sessions.Session) {
	for i := range a.full {
		if sessions.SameSession(a.full[i], s) {
			a.full = append(a.full[:i], a.full[i+1:]...)
			break
		}
	}

	a.applyFilter()
	a.clamp()
}

// run draws the screen and handles events until a key asks to quit.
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
	default:
		return a.normalKey(scr, ev)
	}
}

// Run opens the screen and runs the UI until the user quits. Only project
// folders whose name contains projectFilter are listed. It fails when there is
// nothing to list or the terminal cannot be opened.
func Run(projectFilter string) error {
	a := &app{project: projectFilter}
	a.reload()

	if len(a.full) == 0 {
		return fmt.Errorf("no sessions under %s", sessions.ProjectsDir)
	}

	scr, err := tcell.NewScreen()
	if err != nil {
		return err
	}

	if err := scr.Init(); err != nil {
		return err
	}
	defer scr.Fini()

	scr.SetStyle(tcell.StyleDefault.Background(colBg).Foreground(colFg))
	a.run(scr)

	return nil
}
