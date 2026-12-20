package sessions

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
)

// Message is one turn of a conversation, with who said it.
type Message struct {
	Role string
	Text string
}

// parseTurn reads one transcript line as a spoken turn. Meta records, tool
// output and empty lines are not turns.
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

	role := "you"
	if o.Type == "assistant" {
		role = "claude"
	}

	return Message{Role: role, Text: t}, true
}

// readConversation collects the last limit text messages of a session.
func readConversation(path string, limit int) []Message {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer closeQuietly(f)

	r := bufio.NewReaderSize(f, 1<<20)

	var msgs []Message

	for {
		line, err := r.ReadString('\n')
		if m, ok := parseTurn(line); ok {
			msgs = append(msgs, m)
		}

		if err != nil {
			break
		}
	}

	return lastMessages(msgs, limit)
}

// lastMessages keeps the last limit messages, or all of them when limit is 0.
func lastMessages(msgs []Message, limit int) []Message {
	if limit > 0 && len(msgs) > limit {
		return msgs[len(msgs)-limit:]
	}

	return msgs
}

// Conversation reads the last limit spoken messages of a session from its
// tool's files. The tools that keep no transcript give none.
func Conversation(s Session, limit int) []Message {
	if s.Harness == Agy {
		return readAgy(s.UUID, limit)
	}

	return readConversation(s.Path, limit)
}
