package sessions

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

func scanOpenCode() []Session {
	db, err := openDB(OpenCodeDB, false)
	if db == nil || err != nil {
		return nil
	}
	defer closeQuietly(db)

	rows, err := db.QueryContext(context.Background(), `select id, coalesce(directory,''), coalesce(title,''), time_updated from session_v2 where parent_id is null`)
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()

	var out []Session

	for rows.Next() {
		var (
			id, dir, title string
			updated        int64
		)
		if rows.Scan(&id, &dir, &title, &updated) != nil {
			continue
		}

		if title == "" {
			title = NoTitle
		}

		out = append(out, Session{
			Harness: OpenCode, Path: OpenCodeDB, UUID: id, CWD: dir,
			MTime: time.UnixMilli(updated), Title: title,
		})
	}

	if rows.Err() != nil {
		return nil
	}

	return out
}

func readOpenCode(id string, limit int) []Message {
	db, err := openDB(OpenCodeDB, false)
	if db == nil || err != nil {
		return nil
	}
	defer closeQuietly(db)

	rows, err := db.QueryContext(context.Background(), `select id, type = 'user', coalesce(case type when 'user' then data ->> '$.text' else
		(select group_concat(value ->> '$.text', ' ') from json_each(data, '$.content') where value ->> '$.type' = 'text') end, '')
		from session_message where session_id = ? and type in ('user', 'assistant') order by seq desc`, id)
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()

	var msgs []Message

	for (limit <= 0 || len(msgs) < limit) && rows.Next() {
		var (
			msgID, text string
			fromUser    bool
		)
		if rows.Scan(&msgID, &fromUser, &text) != nil {
			continue
		}

		if text == "" && db.QueryRowContext(context.Background(), `select group_concat(data ->> '$.text', ' ' order by ordinal)
			from session_part where message_id = ? and type = 'text'`, msgID).Scan(&text) != nil {
			continue
		}

		role := OpenCode.String()
		if fromUser {
			role = roleUser
		}

		if text = strings.Join(strings.Fields(text), " "); text != "" {
			msgs = append(msgs, Message{role, text})
		}
	}

	if rows.Err() != nil {
		return nil
	}

	slices.Reverse(msgs)

	return msgs
}

func renameOpenCode(s Session, title string) error {
	db, err := openForWrite("opencode", OpenCodeDB)
	if err != nil {
		return err
	}
	defer closeQuietly(db)

	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer rollbackQuietly(tx)

	res, err := tx.ExecContext(context.Background(), `update session_v2 set title = ? where id = ?`, title, s.UUID)
	if err != nil {
		return fmt.Errorf("renaming in session_v2: %w", err)
	}

	if n, _ := res.RowsAffected(); n == 0 {
		return errNotFound
	}

	var legacy int
	if err := tx.QueryRowContext(context.Background(), `select count(*) from sqlite_master where type = 'table' and name = 'session'`).Scan(&legacy); err != nil {
		return fmt.Errorf("looking for the session table: %w", err)
	}

	if legacy > 0 {
		if _, err := tx.ExecContext(context.Background(), `update session set title = ? where id = ?`, title, s.UUID); err != nil {
			return fmt.Errorf("renaming in session: %w", err)
		}
	}

	return tx.Commit()
}
