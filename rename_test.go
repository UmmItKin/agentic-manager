package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenameSession(t *testing.T) {
	dir := t.TempDir()
	old := sessionsDir
	sessionsDir = filepath.Join(dir, "live")
	defer func() { sessionsDir = old }()
	if err := os.MkdirAll(sessionsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "proj", "abc.jsonl")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	// No trailing newline: the new records must not glue onto this line.
	os.WriteFile(p, []byte(`{"type":"user","cwd":"/w","message":{"content":"prompt"}}`), 0o600)
	before, _ := os.Stat(p)
	s := session{project: "proj", path: p, uuid: "abc"}

	want := `New 中文 "name" <x>`
	if err := renameSession(s, "  New  中文 \"name\" <x> "); err != nil {
		t.Fatal(err)
	}
	if title, cwd := readMeta(p); title != want || cwd != "/w" {
		t.Fatalf("readMeta = %q, %q", title, cwd)
	}
	raw, _ := os.ReadFile(p)
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d lines: %s", len(lines), raw)
	}
	for i, typ := range []string{"custom-title", "agent-name"} {
		var rec map[string]string
		if err := json.Unmarshal([]byte(lines[i+1]), &rec); err != nil {
			t.Fatalf("line %d is not JSON: %v", i+1, err)
		}
		if rec["type"] != typ || rec["sessionId"] != "abc" || (rec["customTitle"]+rec["agentName"]) != want {
			t.Fatalf("record %d = %v", i, rec)
		}
	}
	side := titlePath(p)
	if st, err := os.Stat(side); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("sidecar: %v %v", st, err)
	}
	var tf titleFile
	b, _ := os.ReadFile(side)
	if json.Unmarshal(b, &tf) != nil || tf.CustomTitle != want || tf.By != "user" || tf.At == "" {
		t.Fatalf("sidecar content = %s", b)
	}
	if after, _ := os.Stat(p); !after.ModTime().Equal(before.ModTime()) {
		t.Fatal("rename changed the modification time")
	}

	// Sidecar alone is enough when the transcript carries no custom title.
	os.WriteFile(p, []byte(`{"type":"user","message":{"content":"prompt"}}`+"\n"), 0o600)
	if title, _ := readMeta(p); title != want {
		t.Fatalf("sidecar title = %q", title)
	}

	// A live session is refused and left untouched.
	live := fmt.Sprintf(`{"pid":%d,"sessionId":"abc"}`, os.Getpid())
	os.WriteFile(filepath.Join(sessionsDir, "1.json"), []byte(live), 0o600)
	size, _ := os.Stat(p)
	if err := renameSession(s, "other"); !errors.Is(err, errRunning) {
		t.Fatalf("running session: err = %v", err)
	}
	if now, _ := os.Stat(p); now.Size() != size.Size() {
		t.Fatal("running session was modified")
	}
	if err := renameSession(session{path: p, uuid: "zzz"}, "ok"); err != nil {
		t.Fatalf("other session blocked: %v", err)
	}
	if err := renameSession(s, "   "); err == nil {
		t.Fatal("empty title accepted")
	}
}
