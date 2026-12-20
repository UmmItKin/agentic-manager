package tui

import (
	"fmt"
	"os"
	"strings"

	"github.com/UmmItKin/agentic-manager/internal/sessions"

	"github.com/gdamore/tcell/v2"
)

// statusCancelled is the status line after a dialog is cancelled.
const statusCancelled = "cancelled"

// normalKey handles a key in the session list. It reports true to quit.
func (a *app) normalKey(scr tcell.Screen, ev *tcell.EventKey) bool {
	a.status = ""

	switch ev.Key() {
	case tcell.KeyUp:
		a.move(-1)
	case tcell.KeyDown:
		a.move(1)
	case tcell.KeyEnter:
		a.askPreview(scr)
	case tcell.KeyHome:
		a.cur = 0
	case tcell.KeyEnd:
		a.last()
	case tcell.KeyTab:
		a.nextTool()
		a.cur, a.offset = 0, 0
		a.applyFilter()
	case tcell.KeyEsc:
		return true
	case tcell.KeyRune:
		return a.runeKey(scr, ev.Rune())
	default:
		// other keys do nothing
	}

	return false
}

// listActions maps a letter key in the session list to what it does.
var listActions = map[rune]func(*app){
	'j': func(a *app) { a.move(1) },
	'k': func(a *app) { a.move(-1) },
	'g': func(a *app) { a.cur = 0 },
	'G': (*app).last,
	'/': func(a *app) {
		a.mode = modeFilter
		a.input = ""
	},
	'a': (*app).archiveSelected,
	'm': (*app).askMove,
	'i': (*app).askImport,
	'b': (*app).askBackup,
	'n': (*app).askRename,
	'd': (*app).askDelete,
	'R': func(a *app) {
		a.reload()
		a.status = fmt.Sprintf("%d sessions", len(a.full))
	},
}

// runeKey handles a letter key in the session list. It reports true to quit.
func (a *app) runeKey(scr tcell.Screen, r rune) bool {
	if r == 'q' {
		return true
	}

	if act, ok := listActions[r]; ok {
		act(a)

		return false
	}

	if r == 'r' {
		if s, ok := a.selected(); ok && a.claudeOnly(s) {
			a.resume(scr, s)
		}
	}

	return false
}

// last moves the cursor to the final session.
func (a *app) last() {
	a.cur = len(a.view) - 1
	a.clamp()
}

// askPreview opens the conversation preview. Claude and agy have one.
func (a *app) askPreview(scr tcell.Screen) {
	s, ok := a.selected()
	if !ok || (s.Harness != sessions.Agy && !a.claudeOnly(s)) {
		return
	}

	w, _ := scr.Size()
	a.preview = buildPreview(s, w)
	a.pvOffset = 0
	a.mode = modePreview
}

// askMove opens the move dialog unless a session of the project is running.
func (a *app) askMove() {
	s, ok := a.selected()
	if !ok || !a.claudeOnly(s) {
		return
	}

	old := sessions.ProjectPath(s.Project)
	if sessions.ProjectRunning(s.Project, old) {
		a.status = sessions.ErrProjectRunning.Error()
		return
	}

	a.pending = &s
	a.moveFrom = old
	a.input = sessions.PrettyPath(old)
	a.mode = modeMove
}

// askImport opens the import dialog on the backup folder, creating it so Tab
// has something to list.
func (a *app) askImport() {
	a.importErr = ""

	_ = os.MkdirAll(sessions.ExpandPath(sessions.BackupDir), 0o750) // a failure shows when the archive is saved
	a.input = sessions.BackupDir + "/"
	a.mode = modeImport
}

// askBackup opens the backup dialog, or says why this session cannot be backed up.
func (a *app) askBackup() {
	s, ok := a.selected()
	if !ok {
		return
	}

	if _, err := sessions.BackupRoots(s); err != nil {
		a.status = err.Error()
		return
	}

	a.pending = &s
	a.input = sessions.BackupDefault(s)
	a.mode = modeBackup
}

// askRename opens the rename dialog, or says why this session cannot be renamed.
func (a *app) askRename() {
	s, ok := a.selected()
	if !ok {
		return
	}

	if err := sessions.CanRename(s); err != nil {
		a.status = err.Error()
		return
	}

	a.pending = &s

	a.input = s.Title
	if s.Title == sessions.NoTitle {
		a.input = ""
	}

	a.mode = modeRename
}

// askDelete opens the delete confirmation. For agy it counts the subagent
// conversations that go with the session.
func (a *app) askDelete() {
	s, ok := a.selected()
	if !ok || (s.Harness != sessions.Agy && !a.claudeOnly(s)) {
		return
	}

	a.pending = &s
	a.confirm = 0

	a.kids = 0
	if s.Harness == sessions.Agy {
		a.kids = sessions.AgySubagents(s.UUID)
	}

	a.mode = modeConfirm
}

// filterKey edits the list filter. Enter applies it and Esc drops what was typed.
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
	default:
		// other keys do nothing
	}
}

// confirmKey handles the delete confirmation. Enter takes the highlighted
// choice, y deletes at once, and Esc, n or q cancel.
func (a *app) confirmKey(ev *tcell.EventKey) {
	s := a.pending
	if s == nil {
		a.mode = modeNormal
		return
	}

	switch ev.Key() {
	case tcell.KeyEsc:
		a.cancelConfirm()
	case tcell.KeyEnter:
		if a.confirm == 0 {
			a.confirmDelete(*s)
		} else {
			a.cancelConfirm()
		}
	case tcell.KeyUp:
		a.pick(-1)
	case tcell.KeyDown:
		a.pick(1)
	case tcell.KeyRune:
		switch ev.Rune() {
		case 'k':
			a.pick(-1)
		case 'j':
			a.pick(1)
		case 'y', 'Y':
			a.confirmDelete(*s)
		case 'n', 'N', 'q':
			a.cancelConfirm()
		}
	default:
		// other keys do nothing
	}
}

// pick moves the choice in the confirm dialog by delta, staying on the two
// buttons.
func (a *app) pick(delta int) {
	a.confirm = max(0, min(1, a.confirm+delta))
}

// cancelConfirm closes the confirm dialog without deleting.
func (a *app) cancelConfirm() {
	a.pending = nil
	a.mode = modeNormal
	a.status = statusCancelled
}

// confirmDelete closes the confirm dialog and deletes s.
func (a *app) confirmDelete(s sessions.Session) {
	a.pending = nil
	a.mode = modeNormal
	a.deleteSession(s)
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
	default:
		// other keys do nothing
	}

	return false, false
}

// renameKey edits the new title. Enter renames the session and Esc cancels.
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
		a.status = statusCancelled
	case accept:
		a.pending = nil
		a.mode = modeNormal

		title := strings.Join(strings.Fields(a.input), " ")
		if title == "" {
			a.status = statusCancelled
			return
		}

		if err := sessions.Rename(*s, title); err != nil {
			a.status = "rename failed: " + err.Error()
			return
		}

		a.setTitle(*s, title)
		a.status = "renamed " + sessions.ShortID(s.UUID)
	}
}

// backupKey edits the backup path. Enter writes the archive and Esc cancels.
func (a *app) backupKey(ev *tcell.EventKey) {
	s := a.pending
	if s == nil {
		a.mode = modeNormal
		return
	}

	if ev.Key() == tcell.KeyTab {
		a.input, _ = sessions.CompleteDir(a.input)
		return
	}

	accept, cancel := a.editInput(ev)
	switch {
	case cancel:
		a.pending = nil
		a.mode = modeNormal
		a.status = statusCancelled
	case accept:
		a.pending = nil

		a.mode = modeNormal
		if strings.TrimSpace(a.input) == "" {
			a.status = statusCancelled
			return
		}

		dest, n, err := sessions.Backup(*s, a.input)
		if err != nil {
			a.status = "backup failed: " + err.Error()
			return
		}

		a.status = fmt.Sprintf("backed up %d files to %s", n, sessions.PrettyPath(dest))
	}
}

// importKey asks which .tar.gz to import. Backups hold paths relative to the
// home folder, so the files always go back under ~.
func (a *app) importKey(ev *tcell.EventKey) {
	a.importErr = ""
	if ev.Key() == tcell.KeyTab {
		a.input, _ = sessions.CompletePath(a.input, true)
		return
	}

	accept, cancel := a.editInput(ev)
	switch {
	case cancel:
		a.mode = modeNormal
		a.status = statusCancelled
	case accept:
		in := strings.TrimSpace(a.input)
		if in == "" {
			a.mode = modeNormal
			a.status = statusCancelled

			return
		}

		if st, err := os.Stat(sessions.ExpandPath(in)); err != nil {
			a.importErr = "no such file: " + sessions.PrettyPath(sessions.ExpandPath(in))
			return
		} else if st.IsDir() {
			a.importErr = "that is a folder; press Tab to pick the .tar.gz inside"
			return
		}

		a.mode = modeNormal
		n, agy, err := sessions.Import(in, "~")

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

// moveKey edits the new project path. Enter moves the project and Esc cancels.
func (a *app) moveKey(ev *tcell.EventKey) {
	s := a.pending
	if s == nil {
		a.mode = modeNormal
		return
	}

	if ev.Key() == tcell.KeyTab {
		a.input, a.cands = sessions.CompleteDir(a.input)
		return
	}

	a.cands = nil

	accept, cancel := a.editInput(ev)
	switch {
	case cancel:
		a.pending = nil
		a.mode = modeNormal
		a.status = statusCancelled
	case accept:
		a.pending = nil

		a.mode = modeNormal
		if strings.TrimSpace(a.input) == "" {
			a.status = statusCancelled
			return
		}

		newKey, n, err := sessions.MoveProject(s.Project, a.input)
		a.reload()

		if err != nil {
			a.status = "move failed: " + err.Error()
			return
		}

		a.status = fmt.Sprintf("moved to %s (%d transcripts updated)", newKey, n)
	}
}
