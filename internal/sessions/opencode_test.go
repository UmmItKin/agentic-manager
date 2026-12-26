package sessions

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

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

	if err := Rename(Session{Harness: OpenCode, UUID: "ses_1", Path: openCodeDB}, "renamed here"); err != nil {
		t.Fatal(err)
	}

	after, _ := byUUID(scanOpenCode(), "ses_1")
	if after.Title != "renamed here" {
		t.Fatalf("title = %q", after.Title)
	}

	if !after.MTime.Equal(before.MTime) {
		t.Fatal("rename moved the session in the list")
	}

	db, _ := sql.Open("sqlite", openCodeDB)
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

func TestOpenCodeRenameWithoutTheOldSessionTable(t *testing.T) {
	pointTools(t)
	makeDB(t, openCodeDB,
		`create table session_v2 (id text, parent_id text, directory text, title text, time_updated integer)`,
		`insert into session_v2 values ('ses_1', null, '/work/one', 'one', 1797176483085)`)

	if err := Rename(Session{Harness: OpenCode, UUID: "ses_1"}, "renamed"); err != nil {
		t.Fatal(err)
	}

	if s, _ := byUUID(scanOpenCode(), "ses_1"); s.Title != "renamed" {
		t.Fatalf("title = %q", s.Title)
	}
}
