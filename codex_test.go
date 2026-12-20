package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCodexTitleAndRename(t *testing.T) {
	pointTools(t)
	makeDB(t, filepath.Join(codexHome, "state_5.sqlite"),
		`create table threads (id text, rollout_path text, updated_at integer, cwd text, title text)`,
		`insert into threads values ('aaa', '/nowhere/a.jsonl', 1793877314, '/work/a', 'first message')`,
		`insert into threads values ('bbb', '/nowhere/b.jsonl', 1793877000, '/work/b', '')`,
	)
	index := filepath.Join(codexHome, "session_index.jsonl")
	mustWrite(t, index, []byte(
		`{"id":"aaa","thread_name":"Old name","updated_at":"2026-10-04T17:33:19.445829221Z"}`+"\n"+
			`{"id":"aaa","thread_name":"Latest name","updated_at":"2026-10-05T04:20:46.446515468Z"}`+"\n",
	))

	list := scanCodex()
	if a, _ := byUUID(list, "aaa"); a.title != "Latest name" || a.cwd != "/work/a" || a.harness != hCodex {
		t.Fatalf("index should win, latest line first: %+v", a)
	}

	if b, _ := byUUID(list, "bbb"); b.title != "(no title)" {
		t.Fatalf("empty title = %q", b.title)
	}

	// Rename through the same entry point the TUI uses; spaces are collapsed.
	if err := renameSession(session{harness: hCodex, uuid: "bbb"}, "  New  中文 & <name> "); err != nil {
		t.Fatal(err)
	}

	if b, _ := byUUID(scanCodex(), "bbb"); b.title != "New 中文 & <name>" {
		t.Fatalf("after rename title = %q", b.title)
	}

	raw, _ := os.ReadFile(index)
	if lines := strings.Count(string(raw), "\n"); lines != 3 {
		t.Fatalf("index has %d lines, want the 2 old ones plus 1 new", lines)
	}

	if !strings.Contains(string(raw), `"thread_name":"New 中文 & <name>"`) {
		t.Fatalf("record not written as Codex writes it:\n%s", raw)
	}
}
