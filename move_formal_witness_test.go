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

// TestMoveFormalFailureIsUndone is the fixed behaviour of P2. A move that fails
// on one transcript puts every changed transcript back, leaves the folder at its
// old path, and a retry finishes once the fault is gone. Before the fix, the
// folder was renamed first and the retry was refused as the current path.
func TestMoveFormalFailureIsUndone(t *testing.T) {
	oldPath, newPath, oldKey := moveFixture(t)
	newKey := projectKey(newPath)
	a := filepath.Join(projectsDir, oldKey, "a.jsonl")
	b := filepath.Join(projectsDir, oldKey, "b.jsonl")

	// The fault: b.jsonl can be read, but its temporary rewrite file cannot be
	// written, because a directory has that name. So b's rewrite fails.
	tmp := b + ".mv.tmp"
	if err := os.Mkdir(tmp, 0o755); err != nil {
		t.Fatal(err)
	}
	_, n, err := moveProject(oldKey, newPath)
	if err == nil || n != 0 || !strings.Contains(err.Error(), "could not move") {
		t.Fatalf("first move: n=%d err=%v; want no rewrites kept and a could-not-move error", n, err)
	}
	raw, err := os.ReadFile(a)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"cwd":"`+oldPath+`"`) {
		t.Fatal("a.jsonl was not put back after the failed move")
	}
	if _, err := os.Stat(filepath.Join(projectsDir, oldKey)); err != nil {
		t.Fatalf("the folder left its old path after a failed move: %v", err)
	}
	if _, err := os.Stat(filepath.Join(projectsDir, newKey)); !os.IsNotExist(err) {
		t.Fatal("the folder reached the new path after a failed move")
	}

	// Retry while the fault is still there: it fails again, and nothing moves.
	if _, _, err := moveProject(oldKey, newPath); err == nil {
		t.Fatal("retry with the fault still present succeeded")
	}

	// Remove the fault. The retry finishes and rewrites both transcripts.
	if err := os.Remove(tmp); err != nil {
		t.Fatal(err)
	}
	if _, n, err := moveProject(oldKey, newPath); err != nil || n != 2 {
		t.Fatalf("retry after the fault: n=%d err=%v; want two rewrites and no error", n, err)
	}
	if _, err := os.Stat(filepath.Join(projectsDir, oldKey)); !os.IsNotExist(err) {
		t.Fatal("the old folder still exists after the retry")
	}
	for _, name := range []string{"a.jsonl", "b.jsonl"} {
		raw, err := os.ReadFile(filepath.Join(projectsDir, newKey, name))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), `"cwd":"`+oldPath+`"`) {
			t.Fatalf("%s still points at %s after the retry", name, oldPath)
		}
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

// TestMoveFormalUnreadableRefused: a transcript that cannot be read refuses the
// whole move before anything changes.
func TestMoveFormalUnreadableRefused(t *testing.T) {
	oldPath, newPath, oldKey := moveFixture(t)
	b := filepath.Join(projectsDir, oldKey, "b.jsonl")
	if err := os.Remove(b); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(b, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, n, err := moveProject(oldKey, newPath); err == nil || n != 0 || !strings.Contains(err.Error(), "cannot read") {
		t.Fatalf("move with an unreadable transcript: n=%d err=%v; want a refusal and no rewrite", n, err)
	}
	if _, err := os.Stat(filepath.Join(projectsDir, oldKey)); err != nil {
		t.Fatalf("the folder moved despite the refusal: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(projectsDir, oldKey, "a.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"cwd":"`+oldPath+`"`) {
		t.Fatal("a.jsonl was rewritten despite the refusal")
	}
}
