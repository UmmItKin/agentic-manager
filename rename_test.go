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

// renameFixture points the live-session folder at an empty temporary one and
// writes a one-line transcript with no trailing newline, so the new records
// must not glue onto that line.
func renameFixture(t *testing.T) (string, session) {
	t.Helper()

	dir := t.TempDir()
	old := sessionsDir
	sessionsDir = filepath.Join(dir, "live")

	t.Cleanup(func() { sessionsDir = old })
	mustMkdir(t, sessionsDir)

	p := filepath.Join(dir, "proj", "abc.jsonl")
	mustMkdir(t, filepath.Dir(p))
	mustWrite(t, p, []byte(`{"type":"user","cwd":"/w","message":{"content":"prompt"}}`))

	return p, session{project: "proj", path: p, uuid: "abc"}
}

const renamedTitle = `New 中文 "name" <x>`

func TestRenameAppendsRecordsAndKeepsTime(t *testing.T) {
	p, s := renameFixture(t)
	before, _ := os.Stat(p)

	if err := renameSession(s, "  New  中文 \"name\" <x> "); err != nil {
		t.Fatal(err)
	}

	if title, cwd := readMeta(p); title != renamedTitle || cwd != "/w" {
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

		if rec["type"] != typ || rec["sessionId"] != "abc" || (rec["customTitle"]+rec["agentName"]) != renamedTitle {
			t.Fatalf("record %d = %v", i, rec)
		}
	}

	if after, _ := os.Stat(p); !after.ModTime().Equal(before.ModTime()) {
		t.Fatal("rename changed the modification time")
	}
}

func TestRenameWritesSidecarThatAloneIsEnough(t *testing.T) {
	p, s := renameFixture(t)

	if err := renameSession(s, renamedTitle); err != nil {
		t.Fatal(err)
	}

	side := titlePath(p)
	if st, err := os.Stat(side); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("sidecar: %v %v", st, err)
	}

	var tf titleFile

	b, _ := os.ReadFile(side)
	if json.Unmarshal(b, &tf) != nil || tf.CustomTitle != renamedTitle || tf.By != "user" || tf.At == "" {
		t.Fatalf("sidecar content = %s", b)
	}

	// The sidecar is enough when the transcript carries no custom title.
	mustWrite(t, p, []byte(`{"type":"user","message":{"content":"prompt"}}`+"\n"))

	if title, _ := readMeta(p); title != renamedTitle {
		t.Fatalf("sidecar title = %q", title)
	}
}

func TestRenameRefusesLiveSessionAndEmptyTitle(t *testing.T) {
	p, s := renameFixture(t)

	live := fmt.Sprintf(`{"pid":%d,"sessionId":"abc"}`, os.Getpid())
	mustWrite(t, filepath.Join(sessionsDir, "1.json"), []byte(live))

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
