package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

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
func agySubagents(id string) int { return len(agyFamily(id)) - 1 }

// agyFamily lists a conversation and the subagent conversations under it.
func agyFamily(id string) []string {
	ids := []string{id}
	db, err := openDB(filepath.Join(agyHome, "conversation_summaries.db"), false)
	if db == nil || err != nil {
		return ids
	}
	defer db.Close()
	for i := 0; i < len(ids); i++ {
		rows, err := db.Query(`select conversation_id from conversation_summaries where parent_conversation_id = ?`, ids[i])
		if err != nil {
			break
		}
		for rows.Next() {
			var c string
			if rows.Scan(&c) == nil {
				ids = append(ids, c)
			}
		}
		rows.Close()
	}
	return ids
}
