package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMoveProject(t *testing.T) {
	dir := t.TempDir()
	oldProjects, oldLive := projectsDir, sessionsDir
	projectsDir, sessionsDir = filepath.Join(dir, "projects"), filepath.Join(dir, "live")
	defer func() { projectsDir, sessionsDir = oldProjects, oldLive }()
	os.MkdirAll(sessionsDir, 0o755)

	const oldPath, newPath = "/old/proj", "/new/place"
	key := projectKey(oldPath)
	src := filepath.Join(projectsDir, key)
	os.MkdirAll(filepath.Join(src, "abc", "tool-results"), 0o755)
	os.MkdirAll(filepath.Join(src, "memory"), 0o755)
	os.WriteFile(filepath.Join(src, "memory", "m.md"), []byte("mem"), 0o600)
	os.WriteFile(filepath.Join(src, "abc", "custom-title.json"), []byte(`{"customTitle":"t"}`), 0o600)
	body := `{"type":"user","cwd":"/old/proj","message":{"content":"a"}}` + "\n" +
		`{"type":"user","cwd":"/old/proj/sub dir","message":{"content":"b"}}` + "\n" +
		`{"type":"user","cwd":"/old/proj2","message":{"content":"c"}}` + "\n" +
		`{"type":"user","cwd":"/old/projX/old/proj","message":{"content":"d \"cwd\":\"/old/proj\""}}` + "\n"
	tr := filepath.Join(src, "abc.jsonl")
	os.WriteFile(tr, []byte(body), 0o640)
	subDir := filepath.Join(src, "abc", "subagents")
	os.MkdirAll(subDir, 0o755)
	os.WriteFile(filepath.Join(subDir, "agent-1.jsonl"), []byte(`{"cwd":"/old/proj/sub dir","isSidechain":true}`+"\n"), 0o600)
	mt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	os.Chtimes(tr, mt, mt)

	// A live session in the project blocks the move and leaves it untouched.
	live := fmt.Sprintf(`{"pid":%d,"sessionId":"abc","cwd":"/old/proj"}`, os.Getpid())
	os.WriteFile(filepath.Join(sessionsDir, "1.json"), []byte(live), 0o600)
	if _, _, err := moveProject(key, newPath); !errors.Is(err, errProjectRunning) {
		t.Fatalf("running project: err = %v", err)
	}
	if _, err := os.Stat(tr); err != nil {
		t.Fatal("running project was moved")
	}
	os.Remove(filepath.Join(sessionsDir, "1.json"))

	if _, _, err := moveProject(key, oldPath); err == nil {
		t.Fatal("moving onto the same path was accepted")
	}
	newKey, n, err := moveProject(key, newPath)
	if err != nil || n != 2 || newKey != projectKey(newPath) {
		t.Fatalf("moveProject = %q, %d, %v", newKey, n, err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatal("old project folder still exists")
	}
	dst := filepath.Join(projectsDir, newKey)
	for _, f := range []string{"memory/m.md", "abc/custom-title.json", "abc/tool-results"} {
		if _, err := os.Stat(filepath.Join(dst, f)); err != nil {
			t.Fatalf("%s did not move: %v", f, err)
		}
	}
	got, _ := os.ReadFile(filepath.Join(dst, "abc.jsonl"))
	want := strings.NewReplacer(
		`"cwd":"/old/proj"`, `"cwd":"/new/place"`,
		`"cwd":"/old/proj/sub dir"`, `"cwd":"/new/place/sub dir"`,
	).Replace(body)
	if string(got) != want {
		t.Fatalf("transcript:\n%s\nwant:\n%s", got, want)
	}
	if st, _ := os.Stat(filepath.Join(dst, "abc.jsonl")); !st.ModTime().Equal(mt) || st.Mode().Perm() != 0o640 {
		t.Fatalf("mtime/mode not kept: %v %v", st.ModTime(), st.Mode())
	}
	if sub, _ := os.ReadFile(filepath.Join(dst, "abc", "subagents", "agent-1.jsonl")); string(sub) != `{"cwd":"/new/place/sub dir","isSidechain":true}`+"\n" {
		t.Fatalf("subagent transcript: %s", sub)
	}
	if p := projectPath(newKey); p != newPath {
		t.Fatalf("projectPath = %q", p)
	}

	// An existing project for the target path is never merged into.
	os.MkdirAll(filepath.Join(projectsDir, projectKey("/third")), 0o755)
	if _, _, err := moveProject(newKey, "/third"); err == nil {
		t.Fatal("moved onto an existing project")
	}
}
