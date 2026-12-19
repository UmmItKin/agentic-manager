package main

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

// makeDB creates a SQLite file with the given statements, as a tool would.
func makeDB(t *testing.T, path string, stmts ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}

// pointTools sends every tool's home to an empty temporary folder.
func pointTools(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	codexHome = filepath.Join(dir, "codex")
	openCodeDB = filepath.Join(dir, "opencode", "opencode.db")
	agyHome = filepath.Join(dir, "agy")
	t.Cleanup(func() {
		codexHome = filepath.Join(homeDir(), ".codex")
		openCodeDB = filepath.Join(homeDir(), ".local", "share", "opencode", "opencode.db")
		agyHome = filepath.Join(homeDir(), ".gemini", "antigravity-cli")
	})
	return dir
}

func byUUID(list []session, uuid string) (session, bool) {
	for _, s := range list {
		if s.uuid == uuid {
			return s, true
		}
	}
	return session{}, false
}

func TestMissingToolsContributeNothing(t *testing.T) {
	pointTools(t)
	if n := len(scanCodex()) + len(scanOpenCode()) + len(scanAgy()); n != 0 {
		t.Fatalf("found %d sessions with no tools installed", n)
	}
}

func TestCodexTitleAndRename(t *testing.T) {
	pointTools(t)
	makeDB(t, filepath.Join(codexHome, "state_5.sqlite"),
		`create table threads (id text, rollout_path text, updated_at integer, cwd text, title text)`,
		`insert into threads values ('aaa', '/nowhere/a.jsonl', 1793877314, '/work/a', 'first message')`,
		`insert into threads values ('bbb', '/nowhere/b.jsonl', 1793877000, '/work/b', '')`,
	)
	index := filepath.Join(codexHome, "session_index.jsonl")
	os.WriteFile(index, []byte(
		`{"id":"aaa","thread_name":"Old name","updated_at":"2026-10-04T17:33:19.445829221Z"}`+"\n"+
			`{"id":"aaa","thread_name":"Latest name","updated_at":"2026-10-05T04:20:46.446515468Z"}`+"\n"), 0o600)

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

func TestOpenCodeListsTopLevelAndRenames(t *testing.T) {
	pointTools(t)
	makeDB(t, openCodeDB,
		`create table session_v2 (id text, parent_id text, directory text, title text, time_updated integer)`,
		`create table session (id text, title text)`,
		`insert into session_v2 values ('ses_1', null, '/work/one', 'one', 1797176483085)`,
		`insert into session_v2 values ('ses_2', null, '/work/two', 'two', 1797176000000)`,
		`insert into session_v2 values ('ses_child', 'ses_1', '/work/one', 'sub-agent', 1797176483086)`,
		`insert into session values ('ses_1', 'one')`,
	)
	list := scanOpenCode()
	if len(list) != 2 {
		t.Fatalf("got %d sessions, child sessions should be left out", len(list))
	}
	before, _ := byUUID(list, "ses_1")

	if err := renameSession(session{harness: hOpenCode, uuid: "ses_1", path: openCodeDB}, "renamed here"); err != nil {
		t.Fatal(err)
	}
	after, _ := byUUID(scanOpenCode(), "ses_1")
	if after.title != "renamed here" {
		t.Fatalf("title = %q", after.title)
	}
	if !after.mtime.Equal(before.mtime) {
		t.Fatal("rename moved the session in the list")
	}
	db, _ := sql.Open("sqlite", openCodeDB)
	defer db.Close()
	var legacy string
	db.QueryRow(`select title from session where id='ses_1'`).Scan(&legacy)
	if legacy != "renamed here" {
		t.Fatalf("legacy session table title = %q", legacy)
	}
	if err := renameOpenCode(session{uuid: "ses_missing"}, "x"); !errors.Is(err, errNotFound) {
		t.Fatalf("unknown id: err = %v", err)
	}
}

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
	defer db.Close()
	var hit int
	db.QueryRow(`select count(*) from conversations_fts where conversations_fts match 'Renamed'`).Scan(&hit)
	if hit != 1 {
		t.Fatalf("search index does not find the new name (%d hits)", hit)
	}
	if err := renameAgy(session{uuid: "nope"}, "x"); !errors.Is(err, errNotFound) {
		t.Fatalf("unknown conversation: err = %v", err)
	}
}

func TestSameUUIDInOneFileIsTheSameSession(t *testing.T) {
	// Every opencode session shares one database path, so only the id tells
	// them apart when the TUI updates its list.
	a := session{harness: hOpenCode, path: openCodeDB, uuid: "ses_1", title: "a"}
	b := session{harness: hOpenCode, path: openCodeDB, uuid: "ses_2", title: "b"}
	app := &app{full: []session{a, b}}
	app.applyFilter()
	app.setTitle(a, "renamed")
	if app.full[0].title != "renamed" || app.full[1].title != "b" {
		t.Fatalf("titles = %q, %q", app.full[0].title, app.full[1].title)
	}
	if sameSession(a, session{harness: hClaude, path: openCodeDB, uuid: "ses_1"}) {
		t.Fatal("a Claude session matched an opencode session")
	}
}

func TestOtherToolsRefuseClaudeOnlyKeys(t *testing.T) {
	pointTools(t)
	codex := session{harness: hCodex, path: "/nowhere/x.jsonl", uuid: "x", title: "t"}
	app := &app{full: []session{codex}, view: []session{codex}}
	for _, r := range []rune{'d', 'm', 'a', 'r'} {
		app.mode = modeNormal
		app.status = ""
		app.normalKey(nil, tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
		if app.mode != modeNormal || !strings.Contains(app.status, "only rename (n)") {
			t.Fatalf("key %q: mode=%v status=%q", r, app.mode, app.status)
		}
	}
	if app.full == nil || len(app.full) != 1 {
		t.Fatal("a refused action removed the session from the list")
	}
}

func TestCodexAndOpenCodeNeverBlockRename(t *testing.T) {
	// Both are background services that read their records on every lookup,
	// so a running process must not stop a rename. Claude and agy do stop it.
	if err := canRename(session{harness: hCodex, uuid: "x"}); err != nil {
		t.Fatalf("codex refused: %v", err)
	}
	if err := canRename(session{harness: hOpenCode, uuid: "x"}); err != nil {
		t.Fatalf("opencode refused: %v", err)
	}
}

func TestListShowsEveryToolWithItsName(t *testing.T) {
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	defer scr.Fini()
	scr.SetSize(120, 20)
	list := []session{
		{harness: hClaude, uuid: "11111111", project: "p", cwd: "/w/a", title: "claude one", mtime: time.Now()},
		{harness: hCodex, uuid: "22222222", cwd: "/w/b", title: "codex one", mtime: time.Now()},
		{harness: hOpenCode, uuid: "ses_33333333", cwd: "/w/c", title: "opencode one", mtime: time.Now()},
		{harness: hAgy, uuid: "44444444", cwd: "/w/d", title: "agy one", mtime: time.Now()},
	}
	a := &app{full: list, view: list}
	a.draw(scr)
	var screen strings.Builder
	for y := 0; y < 20; y++ {
		for x := 0; x < 120; x++ {
			str, _, cw := scr.Get(x, y)
			screen.WriteString(str)
			if cw == 2 {
				x++
			}
		}
		screen.WriteByte('\n')
	}
	for _, want := range []string{"claude", "codex", "opencode", "agy", "claude one", "codex one", "opencode one", "agy one"} {
		if !strings.Contains(screen.String(), want) {
			t.Fatalf("list is missing %q:\n%s", want, screen.String())
		}
	}
}

func TestAgyPreviewReadsTranscript(t *testing.T) {
	pointTools(t)
	dir := filepath.Join(agyHome, "brain", "c1", ".system_generated", "logs")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "transcript.jsonl"), []byte(strings.Join([]string{
		`{"type":"SYSTEM_MESSAGE","content":"intro <SYSTEM_MESSAGE>\n[Message] timestamp=t sender=p content=audit  the code\n</SYSTEM_MESSAGE>"}`,
		`{"type":"USER_INPUT","content":"<USER_REQUEST>\nfirst question\n</USER_REQUEST>\n<ADDITIONAL_METADATA>noise</ADDITIONAL_METADATA>"}`,
		`{"type":"PLANNER_RESPONSE","tool_calls":[{"name":"read_file"}]}`,
		`{"type":"GENERIC","content":"tool output"}`,
		`{"type":"PLANNER_RESPONSE","content":"the answer"}`,
	}, "\n")+"\n"), 0o644)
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

func TestAgyDeleteTakesSubagentsAndTheParentsEntry(t *testing.T) {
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
			os.MkdirAll(filepath.Dir(f), 0o755)
			os.WriteFile(f, []byte("x"), 0o644)
		}
	}
	if n := agySubagents("p"); n != 2 {
		t.Fatalf("p has 2 conversations under it, counted %d", n)
	}
	// A lone subagent goes, and so does its entry in the parent's folder.
	entry := filepath.Join(agyHome, "brain", "c", ".system_generated", "subagents", "g.json")
	os.MkdirAll(filepath.Dir(entry), 0o755)
	os.WriteFile(entry, []byte("{}"), 0o644)
	if n, err := deleteAgy(session{harness: hAgy, uuid: "g"}); err != nil || n != 1 {
		t.Fatalf("a subagent alone: got %d, %v", n, err)
	}
	if _, err := os.Stat(entry); !os.IsNotExist(err) {
		t.Fatal("the parent's entry for the deleted subagent remains")
	}
	if _, err := os.Stat(filepath.Join(agyHome, "brain", "c")); err != nil {
		t.Fatal("deleting a subagent removed its parent's folder")
	}
	n, err := deleteAgy(session{harness: hAgy, uuid: "p"})
	if err != nil || n != 2 {
		t.Fatalf("want 2 conversations deleted, got %d, %v", n, err)
	}
	for _, id := range []string{"p", "c", "g"} {
		for _, f := range []string{
			filepath.Join(agyHome, "conversations", id+".db"),
			filepath.Join(agyHome, "brain", id),
		} {
			if _, err := os.Stat(f); !os.IsNotExist(err) {
				t.Fatalf("%s should be gone", f)
			}
		}
	}
	for _, f := range []string{filepath.Join(agyHome, "conversations", "other.db"), filepath.Join(agyHome, "brain", "other")} {
		if _, err := os.Stat(f); err != nil {
			t.Fatalf("an unrelated conversation lost %s", f)
		}
	}
	d, _ := sql.Open("sqlite", db)
	defer d.Close()
	var left, fts int
	d.QueryRow(`select count(*) from conversation_summaries`).Scan(&left)
	d.QueryRow(`select count(*) from conversations_fts`).Scan(&fts)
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
