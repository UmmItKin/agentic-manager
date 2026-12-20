package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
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
