package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHumanSize(t *testing.T) {
	if got := humanSize(0); got != "0K" {
		t.Fatalf("humanSize(0) = %q", got)
	}
	if got := humanSize(1 << 20); got != "1.0M" {
		t.Fatalf("humanSize(1MiB) = %q", got)
	}
}

func TestClip(t *testing.T) {
	if got := clip("abcdef", 4); got != "abcd" {
		t.Fatalf("clip ascii = %q", got)
	}
	if got := clip("中文ab", 5); got != "中文a" {
		t.Fatalf("clip cjk = %q", got)
	}
	if got := clip("abc", 10); got != "abc" {
		t.Fatalf("clip short = %q", got)
	}
}

func TestReadMeta(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "s.jsonl")

	os.WriteFile(p, []byte(`{"type":"user","cwd":"/work/proj","message":{"content":"hello world"}}`+"\n"), 0o644)
	if title, cwd := readMeta(p); title != "hello world" || cwd != "/work/proj" {
		t.Fatalf("string content = %q, %q", title, cwd)
	}

	os.WriteFile(p, []byte(`{"type":"user","message":{"content":[{"type":"text","text":"from block"}]}}`+"\n"), 0o644)
	if title, cwd := readMeta(p); title != "from block" || cwd != "" {
		t.Fatalf("block content = %q, %q", title, cwd)
	}

	os.WriteFile(p, []byte(`{"type":"summary","summary":"a summary"}`+"\n"+
		`{"type":"user","cwd":"/work/proj","message":{"content":"later"}}`+"\n"), 0o644)
	if title, cwd := readMeta(p); title != "a summary" || cwd != "/work/proj" {
		t.Fatalf("summary = %q, %q", title, cwd)
	}

	if title, cwd := readMeta(filepath.Join(dir, "missing.jsonl")); title != "(no title)" || cwd != "" {
		t.Fatalf("missing = %q, %q", title, cwd)
	}
}

func TestReadConversation(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "s.jsonl")
	os.WriteFile(p, []byte(
		`{"type":"user","message":{"content":"hi"}}`+"\n"+
			`{"type":"assistant","message":{"content":[{"type":"text","text":"hello"}]}}`+"\n"+
			`{"type":"user","message":{"content":[{"type":"tool_result","content":"x"}]}}`+"\n"+
			`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"x"}]}}`+"\n"), 0o644)
	msgs := readConversation(p, 10)
	if len(msgs) != 2 || msgs[0].role != "you" || msgs[0].text != "hi" ||
		msgs[1].role != "claude" || msgs[1].text != "hello" {
		t.Fatalf("messages = %+v", msgs)
	}
}

func TestWrap(t *testing.T) {
	lines := wrap("中文ab", 5)
	if len(lines) != 2 || lines[0] != "中文a" || lines[1] != "b" {
		t.Fatalf("wrap = %q", lines)
	}
}

func TestPrettyPath(t *testing.T) {
	if got := prettyPath("/tmp/x"); got != "/tmp/x" {
		t.Fatalf("non-home path = %q", got)
	}
	if home := homeDir(); home != "" {
		if got := prettyPath(home + "/Git/x"); got != "~/Git/x" {
			t.Fatalf("home path = %q", got)
		}
	}
}

func TestArchiveSession(t *testing.T) {
	dir := t.TempDir()
	old := archiveDir
	archiveDir = filepath.Join(dir, "archive")
	defer func() { archiveDir = old }()

	src := filepath.Join(dir, "proj", "s.jsonl")
	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := session{project: "proj", path: src, uuid: "s"}
	dest, err := archiveSession(s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("archived file missing: %v", err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatal("source still exists")
	}
}
