package sessions

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"
)

func TestOpenCodeListsTopLevelAndRenames(t *testing.T) {
	pointTools(t)
	makeDB(t, OpenCodeDB,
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

	if err := Rename(Session{Harness: OpenCode, UUID: "ses_1", Path: OpenCodeDB}, "renamed here"); err != nil {
		t.Fatal(err)
	}

	after, _ := byUUID(scanOpenCode(), "ses_1")
	if after.Title != "renamed here" {
		t.Fatalf("title = %q", after.Title)
	}

	if !after.MTime.Equal(before.MTime) {
		t.Fatal("rename moved the session in the list")
	}

	db, _ := sql.Open("sqlite", OpenCodeDB)
	defer closeQuietly(db)

	var legacy string
	if err := db.QueryRowContext(context.Background(), `select title from session where id='ses_1'`).Scan(&legacy); err != nil {
		t.Fatal(err)
	}

	if legacy != "renamed here" {
		t.Fatalf("legacy session table title = %q", legacy)
	}

	if err := renameOpenCode(Session{UUID: "ses_missing"}, "x"); !errors.Is(err, errNotFound) {
		t.Fatalf("unknown id: err = %v", err)
	}
}

func TestOpenCodePreviewShowsTheNewestMessagesInOrder(t *testing.T) {
	pointTools(t)
	makeDB(t, OpenCodeDB,
		`create table session_message (id text default '', session_id text, type text, seq integer, data text)`,
		`insert into session_message (session_id, type, seq, data) values
			('ses_1', 'assistant', 3, '{"content":[{"type":"reasoning","text":"thinking"},{"type":"text","text":"two"},{"type":"tool","text":"ls"},{"type":"text","text":"parts"}]}'),
			('ses_1', 'user', 1, '{"text":"first  question"}'),
			('ses_1', 'system', 2, '{"text":"system prompt"}'),
			('ses_1', 'synthetic', 4, '{"text":"synthetic"}'),
			('ses_1', 'compaction', 5, '{"text":"summary"}'),
			('ses_1', 'assistant', 6, '{"content":[{"type":"tool"}]}'),
			('ses_2', 'user', 7, '{"text":"another session"}')`)

	s := Session{Harness: OpenCode, UUID: "ses_1", Path: OpenCodeDB}
	want := []Message{{roleUser, "first question"}, {"opencode", "two parts"}}

	for _, limit := range []int{0, 10} {
		if got := Conversation(s, limit); !slices.Equal(got, want) {
			t.Fatalf("limit %d: got %v, want %v", limit, got, want)
		}
	}

	if got := Conversation(s, 1); !slices.Equal(got, want[1:]) {
		t.Fatalf("limit should keep the newest message, got %v", got)
	}
}

func TestOpenCodePreviewReadsRepliesStoredAsParts(t *testing.T) {
	pointTools(t)
	makeDB(t, OpenCodeDB,
		`create table session_message (id text, session_id text, type text, seq integer, data text)`,
		`create table session_part (message_id text, ordinal integer, type text, data text)`,
		`insert into session_message values
			('m1', 'ses_live', 'user', 1, '{"text":"question"}'),
			('m2', 'ses_live', 'assistant', 2, '{"content":[]}'),
			('m3', 'ses_live', 'assistant', 3, '{"content":[]}')`,
		`insert into session_part values
			('m2', 3, 'text', '{"text":"second"}'),
			('m2', 0, 'reasoning', '{"text":"thinking"}'),
			('m2', 1, 'text', '{"text":"first"}'),
			('m3', 0, 'tool', '{"text":"ls"}')`)

	want := []Message{{roleUser, "question"}, {"opencode", "first second"}}
	if got := Conversation(Session{Harness: OpenCode, UUID: "ses_live"}, 10); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestOpenCodeRenameWithoutTheOldSessionTable(t *testing.T) {
	pointTools(t)
	makeDB(t, OpenCodeDB,
		`create table session_v2 (id text, parent_id text, directory text, title text, time_updated integer)`,
		`insert into session_v2 values ('ses_1', null, '/work/one', 'one', 1797176483085)`)

	if err := Rename(Session{Harness: OpenCode, UUID: "ses_1"}, "renamed"); err != nil {
		t.Fatal(err)
	}

	if s, _ := byUUID(scanOpenCode(), "ses_1"); s.Title != "renamed" {
		t.Fatalf("title = %q", s.Title)
	}
}
