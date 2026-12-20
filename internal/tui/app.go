package tui

import (
	"fmt"
	"strings"

	"github.com/UmmItKin/agentic-manager/internal/sessions"

	"github.com/gdamore/tcell/v2"
)

const hint = "j/k move  g/G  enter preview  / filter  a archive  n rename  b backup  i import  m move  d delete  r resume  R refresh  q quit"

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

type app struct {
	full      []sessions.Session
	view      []sessions.Session
	cur       int
	offset    int
	filter    string
	tool      int
	input     string
	mode      mode
	pending   *sessions.Session
	confirm   int
	kids      int
	status    string
	project   string
	moveFrom  string
	importErr string
	cands     []string
	preview   []previewLine
	pvOffset  int
	pvRows    int
}

func (a *app) reload() {
	a.full = sessions.Scan(a.project)
	a.applyFilter()
	a.clamp()
}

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

func (a *app) selected() (sessions.Session, bool) {
	if a.cur < 0 || a.cur >= len(a.view) {
		return sessions.Session{}, false
	}

	return a.view[a.cur], true
}

func (a *app) move(d int) {
	a.cur += d
	a.clamp()
}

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
