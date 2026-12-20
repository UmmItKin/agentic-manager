package main

import (
	"context"
	"fmt"
	"time"
)

// scanOpenCode lists the top-level sessions in OpenCode's database.
func scanOpenCode() []session {
	db, err := openDB(openCodeDB, false)
	if db == nil || err != nil {
		return nil
	}
	defer closeQuietly(db)

	rows, err := db.QueryContext(context.Background(), `select id, coalesce(directory,''), coalesce(title,''), time_updated from session_v2 where parent_id is null`)
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()

	var out []session

	for rows.Next() {
		var (
			id, dir, title string
			updated        int64
		)
		if rows.Scan(&id, &dir, &title, &updated) != nil {
			continue
		}

		if title == "" {
			title = noTitle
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

// renameOpenCode writes the title to session_v2 (what opencode lists) and to
// session, which older builds read. time_updated is left alone so the session
// keeps its place in the list.
func renameOpenCode(s session, title string) error {
	db, err := openForWrite("opencode", openCodeDB)
	if err != nil {
		return err
	}
	defer closeQuietly(db)

	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer rollbackQuietly(tx)

	res, err := tx.ExecContext(context.Background(), `update session_v2 set title = ? where id = ?`, title, s.uuid)
	if err != nil {
		return fmt.Errorf("renaming in session_v2: %w", err)
	}

	if n, _ := res.RowsAffected(); n == 0 {
		return errNotFound
	}

	if _, err := tx.ExecContext(context.Background(), `update session set title = ? where id = ?`, title, s.uuid); err != nil {
		return fmt.Errorf("renaming in session: %w", err)
	}

	return tx.Commit()
}
