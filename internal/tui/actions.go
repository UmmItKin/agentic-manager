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

func (a *app) deleteSession(s sessions.Session) {
	n, err := sessions.Delete(s)
	if errors.Is(err, sessions.ErrAgyBusy) {
		a.status = err.Error()
		return
	}

	if s.Harness != sessions.Claude {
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

func (a *app) setTitle(s sessions.Session, title string) {
	for i := range a.full {
		if sessions.SameSession(a.full[i], s) {
			a.full[i].Title = title
			break
		}
	}

	a.applyFilter()
}

func (a *app) claudeOnly(s sessions.Session) bool {
	if s.Harness == sessions.Claude {
		return true
	}

	a.status = "archive and move work on claude sessions only"

	return false
}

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

func resumeDir(s sessions.Session) string {
	if s.CWD != "" && sessions.ProjectKey(s.CWD) == s.Project {
		return s.CWD
	}

	return sessions.ProjectPath(s.Project)
}

func isDir(path string) bool {
	st, err := os.Stat(path)

	return err == nil && st.IsDir()
}

func startDir(s sessions.Session) (dir, problem string) {
	if s.Harness != sessions.Claude {
		if isDir(s.CWD) {
			return s.CWD, ""
		}

		return "", ""
	}

	dir = resumeDir(s)
	if dir == "" {
		return "", "resume failed: cannot tell which folder this project belongs to"
	}

	if !isDir(dir) {
		return "", "resume failed: " + sessions.PrettyPath(dir) + " does not exist (press m to move the project)"
	}

	return dir, ""
}

func (a *app) resume(scr tcell.Screen, s sessions.Session) {
	dir, problem := startDir(s)
	if problem != "" {
		a.status = problem
		return
	}

	if err := scr.Suspend(); err != nil {
		a.status = "suspend failed: " + err.Error()
		return
	}

	argv := sessions.OpenCommand(s)
	cmd := exec.CommandContext(context.Background(), argv[0], argv[1:]...)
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
