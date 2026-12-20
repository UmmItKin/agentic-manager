package main

import (
	"os"
	"path/filepath"
	"testing"
)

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
