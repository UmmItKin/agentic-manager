package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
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

func TestConfirmDimsBackdrop(t *testing.T) {
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	defer scr.Fini()
	scr.SetSize(100, 30)

	// Shift the wide title by one column so both alignments hit the border.
	for _, prefix := range []string{"", "a"} {
		s := session{uuid: "12345678", cwd: "/work", path: "/p", title: prefix + strings.Repeat("中", 40)}
		a := &app{mode: modeConfirm, pending: &s}
		for i := 0; i < 26; i++ {
			a.view = append(a.view, s)
		}
		a.draw(scr)

		if str, st, _ := scr.Get(0, 2); str != "❯" || st != styleBackdrop {
			t.Fatalf("backdrop cell = %q, dimmed = %v", str, st == styleBackdrop)
		}
		borders := 0
		for y := 0; y < 30; y++ {
			for x := 0; x < 100; x++ {
				if str, st, _ := scr.Get(x, y); str == "│" && st == styleBorder {
					borders++
					if _, _, cw := scr.Get(x-1, y); cw == 2 {
						t.Fatalf("wide rune covers border at %d,%d", x, y)
					}
				}
			}
		}
		if borders == 0 {
			t.Fatal("dialog border missing")
		}

		a.mode = modeNormal
		a.draw(scr)
		if _, st, _ := scr.Get(0, 2); st == styleBackdrop {
			t.Fatal("backdrop still dimmed after closing the dialog")
		}
	}
}
