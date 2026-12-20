package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeleteSessionRemovesFolder(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "s.jsonl")
	side := filepath.Join(dir, "s")
	os.MkdirAll(filepath.Join(side, "tool-results"), 0o755)
	os.WriteFile(src, []byte("{}\n"), 0o644)
	other := filepath.Join(dir, "other")
	os.MkdirAll(other, 0o755)

	s := session{path: src, uuid: "s"}
	a := &app{full: []session{s}}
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
	// A uuid that does not match the file name never touches a folder.
	os.WriteFile(src, []byte("{}\n"), 0o644)
	if sidecarDir(session{path: src, uuid: "other"}) != "" {
		t.Fatal("sidecarDir accepted a mismatched uuid")
	}
}

func TestResumeDir(t *testing.T) {
	dir := t.TempDir()
	old := projectsDir
	projectsDir = dir
	defer func() { projectsDir = old }()

	key := projectKey("/work/proj")
	if got := resumeDir(session{project: key, cwd: "/work/proj"}); got != "/work/proj" {
		t.Fatalf("matching cwd: %q", got)
	}
	// A transcript that started in a subfolder falls back to the project's own path.
	os.MkdirAll(filepath.Join(dir, key), 0o755)
	os.WriteFile(filepath.Join(dir, key, "a.jsonl"),
		[]byte(`{"type":"user","cwd":"/work/proj","message":{"content":"x"}}`+"\n"), 0o600)
	if got := resumeDir(session{project: key, cwd: "/work/proj/sub"}); got != "/work/proj" {
		t.Fatalf("fallback: %q", got)
	}
	if got := resumeDir(session{project: "-none"}); got != "" {
		t.Fatalf("unknown project: %q", got)
	}
}
