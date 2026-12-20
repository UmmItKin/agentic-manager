package sessions

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func readAgy(id string, limit int) []Message {
	if !isPlainName(id) {
		return nil
	}

	f, err := os.Open(filepath.Join(agyHome, "brain", id, ".system_generated", "logs", "transcript.jsonl"))
	if err != nil {
		return nil
	}
	defer closeQuietly(f)

	r := bufio.NewReaderSize(f, 1<<20)

	var msgs []Message

	for {
		line, err := r.ReadString('\n')
		if m, ok := parseAgyStep(line); ok {
			msgs = append(msgs, m)
		}

		if err != nil {
			break
		}
	}

	return lastMessages(msgs, limit)
}

func parseAgyStep(line string) (Message, bool) {
	var o struct {
		Type    string `json:"type"`
		Content string `json:"content"`
	}
	if json.Unmarshal([]byte(line), &o) != nil {
		return Message{}, false
	}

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

	text = strings.Join(strings.Fields(text), " ")

	return Message{role, text}, role != "" && text != ""
}

func agyTime(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04:05.999999999-07:00", s)
	if err != nil {
		return time.Time{}
	}

	return t
}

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

func scanAgy() []Session {
	db, err := openDB(filepath.Join(agyHome, "conversation_summaries.db"), false)
	if db == nil || err != nil {
		return nil
	}
	defer closeQuietly(db)

	rows, err := db.QueryContext(context.Background(), `select conversation_id, coalesce(title,''), coalesce(preview,''),
		coalesce(last_modified_time,''), coalesce(workspace_uris,'') from conversation_summaries
		where parent_conversation_id = ''
		or parent_conversation_id not in (select conversation_id from conversation_summaries)`)
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()

	var out []Session

	for rows.Next() {
		var id, title, preview, modified, uris string
		if rows.Scan(&id, &title, &preview, &modified, &uris) != nil {
			continue
		}

		if title == "" {
			title = preview
		}

		if title == "" {
			title = NoTitle
		}

		path := filepath.Join(agyHome, "conversations", id+".db")

		var size int64
		if info, err := os.Stat(path); err == nil {
			size = info.Size()
		}

		out = append(out, Session{
			Harness: Agy, Path: path, UUID: id, CWD: agyDir(uris),
			MTime: agyTime(modified), Size: size, Title: title,
		})
	}

	if rows.Err() != nil {
		return nil
	}

	return out
}

func renameAgy(s Session, title string) error {
	db, err := openForWrite("agy", filepath.Join(agyHome, "conversation_summaries.db"))
	if err != nil {
		return err
	}
	defer closeQuietly(db)

	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer rollbackQuietly(tx)

	res, err := tx.ExecContext(context.Background(), `update conversation_summaries set title = ? where conversation_id = ?`, title, s.UUID)
	if err != nil {
		return fmt.Errorf("renaming in the summary table: %w", err)
	}

	if n, _ := res.RowsAffected(); n == 0 {
		return errNotFound
	}

	if _, err := tx.ExecContext(context.Background(), `update conversations_fts set title = ? where conversation_id = ?`, title, s.UUID); err != nil {
		return fmt.Errorf("renaming in the search index: %w", err)
	}

	return tx.Commit()
}

func deleteAgy(s Session) (int, error) {
	db, err := openForWrite("agy", filepath.Join(agyHome, "conversation_summaries.db"))
	if err != nil {
		return 0, err
	}
	defer closeQuietly(db)

	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		return 0, err
	}
	defer rollbackQuietly(tx)

	var parent string
	if err := tx.QueryRowContext(context.Background(), `select parent_conversation_id from conversation_summaries where conversation_id = ?`, s.UUID).Scan(&parent); err != nil {
		return 0, errNotFound
	}

	ids, err := agyDescendants(tx, s.UUID)
	if err != nil {
		return 0, err
	}

	if err := dropAgyRows(tx, ids); err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}

	if err := removeAgyFiles(ids, parent, s.UUID); err != nil {
		return len(ids), fmt.Errorf("deleted from the list, but some files remain: %w", err)
	}

	return len(ids), nil
}

func dropAgyRows(tx *sql.Tx, ids []string) error {
	for _, id := range ids {
		if !isPlainName(id) {
			return fmt.Errorf("refusing odd conversation id %q", id)
		}

		for _, q := range []string{
			`delete from conversation_summaries where conversation_id = ?`,
			`delete from conversations_fts where conversation_id = ?`,
			`delete from conversation_parents where conversation_id = ?`,
		} {
			if _, err := tx.ExecContext(context.Background(), q, id); err != nil {
				return fmt.Errorf("deleting conversation %s: %w", ShortID(id), err)
			}
		}
	}

	return nil
}

func removeAgyFiles(ids []string, parent, deleted string) error {
	var first error

	remove := func(err error) {
		if err != nil && !os.IsNotExist(err) && first == nil {
			first = err
		}
	}

	for _, id := range ids {
		for _, p := range []string{
			filepath.Join(agyHome, "conversations", id+".db"),
			filepath.Join(agyHome, "conversations", id+".db-wal"),
			filepath.Join(agyHome, "conversations", id+".db-shm"),
			filepath.Join(agyHome, "annotations", id+".pbtxt"),
		} {
			remove(os.Remove(p))
		}

		remove(os.RemoveAll(filepath.Join(agyHome, "brain", id)))
	}

	if isPlainName(parent) {
		remove(os.Remove(filepath.Join(agyHome, "brain", parent, ".system_generated", "subagents", deleted+".json")))
	}

	return first
}

func AgySubagents(id string) int { return len(agyFamily(id)) - 1 }

type agyQuerier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func agyDescendants(q agyQuerier, id string) ([]string, error) {
	ids := []string{id}
	for i := 0; i < len(ids); i++ {
		children, err := agyChildren(q, ids[i])
		if err != nil {
			return ids, err
		}

		ids = append(ids, children...)
	}

	return ids, nil
}

func agyChildren(q agyQuerier, id string) ([]string, error) {
	rows, err := q.QueryContext(context.Background(), `select conversation_id from conversation_summaries where parent_conversation_id = ?`, id)
	if err != nil {
		return nil, fmt.Errorf("listing subagent conversations: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var ids []string

	for rows.Next() {
		var child string
		if rows.Scan(&child) == nil {
			ids = append(ids, child)
		}
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing subagent conversations: %w", err)
	}

	return ids, nil
}

func agyFamily(id string) []string {
	db, err := openDB(filepath.Join(agyHome, "conversation_summaries.db"), false)
	if db == nil || err != nil {
		return []string{id}
	}
	defer closeQuietly(db)

	ids, _ := agyDescendants(db, id)

	return ids
}
