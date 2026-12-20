package sessions

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite" // registers the "sqlite" driver the tool databases open with
)

// Harness says which tool owns a session. The zero value is Claude Code, so
// sessions built without one keep their Claude behaviour.
type Harness uint8

// The tools whose sessions are listed.
const (
	Claude Harness = iota
	Codex
	OpenCode
	Agy
)

// String is the name shown in the list and used in backup file names.
func (h Harness) String() string {
	return [...]string{"claude", "codex", "opencode", "agy"}[h]
}

// Where each tool keeps its sessions. Variables so tests can point them at
// temporary folders.
var (
	codexHome     = filepath.Join(homeDir(), ".codex")
	openCodeDB    = filepath.Join(homeDir(), ".local", "share", "opencode", "opencode.db")
	agyHome       = filepath.Join(homeDir(), ".gemini", "antigravity-cli")
	errNotFound   = errors.New("session not found in its tool's database")
	errAgyRunning = errors.New("agy is running; close it before renaming its sessions")
	ErrAgyBusy    = errors.New("agy is running; close it before deleting its sessions")
)

// openDB opens an existing SQLite file. A missing file is not an error: the
// tool is simply not installed, so it contributes no sessions.
func openDB(path string, write bool) (*sql.DB, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, nil //nolint:nilerr // a missing file means the tool is not installed
	}

	mode := "mode=ro"
	if write {
		mode = "mode=rw&_txlock=immediate"
	}

	return sql.Open("sqlite", "file:"+path+"?"+mode+"&_pragma=busy_timeout(5000)")
}

// openForWrite opens a tool's database for a change, with an error that names
// the tool when the database is missing or cannot be opened.
func openForWrite(tool, path string) (*sql.DB, error) {
	db, err := openDB(path, true)
	if err != nil {
		return nil, fmt.Errorf("%s database: %w", tool, err)
	}

	if db == nil {
		return nil, fmt.Errorf("%s database not found: %s", tool, PrettyPath(path))
	}

	return db, nil
}

// closeQuietly closes a handle that was only read, or one on an error path.
// A failed close has no recovery there. Closes after a write are checked.
func closeQuietly(c io.Closer) { _ = c.Close() }

// rollbackQuietly undoes a transaction that did not commit. After a commit it
// does nothing, and a failed rollback has no recovery.
func rollbackQuietly(tx *sql.Tx) { _ = tx.Rollback() }

// between returns the text inside the first start...end pair, or s itself
// when the pair is missing.
func between(s, start, end string) string {
	if i := strings.Index(s, start); i >= 0 {
		s = s[i+len(start):]
		if j := strings.Index(s, end); j >= 0 {
			s = s[:j]
		}
	}

	return s
}

// appendLine adds one JSON record to the end of a file, creating it if needed.
// It never rewrites the file, so a tool that is writing it keeps its lines.
func appendLine(path string, rec any) error {
	var buf bytes.Buffer

	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)

	if err := enc.Encode(rec); err != nil {
		return err
	}

	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}

	if _, err := f.Write(buf.Bytes()); err != nil {
		_ = f.Close()
		return err
	}

	return f.Close()
}

// procRunning reports whether a process with this command name exists.
func procRunning(name string) bool {
	comms, _ := filepath.Glob("/proc/[0-9]*/comm")
	for _, c := range comms {
		if b, err := os.ReadFile(c); err == nil && strings.TrimSpace(string(b)) == name {
			return true
		}
	}

	return false
}

// CanRename says why a session cannot be renamed right now, or nil. Claude
// and agy keep the title in memory while they run and write it back on exit,
// so a rename would be undone. Codex and opencode are not checked: Codex only
// appends to its index, and opencode writes its title in one transaction.
func CanRename(s Session) error {
	switch s.Harness {
	case Claude:
		if isRunning(s.UUID) {
			return errRunning
		}
	case Agy:
		if procRunning("agy") {
			return errAgyRunning
		}
	default:
		// Codex and OpenCode are not checked, see above
	}

	return nil
}
