package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/gdamore/tcell/v2"
)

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
