package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/UmmItKin/agentic-manager/internal/sessions"

	"github.com/gdamore/tcell/v2"
)

// deleteSession deletes the session from its tool and reports the outcome in the status line. agy is refused while it runs.
func (a *app) deleteSession(s sessions.Session) {
	n, err := sessions.Delete(s)
	if errors.Is(err, sessions.ErrAgyBusy) {
		a.status = err.Error()
		return
	}

	if s.Harness == sessions.Agy {
		if n > 0 {
			a.reload()
			a.status = fmt.Sprintf("deleted %s and %d subagent conversations", sessions.ShortID(s.UUID), n-1)
		}

		if err != nil {
			a.status = "delete failed: " + err.Error()
		}

		return
	}

	if err != nil {
		a.status = "delete failed: " + err.Error()
		return
	}

	a.remove(s)
	a.status = "deleted " + sessions.ShortID(s.UUID)
}

// setTitle shows a new title in the list without rescanning.
func (a *app) setTitle(s sessions.Session, title string) {
	for i := range a.full {
		if sessions.SameSession(a.full[i], s) {
			a.full[i].Title = title
			break
		}
	}

	a.applyFilter()
}

// claudeOnly reports whether s is a Claude session. The other tools support
// rename only, so every other action refuses them rather than touch their files.
func (a *app) claudeOnly(s sessions.Session) bool {
	if s.Harness == sessions.Claude {
		return true
	}

	a.status = s.Harness.String() + " sessions: only rename (n) is supported"
	if s.Harness == sessions.Agy {
		a.status = "agy sessions: only rename (n), preview and delete (d) are supported"
	}

	return false
}

// archiveSelected archives the selected Claude session and drops it from the list.
func (a *app) archiveSelected() {
	s, ok := a.selected()
	if !ok || !a.claudeOnly(s) {
		return
	}

	dest, err := sessions.Archive(s)
	if err != nil {
		a.status = "archive failed: " + err.Error()
		return
	}

	a.remove(s)
	a.status = "archived " + sessions.ShortID(s.UUID) + " -> " + dest
}

// resumeDir is the folder to start claude in. claude finds a session by id
// from anywhere, but it carries on in the directory it was started in, so
// starting elsewhere would make the session's tools run in the wrong folder.
func resumeDir(s sessions.Session) string {
	if s.CWD != "" && sessions.ProjectKey(s.CWD) == s.Project {
		return s.CWD
	}

	return sessions.ProjectPath(s.Project)
}

// resume suspends the screen, runs `claude --resume` in the session's folder, then rescans the list.
func (a *app) resume(scr tcell.Screen, s sessions.Session) {
	dir := resumeDir(s)
	if dir == "" {
		a.status = "resume failed: cannot tell which folder this project belongs to"
		return
	}

	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		a.status = "resume failed: " + sessions.PrettyPath(dir) + " does not exist (press m to move the project)"
		return
	}

	if err := scr.Suspend(); err != nil {
		a.status = "suspend failed: " + err.Error()
		return
	}

	cmd := exec.CommandContext(context.Background(), "claude", "--resume", s.UUID)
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
