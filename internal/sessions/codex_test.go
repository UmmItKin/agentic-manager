package sessions

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCodexTitleAndRename(t *testing.T) {
	pointTools(t)
	makeDB(t, filepath.Join(CodexHome, "state_5.sqlite"),
		`create table threads (id text, rollout_path text, updated_at integer, cwd text, title text)`,
		`insert into threads values ('aaa', '/nowhere/a.jsonl', 1793877314, '/work/a', 'first message')`,
		`insert into threads values ('bbb', '/nowhere/b.jsonl', 1793877000, '/work/b', '')`,
	)
	index := filepath.Join(CodexHome, "session_index.jsonl")
	mustWrite(t, index, []byte(
		`{"id":"aaa","thread_name":"Old name","updated_at":"2026-10-04T17:33:19.445829221Z"}`+"\n"+
			`{"id":"aaa","thread_name":"Latest name","updated_at":"2026-10-05T04:20:46.446515468Z"}`+"\n",
	))

	list := scanCodex()
	if a, _ := byUUID(list, "aaa"); a.Title != "Latest name" || a.CWD != "/work/a" || a.Harness != Codex {
		t.Fatalf("index should win, latest line first: %+v", a)
	}

	if b, _ := byUUID(list, "bbb"); b.Title != "(no title)" {
		t.Fatalf("empty title = %q", b.Title)
	}

	if err := Rename(Session{Harness: Codex, UUID: "bbb"}, "  New  中文 & <name> "); err != nil {
		t.Fatal(err)
	}

	if b, _ := byUUID(scanCodex(), "bbb"); b.Title != "New 中文 & <name>" {
		t.Fatalf("after rename title = %q", b.Title)
	}

	raw, _ := os.ReadFile(index)
	if lines := strings.Count(string(raw), "\n"); lines != 3 {
		t.Fatalf("index has %d lines, want the 2 old ones plus 1 new", lines)
	}

	if !strings.Contains(string(raw), `"thread_name":"New 中文 & <name>"`) {
		t.Fatalf("record not written as Codex writes it:\n%s", raw)
	}
}

func TestCodexPreviewReadsBothTranscriptFormats(t *testing.T) {
	want := []Message{{roleUser, "a question"}, {"codex", "codex reply"}}

	for name, lines := range map[string][]string{
		"older": {
			`{"type":"event_msg","payload":{"type":"user_message","message":"a  question"}}`,
			`{"type":"response_item","payload":{"type":"agent_message","message":"repeated"}}`,
			`{"type":"event_msg","payload":{"type":"token_count"}}`,
			`{"type":"event_msg","payload":{"type":"agent_message","message":"codex reply"}}`,
		},
		"newer": {
			`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"UserMessage","content":[{"type":"local_image","path":"/a.png"}]}}}`,
			`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"UserMessage","content":[{"type":"text","text":"a question"}]}}}`,
			`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"injected"}]}}`,
			`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"Reasoning","content":[{"type":"text","text":"thinking"}]}}}`,
			`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"CommandExecution"}}}`,
			`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"AgentMessage","content":[{"type":"Text","text":"codex reply"}]}}}`,
		},
	} {
		p := filepath.Join(t.TempDir(), "rollout.jsonl")
		mustWrite(t, p, []byte(strings.Join(lines, "\n")+"\n"))

		if got := Conversation(Session{Harness: Codex, Path: p}, 10); !slices.Equal(got, want) {
			t.Errorf("%s format: got %v, want %v", name, got, want)
		}
	}
}
