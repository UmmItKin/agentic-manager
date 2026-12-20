package main

import (
	"os"
	"path/filepath"
	"strings"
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

func TestTitlePriority(t *testing.T) {
	p := filepath.Join(t.TempDir(), "s.jsonl")
	user := `{"type":"user","cwd":"/w","message":{"content":"prompt"}}` + "\n"
	filler := strings.Repeat("{}\n", 400)
	custom := `{"type":"custom-title","customTitle":"mine"}` + "\n"
	ai := `{"type":"ai-title","aiTitle":"auto"}` + "\n"
	for body, want := range map[string]string{
		user + filler + ai:          "auto",
		user + filler + custom + ai: "mine",
		user + filler + ai + custom: "mine",
	} {
		os.WriteFile(p, []byte(body), 0o600)
		if got, cwd := readMeta(p); got != want || cwd != "/w" {
			t.Fatalf("readMeta = %q, %q; want %q", got, cwd, want)
		}
	}
}

func TestArchiveSession(t *testing.T) {
	dir := t.TempDir()
	old := archiveDir
	archiveDir = filepath.Join(dir, "archive")
	defer func() { archiveDir = old }()

	src := filepath.Join(dir, "proj", "s.jsonl")
	side := filepath.Join(dir, "proj", "s")
	if err := os.MkdirAll(side, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(side, "custom-title.json"), []byte("{}"), 0o600); err != nil {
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
	if _, err := os.Stat(filepath.Join(archiveDir, "proj", "s", "custom-title.json")); err != nil {
		t.Fatalf("archived folder missing: %v", err)
	}
	for _, p := range []string{src, side} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s still exists", p)
		}
	}
}
