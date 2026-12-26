package sessions

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

const workProj = "/work/proj"

func makeDB(t *testing.T, path string, stmts ...string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer closeQuietly(db)

	for _, s := range stmts {
		if _, err := db.ExecContext(context.Background(), s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}

func pointTools(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	CodexHome = filepath.Join(dir, "codex")
	OpenCodeDB = filepath.Join(dir, "opencode", "opencode.db")
	agyHome = filepath.Join(dir, "agy")

	t.Cleanup(func() {
		CodexHome = filepath.Join(homeDir(), ".codex")
		OpenCodeDB = filepath.Join(homeDir(), ".local", "share", "opencode", "opencode.db")
		agyHome = filepath.Join(homeDir(), ".gemini", "antigravity-cli")
	})

	return dir
}

func byUUID(list []Session, uuid string) (Session, bool) {
	for _, s := range list {
		if s.UUID == uuid {
			return s, true
		}
	}

	return Session{}, false
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()

	if err := os.MkdirAll(path, 0o750); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, path string, data []byte) {
	t.Helper()

	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func countRows(t *testing.T, db *sql.DB, query string) int {
	t.Helper()

	var n int
	if err := db.QueryRowContext(context.Background(), query).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}

	return n
}
