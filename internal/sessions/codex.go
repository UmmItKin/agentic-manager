package sessions

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func codexNames() map[string]string {
	names := map[string]string{}

	f, err := os.Open(filepath.Join(CodexHome, "session_index.jsonl"))
	if err != nil {
		return names
	}
	defer closeQuietly(f)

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
		return map[string]string{}
	}

	return names
}

func scanCodex() []Session {
	db, err := openDB(filepath.Join(CodexHome, "state_5.sqlite"), false)
	if db == nil || err != nil {
		return nil
	}
	defer closeQuietly(db)

	rows, err := db.QueryContext(context.Background(), `select id, coalesce(rollout_path,''), updated_at, coalesce(cwd,''), coalesce(title,'') from threads`)
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()

	names := codexNames()

	var out []Session

	for rows.Next() {
		var (
			id, rollout, cwd, title string
			updated                 int64
		)
		if rows.Scan(&id, &rollout, &updated, &cwd, &title) != nil {
			continue
		}

		if n := names[id]; n != "" {
			title = n
		}

		if title == "" {
			title = NoTitle
		}

		var size int64
		if info, err := os.Stat(rollout); err == nil {
			size = info.Size()
		}

		out = append(out, Session{
			Harness: Codex, Path: rollout, UUID: id, CWD: cwd,
			MTime: time.Unix(updated, 0), Size: size, Title: title,
		})
	}

	if rows.Err() != nil {
		return nil
	}

	return out
}

func parseCodex(line string) (Message, bool) {
	var o struct {
		Type    string `json:"type"`
		Payload struct {
			Type    string `json:"type"`
			Message string `json:"message"`
			Item    struct {
				Type    string          `json:"type"`
				Content json.RawMessage `json:"content"`
			} `json:"item"`
		} `json:"payload"`
	}
	if json.Unmarshal([]byte(line), &o) != nil || o.Type != "event_msg" {
		return Message{}, false
	}

	role, text := "", o.Payload.Message

	switch o.Payload.Type {
	case "user_message":
		role = roleUser
	case "agent_message":
		role = Codex.String()
	case "item_completed":
		text = userText(o.Payload.Item.Content)

		switch o.Payload.Item.Type {
		case "UserMessage":
			role = roleUser
		case "AgentMessage":
			role = Codex.String()
		}
	}

	text = strings.Join(strings.Fields(text), " ")

	return Message{role, text}, role != "" && text != ""
}

func renameCodex(s Session, title string) error {
	return appendLine(filepath.Join(CodexHome, "session_index.jsonl"), struct {
		ID         string `json:"id"`
		ThreadName string `json:"thread_name"`
		UpdatedAt  string `json:"updated_at"`
	}{s.UUID, title, time.Now().UTC().Format("2006-01-02T15:04:05.000000000Z")})
}
