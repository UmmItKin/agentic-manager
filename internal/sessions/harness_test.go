package sessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMissingToolsContributeNothing(t *testing.T) {
	pointTools(t)

	if n := len(scanCodex()) + len(scanOpenCode()) + len(scanAgy()); n != 0 {
		t.Fatalf("found %d sessions with no tools installed", n)
	}
}

func TestCodexAndOpenCodeNeverBlockRename(t *testing.T) {
	if err := CanRename(Session{Harness: Codex, UUID: "x"}); err != nil {
		t.Fatalf("codex refused: %v", err)
	}

	if err := CanRename(Session{Harness: OpenCode, UUID: "x"}); err != nil {
		t.Fatalf("opencode refused: %v", err)
	}
}

func familyFixture(t *testing.T) {
	t.Helper()
	pointTools(t)
	makeDB(t, filepath.Join(CodexHome, "state_5.sqlite"),
		`create table thread_spawn_edges (parent_thread_id text, child_thread_id text, status text)`,
		`insert into thread_spawn_edges values ('p', 'c', ''), ('c', 'g', ''), ('other', 'x', '')`)
	makeDB(t, OpenCodeDB,
		`create table session_v2 (id text, parent_id text)`,
		`insert into session_v2 values ('p', null), ('c', 'p'), ('g', 'c'), ('other', null)`)
	makeDB(t, filepath.Join(agyHome, "conversation_summaries.db"),
		`create table conversation_summaries (conversation_id text, parent_conversation_id text)`,
		`insert into conversation_summaries values ('p', ''), ('c', 'p'), ('g', 'c'), ('other', '')`)
}

func TestSubagentsCountsEveryGeneration(t *testing.T) {
	familyFixture(t)

	for _, h := range []Harness{Codex, OpenCode, Agy} {
		for id, want := range map[string]int{"p": 2, "c": 1, "g": 0} {
			if got := Subagents(Session{Harness: h, UUID: id}); got != want {
				t.Errorf("%s %s: %d subagents, want %d", h, id, got, want)
			}
		}
	}
}

func stubTool(t *testing.T, name, script string) {
	t.Helper()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestDeleteRunsTheToolsOwnCommand(t *testing.T) {
	for h, want := range map[Harness]string{Codex: "delete\n--force\np\n", OpenCode: "session\ndelete\np\n"} {
		t.Run(h.String(), func(t *testing.T) {
			familyFixture(t)

			args := filepath.Join(t.TempDir(), "args")
			stubTool(t, h.String(), `printf '%s\n' "$@" > '`+args+`'`)

			n, err := Delete(Session{Harness: h, UUID: "p", Path: OpenCodeDB})
			if err != nil || n != 3 {
				t.Fatalf("Delete = %d, %v", n, err)
			}

			if got, _ := os.ReadFile(args); string(got) != want {
				t.Fatalf("arguments = %q, want %q", got, want)
			}

			if !fileExists(OpenCodeDB) {
				t.Fatal("the shared database was removed")
			}
		})
	}
}

func TestDeleteReportsWhatTheToolPrinted(t *testing.T) {
	for _, h := range []Harness{Codex, OpenCode} {
		t.Run(h.String(), func(t *testing.T) {
			familyFixture(t)
			stubTool(t, h.String(), "echo noise\necho 'Session not found: ses_x' >&2\nexit 1")

			n, err := Delete(Session{Harness: h, UUID: "ses_x", Path: OpenCodeDB})
			if n != 0 || err == nil || !strings.Contains(err.Error(), "Session not found: ses_x") {
				t.Fatalf("Delete = %d, %v", n, err)
			}

			if !fileExists(OpenCodeDB) {
				t.Fatal("the shared database was removed")
			}
		})
	}
}

func TestDeleteOfAnUnknownToolKeepsTheFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "s.jsonl")
	mustWrite(t, p, []byte("{}\n"))

	if _, err := Delete(Session{Harness: Harness(99), Path: p}); err == nil || !fileExists(p) {
		t.Fatalf("err = %v, file exists = %v", err, fileExists(p))
	}
}

func TestOpenCommandResumesByID(t *testing.T) {
	for h, want := range map[Harness]string{
		Claude: "claude --resume id", Codex: "codex resume id",
		OpenCode: "opencode --session id", Agy: "agy --conversation id",
	} {
		if got := strings.Join(OpenCommand(Session{Harness: h, UUID: "id"}), " "); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
