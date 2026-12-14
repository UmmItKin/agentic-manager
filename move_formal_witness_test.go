//go:build formalwitness

package main

// Witnesses for the move-project model in .claude/skills/formal-verify-move-project.
// They run the real moveProject against a fault and check what the model predicts.
// Run with: go test -tags formalwitness -run TestMoveFormal -count=1 .

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// moveFixture makes one project with two transcripts at oldPath.
func moveFixture(t *testing.T) (oldPath, newPath, oldKey string) {
	t.Helper()
	dir := t.TempDir()
	oldProjects, oldLive := projectsDir, sessionsDir
	projectsDir, sessionsDir = filepath.Join(dir, "projects"), filepath.Join(dir, "live")
	t.Cleanup(func() { projectsDir, sessionsDir = oldProjects, oldLive })
	if err := os.MkdirAll(sessionsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	oldPath, newPath = "/work/old-place", "/work/new-place"
	oldKey = projectKey(oldPath)
	folder := filepath.Join(projectsDir, oldKey)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.jsonl", "b.jsonl"} {
		rec := `{"type":"user","cwd":"` + oldPath + `","message":{"content":"` + name + `"}}` + "\n"
		if err := os.WriteFile(filepath.Join(folder, name), []byte(rec), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return oldPath, newPath, oldKey
}

// TestMoveFormalStallWitness is the finding: a move that fails on one
// transcript leaves the project at the new path, and a retry to that path is
// refused even after the fault is gone. Undoing and then moving again works.
// If this test starts failing, the stall is fixed: update the model's
// expected result and the feature notes.
func TestMoveFormalStallWitness(t *testing.T) {
	oldPath, newPath, oldKey := moveFixture(t)
	newKey := projectKey(newPath)
	b := filepath.Join(projectsDir, oldKey, "b.jsonl")

	// The fault: b.jsonl cannot be read, so its rewrite fails.
	if err := os.Remove(b); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(b, 0o755); err != nil {
		t.Fatal(err)
	}
	_, n, err := moveProject(oldKey, newPath)
	if err == nil || n != 1 || !strings.Contains(err.Error(), "could not be rewritten") {
		t.Fatalf("first move: n=%d err=%v; want one rewrite and a could-not-be-rewritten error", n, err)
	}

	// Retry to the same path while the fault is still there: refused.
	if _, _, err := moveProject(newKey, newPath); err == nil || !strings.Contains(err.Error(), "current path") {
		t.Fatalf("retry to the new path: err=%v; want the current-path refusal", err)
	}

	// Remove the fault. The project folder has moved, so b.jsonl now lives under
	// the new key. It still points at the old path. The retry is still refused,
	// so the stall is not caused by the fault alone.
	b = filepath.Join(projectsDir, newKey, "b.jsonl")
	if err := os.Remove(b); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, []byte(`{"type":"user","cwd":"`+oldPath+`","message":{"content":"b"}}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := moveProject(newKey, newPath); err == nil {
		t.Fatal("retry to the new path succeeded; the stall is gone, update the model")
	}

	// Two moves do finish it: back to the old path, then to the new one.
	if _, n, err := moveProject(newKey, oldPath); err != nil || n != 1 {
		t.Fatalf("undo: n=%d err=%v", n, err)
	}
	if _, n, err := moveProject(oldKey, newPath); err != nil || n != 2 {
		t.Fatalf("second move: n=%d err=%v; want both transcripts rewritten", n, err)
	}
}

// TestMoveFormalSuccessIsComplete: a move that reports success leaves no
// transcript of the project at the old path. This is the property a broken
// moveProject (one that ignores rewrite failures) would violate.
func TestMoveFormalSuccessIsComplete(t *testing.T) {
	oldPath, newPath, oldKey := moveFixture(t)
	newKey, n, err := moveProject(oldKey, newPath)
	if err != nil || n != 2 {
		t.Fatalf("move: n=%d err=%v; want two rewrites and no error", n, err)
	}
	for _, name := range []string{"a.jsonl", "b.jsonl"} {
		raw, err := os.ReadFile(filepath.Join(projectsDir, newKey, name))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), `"cwd":"`+oldPath+`"`) {
			t.Fatalf("%s still points at %s after a successful move", name, oldPath)
		}
	}
}
