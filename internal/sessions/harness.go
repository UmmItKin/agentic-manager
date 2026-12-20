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

	_ "modernc.org/sqlite"
)

type Harness uint8

const (
	Claude Harness = iota
	Codex
	OpenCode
	Agy
)

var Harnesses = [...]Harness{Claude, Codex, OpenCode, Agy}

func (h Harness) String() string {
	return [...]string{"claude", "codex", "opencode", "agy"}[h]
}

var (
	codexHome     = filepath.Join(homeDir(), ".codex")
	openCodeDB    = filepath.Join(homeDir(), ".local", "share", "opencode", "opencode.db")
	agyHome       = filepath.Join(homeDir(), ".gemini", "antigravity-cli")
	errNotFound   = errors.New("session not found in its tool's database")
	errAgyRunning = errors.New("agy is running; close it before renaming its sessions")
	ErrAgyBusy    = errors.New("agy is running; close it before deleting its sessions")
)

func fileExists(path string) bool {
	_, err := os.Stat(path)

	return err == nil
}

func openDB(path string, write bool) (*sql.DB, error) {
	if !fileExists(path) {
		return nil, nil
	}

	mode := "mode=ro"
	if write {
		mode = "mode=rw&_txlock=immediate"
	}

	return sql.Open("sqlite", "file:"+path+"?"+mode+"&_pragma=busy_timeout(5000)")
}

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

func closeQuietly(c io.Closer) { _ = c.Close() }

func rollbackQuietly(tx *sql.Tx) { _ = tx.Rollback() }

func between(s, start, end string) string {
	if i := strings.Index(s, start); i >= 0 {
		s = s[i+len(start):]
		if j := strings.Index(s, end); j >= 0 {
			s = s[:j]
		}
	}

	return s
}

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

func procRunning(name string) bool {
	comms, _ := filepath.Glob("/proc/[0-9]*/comm")
	for _, c := range comms {
		if b, err := os.ReadFile(c); err == nil && strings.TrimSpace(string(b)) == name {
			return true
		}
	}

	return false
}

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
	}

	return nil
}
