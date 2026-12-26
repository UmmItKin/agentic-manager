package sessions

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
)

type Message struct {
	Role string
	Text string
}

func parseTurn(line string) (Message, bool) {
	var o jsonLine

	isTurn := json.Unmarshal([]byte(line), &o) == nil && (o.Type == "user" || o.Type == "assistant") && !o.IsMeta
	if !isTurn {
		return Message{}, false
	}

	t := strings.Join(strings.Fields(userText(o.Message.Content)), " ")
	if t == "" || isNoise(t) {
		return Message{}, false
	}

	role := roleUser
	if o.Type == "assistant" {
		role = "claude"
	}

	return Message{Role: role, Text: t}, true
}

func readMessages(path string, limit int, parse func(string) (Message, bool)) []Message {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer closeQuietly(f)

	r := bufio.NewReaderSize(f, 1<<20)

	var msgs []Message

	for {
		line, err := r.ReadString('\n')
		if m, ok := parse(line); ok {
			msgs = append(msgs, m)
		}

		if err != nil {
			break
		}
	}

	return lastMessages(msgs, limit)
}

func lastMessages(msgs []Message, limit int) []Message {
	if limit > 0 && len(msgs) > limit {
		return msgs[len(msgs)-limit:]
	}

	return msgs
}

func Conversation(s Session, limit int) []Message {
	switch s.Harness {
	case Codex:
		return readMessages(s.Path, limit, parseCodex)
	case OpenCode:
		return readOpenCode(s.UUID, limit)
	case Agy:
		return readAgy(s.UUID, limit)
	default:
		return readMessages(s.Path, limit, parseTurn)
	}
}
