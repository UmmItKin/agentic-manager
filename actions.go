package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"

	"github.com/gdamore/tcell/v2"
)

// deleteSession deletes the session from its tool and reports the outcome in the status line. agy is refused while it runs.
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
		_ = os.RemoveAll(side) // best effort, the session is already gone
	}

	a.remove(s)
	a.status = "deleted " + short(s.uuid)
}

// setTitle shows a new title in the list without rescanning.
func (a *app) setTitle(s session, title string) {
	for i := range a.full {
		if sameSession(a.full[i], s) {
			a.full[i].title = title
			break
		}
	}

	a.applyFilter()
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

// archiveSelected archives the selected Claude session and drops it from the list.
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

// resume suspends the screen, runs `claude --resume` in the session's folder, then rescans the list.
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

	cmd := exec.CommandContext(context.Background(), "claude", "--resume", s.uuid)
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
