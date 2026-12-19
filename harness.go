package main

import (
	"bufio"
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// harness says which tool owns a session. The zero value is Claude Code, so
// sessions built without one keep their Claude behaviour.
type harness uint8

const (
	hClaude harness = iota
	hCodex
	hOpenCode
	hAgy
)

func (h harness) String() string {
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
	errAgyBusy    = errors.New("agy is running; close it before deleting its sessions")
)

// openDB opens an existing SQLite file. A missing file is not an error: the
// tool is simply not installed, so it contributes no sessions.
func openDB(path string, write bool) (*sql.DB, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, nil
	}
	mode := "mode=ro"
	if write {
		mode = "mode=rw&_txlock=immediate"
	}
	return sql.Open("sqlite", "file:"+path+"?"+mode+"&_pragma=busy_timeout(5000)")
}

// codexNames maps a thread id to the name in session_index.jsonl. Codex
// appends one line per rename, so the last line for an id wins.
func codexNames() map[string]string {
	names := map[string]string{}
	f, err := os.Open(filepath.Join(codexHome, "session_index.jsonl"))
	if err != nil {
		return names
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var rec struct {
			ID         string `json:"id"`
			ThreadName string `json:"thread_name"`
		}
		if json.Unmarshal(sc.Bytes(), &rec) == nil && rec.ID != "" && rec.ThreadName != "" {
			names[rec.ID] = rec.ThreadName
		}
	}
	if sc.Err() != nil {
		return map[string]string{} // fall back to threads.title
	}
	return names
}

func scanCodex() []session {
	db, err := openDB(filepath.Join(codexHome, "state_5.sqlite"), false)
	if db == nil || err != nil {
		return nil
	}
	defer db.Close()
	rows, err := db.Query(`select id, coalesce(rollout_path,''), updated_at, coalesce(cwd,''), coalesce(title,'') from threads`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	names := codexNames()
	var out []session
	for rows.Next() {
		var id, rollout, cwd, title string
		var updated int64
		if rows.Scan(&id, &rollout, &updated, &cwd, &title) != nil {
			continue
		}
		if n := names[id]; n != "" {
			title = n
		}
		if title == "" {
			title = "(no title)"
		}
		var size int64
		if info, err := os.Stat(rollout); err == nil {
			size = info.Size()
		}
		out = append(out, session{
			harness: hCodex, path: rollout, uuid: id, cwd: cwd,
			mtime: time.Unix(updated, 0), size: size, title: title,
		})
	}
	if rows.Err() != nil {
		return nil // a half-read list would look complete
	}
	return out
}

func scanOpenCode() []session {
	db, err := openDB(openCodeDB, false)
	if db == nil || err != nil {
		return nil
	}
	defer db.Close()
	rows, err := db.Query(`select id, coalesce(directory,''), coalesce(title,''), time_updated from session_v2 where parent_id is null`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []session
	for rows.Next() {
		var id, dir, title string
		var updated int64
		if rows.Scan(&id, &dir, &title, &updated) != nil {
			continue
		}
		if title == "" {
			title = "(no title)"
		}
		out = append(out, session{
			harness: hOpenCode, path: openCodeDB, uuid: id, cwd: dir,
			mtime: time.UnixMilli(updated), title: title,
		})
	}
	if rows.Err() != nil {
		return nil // a half-read list would look complete
	}
	return out
}

// between returns the text inside the first open...close pair, or s itself
// when the pair is missing.
func between(s, open, close string) string {
	if i := strings.Index(s, open); i >= 0 {
		s = s[i+len(open):]
		if j := strings.Index(s, close); j >= 0 {
			s = s[:j]
		}
	}
	return s
}

// readAgy collects the last limit messages of an Antigravity conversation from
// brain/<id>/.system_generated/logs/transcript.jsonl, one JSON step per line.
// You and agy's replies are kept, and for a subagent conversation the task its
// parent sent it. Tool calls and tool results are left out, as in Claude's
// preview.
func readAgy(id string, limit int) []message {
	if filepath.Base(id) != id {
		return nil
	}
	f, err := os.Open(filepath.Join(agyHome, "brain", id, ".system_generated", "logs", "transcript.jsonl"))
	if err != nil {
		return nil
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	var msgs []message
	for {
		line, err := r.ReadString('\n')
		var o struct {
			Type    string `json:"type"`
			Content string `json:"content"`
		}
		if json.Unmarshal([]byte(line), &o) == nil {
			role, text := "", o.Content
			switch o.Type {
			case "USER_INPUT":
				role, text = "you", between(text, "<USER_REQUEST>", "</USER_REQUEST>")
			case "PLANNER_RESPONSE":
				role = "agy"
			case "SYSTEM_MESSAGE":
				role, text = "task", between(text, "<SYSTEM_MESSAGE>", "</SYSTEM_MESSAGE>")
				if i := strings.Index(text, " content="); i >= 0 {
					text = text[i+len(" content="):]
				}
			}
			if text = strings.Join(strings.Fields(text), " "); role != "" && text != "" {
				msgs = append(msgs, message{role, text})
			}
		}
		if err != nil {
			break
		}
	}
	if limit > 0 && len(msgs) > limit {
		msgs = msgs[len(msgs)-limit:]
	}
	return msgs
}

// agyTime parses the "2026-12-13 15:34:47.412695491+00:00" stamps agy writes.
func agyTime(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04:05.999999999-07:00", s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// agyDir turns the first workspace URI (file:///path) into a plain path.
func agyDir(uris string) string {
	var list []string
	if json.Unmarshal([]byte(uris), &list) != nil || len(list) == 0 {
		return ""
	}
	u, err := url.Parse(list[0])
	if err != nil {
		return ""
	}
	return u.Path
}

// scanAgy lists conversations but not the subagent conversations under them:
// agy makes dozens per task and they have no title. A subagent whose parent is
// gone is still listed, so it can be deleted.
func scanAgy() []session {
	db, err := openDB(filepath.Join(agyHome, "conversation_summaries.db"), false)
	if db == nil || err != nil {
		return nil
	}
	defer db.Close()
	rows, err := db.Query(`select conversation_id, coalesce(title,''), coalesce(preview,''),
		coalesce(last_modified_time,''), coalesce(workspace_uris,'') from conversation_summaries
		where parent_conversation_id = ''
		or parent_conversation_id not in (select conversation_id from conversation_summaries)`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []session
	for rows.Next() {
		var id, title, preview, modified, uris string
		if rows.Scan(&id, &title, &preview, &modified, &uris) != nil {
			continue
		}
		if title == "" {
			title = preview
		}
		if title == "" {
			title = "(no title)"
		}
		path := filepath.Join(agyHome, "conversations", id+".db")
		var size int64
		if info, err := os.Stat(path); err == nil {
			size = info.Size()
		}
		out = append(out, session{
			harness: hAgy, path: path, uuid: id, cwd: agyDir(uris),
			mtime: agyTime(modified), size: size, title: title,
		})
	}
	if rows.Err() != nil {
		return nil // a half-read list would look complete
	}
	return out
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
		f.Close()
		return err
	}
	return f.Close()
}

// renameCodex appends a thread_name record in the shape Codex's own index uses.
// Codex has not been seen to pick up such a record while its app-server is
// already running, so a restart may be needed before "codex resume <name>" finds it.
func renameCodex(s session, title string) error {
	return appendLine(filepath.Join(codexHome, "session_index.jsonl"), struct {
		ID         string `json:"id"`
		ThreadName string `json:"thread_name"`
		UpdatedAt  string `json:"updated_at"`
	}{s.uuid, title, time.Now().UTC().Format("2006-01-02T15:04:05.000000000Z")})
}

// renameOpenCode writes the title to session_v2 (what opencode lists) and to
// session, which older builds read. time_updated is left alone so the session
// keeps its place in the list.
func renameOpenCode(s session, title string) error {
	db, err := openDB(openCodeDB, true)
	if db == nil || err != nil {
		return fmt.Errorf("opencode database: %v", err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`update session_v2 set title = ? where id = ?`, title, s.uuid)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errNotFound
	}
	if _, err := tx.Exec(`update session set title = ? where id = ?`, title, s.uuid); err != nil {
		return err
	}
	return tx.Commit()
}

// renameAgy writes the title to conversation_summaries and to the search index
// (conversations_fts) so search finds the new name too.
func renameAgy(s session, title string) error {
	db, err := openDB(filepath.Join(agyHome, "conversation_summaries.db"), true)
	if db == nil || err != nil {
		return fmt.Errorf("agy database: %v", err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`update conversation_summaries set title = ? where conversation_id = ?`, title, s.uuid)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errNotFound
	}
	if _, err := tx.Exec(`update conversations_fts set title = ? where conversation_id = ?`, title, s.uuid); err != nil {
		return err
	}
	return tx.Commit()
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

// canRename says why a session cannot be renamed right now, or nil. Claude
// and agy keep the title in memory while they run and write it back on exit,
// so a rename would be undone. Codex and opencode are not checked: Codex only
// appends to its index, and opencode writes its title in one transaction.
func canRename(s session) error {
	switch s.harness {
	case hClaude:
		if isRunning(s.uuid) {
			return errRunning
		}
	case hAgy:
		if procRunning("agy") {
			return errAgyRunning
		}
	}
	return nil
}

// deleteAgy (called only while agy is closed) removes an Antigravity conversation and the subagent conversations
// under it. Rows go first, in one transaction, then the files: a failure in
// between leaves unlisted files, never a listed conversation with no file. A
// subagent conversation also loses its entry in its parent's subagents folder.
func deleteAgy(s session) (int, error) {
	db, err := openDB(filepath.Join(agyHome, "conversation_summaries.db"), true)
	if db == nil || err != nil {
		return 0, fmt.Errorf("agy database: %v", err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var parent string
	if err := tx.QueryRow(`select parent_conversation_id from conversation_summaries where conversation_id = ?`, s.uuid).Scan(&parent); err != nil {
		return 0, errNotFound
	}
	ids := []string{s.uuid}
	for i := 0; i < len(ids); i++ {
		rows, err := tx.Query(`select conversation_id from conversation_summaries where parent_conversation_id = ?`, ids[i])
		if err != nil {
			return 0, err
		}
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				ids = append(ids, id)
			}
		}
		rows.Close()
	}
	for _, id := range ids {
		if id == "" || filepath.Base(id) != id || id == "." || id == ".." {
			return 0, fmt.Errorf("refusing odd conversation id %q", id)
		}
		for _, q := range []string{
			`delete from conversation_summaries where conversation_id = ?`,
			`delete from conversations_fts where conversation_id = ?`,
			`delete from conversation_parents where conversation_id = ?`,
		} {
			if _, err := tx.Exec(q, id); err != nil {
				return 0, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	var first error
	for _, id := range ids {
		for _, p := range []string{
			filepath.Join(agyHome, "conversations", id+".db"),
			filepath.Join(agyHome, "conversations", id+".db-wal"),
			filepath.Join(agyHome, "conversations", id+".db-shm"),
			filepath.Join(agyHome, "annotations", id+".pbtxt"),
		} {
			if err := os.Remove(p); err != nil && !os.IsNotExist(err) && first == nil {
				first = err
			}
		}
		if err := os.RemoveAll(filepath.Join(agyHome, "brain", id)); err != nil && first == nil {
			first = err
		}
	}
	if parent != "" && filepath.Base(parent) == parent {
		d := filepath.Join(agyHome, "brain", parent, ".system_generated", "subagents", s.uuid+".json")
		if err := os.Remove(d); err != nil && !os.IsNotExist(err) && first == nil {
			first = err
		}
	}
	if first != nil {
		return len(ids), fmt.Errorf("deleted from the list, but some files remain: %w", first)
	}
	return len(ids), nil
}

// agySubagents counts the conversations under id, so the delete dialog can say
// how many go with it.
func agySubagents(id string) int {
	db, err := openDB(filepath.Join(agyHome, "conversation_summaries.db"), false)
	if db == nil || err != nil {
		return 0
	}
	defer db.Close()
	var n int
	db.QueryRow(`with recursive d(id) as (
		select conversation_id from conversation_summaries where parent_conversation_id = ?
		union select c.conversation_id from conversation_summaries c join d on c.parent_conversation_id = d.id)
		select count(*) from d`, id).Scan(&n)
	return n
}
