package sessions

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	moveOldPath = "/old/proj"
	moveNewPath = "/new/place"
)

// moveFix is a project folder with one transcript, one subagent transcript and
// the per-session files that must travel with it.
type moveFix struct {
	key, src, tr, body string
	mt                 time.Time
}

func newMoveFixture(t *testing.T) moveFix {
	t.Helper()

	dir := t.TempDir()
	oldProjects, oldLive := ProjectsDir, sessionsDir
	ProjectsDir, sessionsDir = filepath.Join(dir, "projects"), filepath.Join(dir, "live")

	t.Cleanup(func() { ProjectsDir, sessionsDir = oldProjects, oldLive })
	mustMkdir(t, sessionsDir)

	f := moveFix{key: ProjectKey(moveOldPath), mt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
	f.src = filepath.Join(ProjectsDir, f.key)
	mustMkdir(t, filepath.Join(f.src, "abc", "tool-results"))
	mustMkdir(t, filepath.Join(f.src, "memory"))
	mustWrite(t, filepath.Join(f.src, "memory", "m.md"), []byte("mem"))
	mustWrite(t, filepath.Join(f.src, "abc", "custom-title.json"), []byte(`{"customTitle":"t"}`))

	f.body = `{"type":"user","cwd":"/old/proj","message":{"content":"a"}}` + "\n" +
		`{"type":"user","cwd":"/old/proj/sub dir","message":{"content":"b"}}` + "\n" +
		`{"type":"user","cwd":"/old/proj2","message":{"content":"c"}}` + "\n" +
		`{"type":"user","cwd":"/old/projX/old/proj","message":{"content":"d \"cwd\":\"/old/proj\""}}` + "\n"
	f.tr = filepath.Join(f.src, "abc.jsonl")
	mustWrite(t, f.tr, []byte(f.body))

	if err := os.Chmod(f.tr, 0o640); err != nil { //nolint:gosec // the move must keep a group-readable mode
		t.Fatal(err)
	}

	subDir := filepath.Join(f.src, "abc", "subagents")
	mustMkdir(t, subDir)
	mustWrite(t, filepath.Join(subDir, "agent-1.jsonl"), []byte(`{"cwd":"/old/proj/sub dir","isSidechain":true}`+"\n"))

	if err := os.Chtimes(f.tr, f.mt, f.mt); err != nil {
		t.Fatal(err)
	}

	return f
}

func TestMoveProjectRefusals(t *testing.T) {
	f := newMoveFixture(t)

	// A live session in the project blocks the move and leaves it untouched.
	live := fmt.Sprintf(`{"pid":%d,"sessionId":"abc","cwd":"/old/proj"}`, os.Getpid())
	mustWrite(t, filepath.Join(sessionsDir, "1.json"), []byte(live))

	if _, _, err := MoveProject(f.key, moveNewPath); !errors.Is(err, ErrProjectRunning) {
		t.Fatalf("running project: err = %v", err)
	}

	if _, err := os.Stat(f.tr); err != nil {
		t.Fatal("running project was moved")
	}

	if err := os.Remove(filepath.Join(sessionsDir, "1.json")); err != nil {
		t.Fatal(err)
	}

	if _, _, err := MoveProject(f.key, moveOldPath); err == nil {
		t.Fatal("moving onto the same path was accepted")
	}

	// An existing project for the target path is never merged into.
	mustMkdir(t, filepath.Join(ProjectsDir, ProjectKey("/third")))

	if _, _, err := MoveProject(f.key, "/third"); err == nil {
		t.Fatal("moved onto an existing project")
	}
}

func TestMoveProjectRewritesCwdAndKeepsFiles(t *testing.T) {
	f := newMoveFixture(t)

	newKey, n, err := MoveProject(f.key, moveNewPath)
	if err != nil || n != 2 || newKey != ProjectKey(moveNewPath) {
		t.Fatalf("moveProject = %q, %d, %v", newKey, n, err)
	}

	if _, err := os.Stat(f.src); !os.IsNotExist(err) {
		t.Fatal("old project folder still exists")
	}

	dst := filepath.Join(ProjectsDir, newKey)
	for _, name := range []string{"memory/m.md", "abc/custom-title.json", "abc/tool-results"} {
		if _, err := os.Stat(filepath.Join(dst, name)); err != nil {
			t.Fatalf("%s did not move: %v", name, err)
		}
	}

	got, _ := os.ReadFile(filepath.Join(dst, "abc.jsonl"))

	want := strings.NewReplacer(
		`"cwd":"/old/proj"`, `"cwd":"/new/place"`,
		`"cwd":"/old/proj/sub dir"`, `"cwd":"/new/place/sub dir"`,
	).Replace(f.body)
	if string(got) != want {
		t.Fatalf("transcript:\n%s\nwant:\n%s", got, want)
	}

	if st, _ := os.Stat(filepath.Join(dst, "abc.jsonl")); !st.ModTime().Equal(f.mt) || st.Mode().Perm() != 0o640 {
		t.Fatalf("mtime/mode not kept: %v %v", st.ModTime(), st.Mode())
	}

	if sub, _ := os.ReadFile(filepath.Join(dst, "abc", "subagents", "agent-1.jsonl")); string(sub) != `{"cwd":"/new/place/sub dir","isSidechain":true}`+"\n" {
		t.Fatalf("subagent transcript: %s", sub)
	}

	if p := ProjectPath(newKey); p != moveNewPath {
		t.Fatalf("projectPath = %q", p)
	}
}
