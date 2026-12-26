package sessions

import (
	"path/filepath"
	"testing"
)

func TestReadConversation(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "s.jsonl")
	mustWrite(t, p, []byte(
		`{"type":"user","message":{"content":"hi"}}`+"\n"+
			`{"type":"assistant","message":{"content":[{"type":"text","text":"hello"}]}}`+"\n"+
			`{"type":"user","message":{"content":[{"type":"tool_result","content":"x"}]}}`+"\n"+
			`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"x"}]}}`+"\n",
	))

	msgs := readMessages(p, 10, parseTurn)
	if len(msgs) != 2 || msgs[0].Role != "you" || msgs[0].Text != "hi" ||
		msgs[1].Role != "claude" || msgs[1].Text != "hello" {
		t.Fatalf("messages = %+v", msgs)
	}
}
