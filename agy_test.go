package main

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgyRenameUpdatesSearchIndex(t *testing.T) {
	pointTools(t)
	makeDB(t, filepath.Join(agyHome, "conversation_summaries.db"),
		`create table conversation_summaries (conversation_id text, title text, preview text, last_modified_time text, workspace_uris text, parent_conversation_id text not null default '')`,
		`create virtual table conversations_fts using fts5(conversation_id unindexed, title)`,
		`insert into conversation_summaries (conversation_id, title, preview, last_modified_time, workspace_uris) values ('c1', 'Sample lab', 'Sample lab', '2026-12-13 15:34:47.412695491+00:00', '["file:///home/user/CJCA"]')`,
		`insert into conversation_summaries (conversation_id, title, preview, last_modified_time, workspace_uris) values ('c2', '', 'first words typed', '2026-12-12 10:00:00.000000000+00:00', '["file:///work/two"]')`,
		`insert into conversations_fts values ('c1', 'Sample lab')`,
	)

	list := scanAgy()

	c2, _ := byUUID(list, "c2")
	if c2.title != "first words typed" || c2.cwd != "/work/two" {
		t.Fatalf("preview fallback or workspace path wrong: %+v", c2)
	}

	c1, _ := byUUID(list, "c1")
	if c1.cwd != "/home/user/CJCA" || c1.mtime.IsZero() {
		t.Fatalf("workspace or time not parsed: %+v", c1)
	}

	// renameAgy, not renameSession: the real agy may be running, and that
	// check belongs to canRename, not to this SQL test.
	if err := renameAgy(session{harness: hAgy, uuid: "c1"}, "Renamed lab"); err != nil {
		t.Fatal(err)
	}

	if c1, _ := byUUID(scanAgy(), "c1"); c1.title != "Renamed lab" {
		t.Fatalf("title = %q", c1.title)
	}

	db, _ := sql.Open("sqlite", filepath.Join(agyHome, "conversation_summaries.db"))
	defer closeQuietly(db)

	hit := countRows(t, db, `select count(*) from conversations_fts where conversations_fts match 'Renamed'`)

	if hit != 1 {
		t.Fatalf("search index does not find the new name (%d hits)", hit)
	}

	if err := renameAgy(session{uuid: "nope"}, "x"); !errors.Is(err, errNotFound) {
		t.Fatalf("unknown conversation: err = %v", err)
	}
}

func TestAgyPreviewReadsTranscript(t *testing.T) {
	pointTools(t)

	dir := filepath.Join(agyHome, "brain", "c1", ".system_generated", "logs")
	mustMkdir(t, dir)
	mustWrite(t, filepath.Join(dir, "transcript.jsonl"), []byte(strings.Join([]string{
		`{"type":"SYSTEM_MESSAGE","content":"intro <SYSTEM_MESSAGE>\n[Message] timestamp=t sender=p content=audit  the code\n</SYSTEM_MESSAGE>"}`,
		`{"type":"USER_INPUT","content":"<USER_REQUEST>\nfirst question\n</USER_REQUEST>\n<ADDITIONAL_METADATA>noise</ADDITIONAL_METADATA>"}`,
		`{"type":"PLANNER_RESPONSE","tool_calls":[{"name":"read_file"}]}`,
		`{"type":"GENERIC","content":"tool output"}`,
		`{"type":"PLANNER_RESPONSE","content":"the answer"}`,
	}, "\n")+"\n"))

	want := []message{{"task", "audit the code"}, {"you", "first question"}, {"agy", "the answer"}}

	got := readAgy("c1", 10)
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("message %d: got %v, want %v", i, got[i], want[i])
		}
	}

	if last := readAgy("c1", 1); len(last) != 1 || last[0].text != "the answer" {
		t.Fatalf("limit should keep the last message, got %v", last)
	}

	if readAgy("../c1", 10) != nil || readAgy("missing", 10) != nil {
		t.Fatal("a bad or missing id should give no messages")
	}
}

// agyFamilyFixture seeds a parent p with a subagent c, whose own subagent is
// g, and an unrelated conversation, with their files. It returns the summary
// database path.
func agyFamilyFixture(t *testing.T) string {
	t.Helper()
	pointTools(t)

	db := filepath.Join(agyHome, "conversation_summaries.db")
	makeDB(t, db,
		`create table conversation_summaries (conversation_id text, parent_conversation_id text not null default '')`,
		`create table conversation_parents (conversation_id text primary key, parent_id text not null)`,
		`create virtual table conversations_fts using fts5(conversation_id unindexed, title)`,
		`insert into conversation_summaries values ('p', ''), ('c', 'p'), ('g', 'c'), ('other', '')`,
		`insert into conversations_fts values ('p', 'x'), ('c', 'x'), ('g', 'x'), ('other', 'x')`)

	for _, id := range []string{"p", "c", "g", "other"} {
		for _, f := range []string{
			filepath.Join(agyHome, "conversations", id+".db"),
			filepath.Join(agyHome, "brain", id, "note.txt"),
		} {
			mustMkdir(t, filepath.Dir(f))
			mustWrite(t, f, []byte("x"))
		}
	}

	return db
}

// requireGone fails the test when a conversation's database or brain folder remains.
func requireGone(t *testing.T, ids ...string) {
	t.Helper()

	for _, id := range ids {
		for _, f := range []string{
			filepath.Join(agyHome, "conversations", id+".db"),
			filepath.Join(agyHome, "brain", id),
		} {
			if _, err := os.Stat(f); !os.IsNotExist(err) {
				t.Fatalf("%s should be gone", f)
			}
		}
	}
}

func TestAgyDeleteOfASubagentAlsoDropsTheParentsEntry(t *testing.T) {
	agyFamilyFixture(t)

	if n := agySubagents("p"); n != 2 {
		t.Fatalf("p has 2 conversations under it, counted %d", n)
	}

	entry := filepath.Join(agyHome, "brain", "c", ".system_generated", "subagents", "g.json")
	mustMkdir(t, filepath.Dir(entry))
	mustWrite(t, entry, []byte("{}"))

	if n, err := deleteAgy(session{harness: hAgy, uuid: "g"}); err != nil || n != 1 {
		t.Fatalf("a subagent alone: got %d, %v", n, err)
	}

	if _, err := os.Stat(entry); !os.IsNotExist(err) {
		t.Fatal("the parent's entry for the deleted subagent remains")
	}

	if _, err := os.Stat(filepath.Join(agyHome, "brain", "c")); err != nil {
		t.Fatal("deleting a subagent removed its parent's folder")
	}
}

func TestAgyDeleteOfAParentTakesItsSubagentsOnly(t *testing.T) {
	db := agyFamilyFixture(t)

	n, err := deleteAgy(session{harness: hAgy, uuid: "p"})
	if err != nil || n != 3 {
		t.Fatalf("want 3 conversations deleted, got %d, %v", n, err)
	}

	requireGone(t, "p", "c", "g")

	for _, f := range []string{filepath.Join(agyHome, "conversations", "other.db"), filepath.Join(agyHome, "brain", "other")} {
		if _, err := os.Stat(f); err != nil {
			t.Fatalf("an unrelated conversation lost %s", f)
		}
	}

	d, _ := sql.Open("sqlite", db)
	defer closeQuietly(d)

	left := countRows(t, d, `select count(*) from conversation_summaries`)
	fts := countRows(t, d, `select count(*) from conversations_fts`)

	if left != 1 || fts != 1 {
		t.Fatalf("only the unrelated row should remain, got %d rows and %d index rows", left, fts)
	}
}

func TestAgyListHidesSubagentsButKeepsOrphans(t *testing.T) {
	pointTools(t)
	makeDB(t, filepath.Join(agyHome, "conversation_summaries.db"),
		`create table conversation_summaries (conversation_id text, title text, preview text, last_modified_time text, workspace_uris text, parent_conversation_id text not null default '')`,
		`insert into conversation_summaries values ('p', 'parent', '', '', '', ''), ('c', '', '', '', '', 'p'), ('orphan', '', '', '', '', 'gone')`)

	got := scanAgy()
	if _, ok := byUUID(got, "p"); !ok || len(got) != 2 {
		t.Fatalf("want the parent and the orphan, got %v", got)
	}

	if _, ok := byUUID(got, "orphan"); !ok {
		t.Fatal("a subagent whose parent is gone must stay listed so it can be deleted")
	}
}

func TestChangingAToolThatIsNotInstalledNamesTheTool(t *testing.T) {
	pointTools(t) // empty folders: no agy or opencode database exists

	err := renameAgy(session{harness: hAgy, uuid: "x"}, "t")
	if err == nil || !strings.Contains(err.Error(), "agy database not found") {
		t.Fatalf("rename without agy: %v", err)
	}

	if _, err := deleteAgy(session{harness: hAgy, uuid: "x"}); err == nil || !strings.Contains(err.Error(), "agy database not found") {
		t.Fatalf("delete without agy: %v", err)
	}

	if err := renameOpenCode(session{harness: hOpenCode, uuid: "x"}, "t"); err == nil || !strings.Contains(err.Error(), "opencode database not found") {
		t.Fatalf("rename without opencode: %v", err)
	}
}

func TestIsPlainNameRefusesPathsAndDots(t *testing.T) {
	for name, want := range map[string]bool{"abc-123": true, "": false, ".": false, "..": false, "a/b": false, "../x": false, "/etc": false} {
		if got := isPlainName(name); got != want {
			t.Errorf("isPlainName(%q) = %v, want %v", name, got, want)
		}
	}
}
