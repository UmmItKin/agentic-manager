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

func TestTitleOf(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "s.jsonl")

	os.WriteFile(p, []byte(`{"type":"user","message":{"content":"hello world"}}`+"\n"), 0o644)
	if got := titleOf(p); got != "hello world" {
		t.Fatalf("string content = %q", got)
	}

	os.WriteFile(p, []byte(`{"type":"user","message":{"content":[{"type":"text","text":"from block"}]}}`+"\n"), 0o644)
	if got := titleOf(p); got != "from block" {
		t.Fatalf("block content = %q", got)
	}

	os.WriteFile(p, []byte(`{"type":"summary","summary":"a summary"}`+"\n"+
		`{"type":"user","message":{"content":"later"}}`+"\n"), 0o644)
	if got := titleOf(p); got != "a summary" {
		t.Fatalf("summary = %q", got)
	}

	if got := titleOf(filepath.Join(dir, "missing.jsonl")); got != "(no title)" {
		t.Fatalf("missing = %q", got)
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
