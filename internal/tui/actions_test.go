package tui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/UmmItKin/agentic-manager/internal/sessions"
)

func TestDeleteSessionRemovesFolder(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "s.jsonl")
	side := filepath.Join(dir, "s")
	mustMkdir(t, filepath.Join(side, "tool-results"))
	mustWrite(t, src, []byte("{}\n"))

	other := filepath.Join(dir, "other")
	mustMkdir(t, other)

	s := sessions.Session{Path: src, UUID: "s"}
	a := &app{full: []sessions.Session{s}}
	a.applyFilter()
	a.deleteSession(s)

	for _, p := range []string{src, side} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s still exists", p)
		}
	}

	if _, err := os.Stat(other); err != nil {
		t.Fatal("delete removed an unrelated folder")
	}
}

func TestResumeDir(t *testing.T) {
	dir := t.TempDir()
	old := sessions.ProjectsDir

	sessions.ProjectsDir = dir
	defer func() { sessions.ProjectsDir = old }()

	key := sessions.ProjectKey(workProj)
	if got := resumeDir(sessions.Session{Project: key, CWD: workProj}); got != workProj {
		t.Fatalf("matching cwd: %q", got)
	}

	mustMkdir(t, filepath.Join(dir, key))
	mustWrite(t, filepath.Join(dir, key, "a.jsonl"),
		[]byte(`{"type":"user","cwd":"/work/proj","message":{"content":"x"}}`+"\n"))

	if got := resumeDir(sessions.Session{Project: key, CWD: "/work/proj/sub"}); got != workProj {
		t.Fatalf("fallback: %q", got)
	}

	if got := resumeDir(sessions.Session{Project: "-none"}); got != "" {
		t.Fatalf("unknown project: %q", got)
	}
}

func TestOtherToolsStartInTheSessionFolderWhenItExists(t *testing.T) {
	dir := t.TempDir()

	for _, h := range []sessions.Harness{sessions.Codex, sessions.OpenCode, sessions.Agy} {
		for cwd, want := range map[string]string{dir: dir, filepath.Join(dir, "gone"): "", "": ""} {
			if got, problem := startDir(sessions.Session{Harness: h, CWD: cwd}); got != want || problem != "" {
				t.Errorf("%s cwd %q: dir=%q problem=%q", h, cwd, got, problem)
			}
		}
	}
}
