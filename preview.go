package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"
)

// previewLine is one styled row of the conversation preview. Like dlgLine it
// is written as positional literals.
type previewLine struct {
	text  string
	style tcell.Style
}

// message is one turn of a conversation, with who said it.
type message struct {
	role string
	text string
}

// parseTurn reads one transcript line as a spoken turn. Meta records, tool
// output and empty lines are not turns.
func parseTurn(line string) (message, bool) {
	var o jsonLine

	isTurn := json.Unmarshal([]byte(line), &o) == nil && (o.Type == "user" || o.Type == "assistant") && !o.IsMeta
	if !isTurn {
		return message{}, false
	}

	t := strings.Join(strings.Fields(userText(o.Message.Content)), " ")
	if t == "" || isNoise(t) {
		return message{}, false
	}

	role := "you"
	if o.Type == "assistant" {
		role = "claude"
	}

	return message{role: role, text: t}, true
}

// readConversation collects the last limit text messages of a session.
func readConversation(path string, limit int) []message {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer closeQuietly(f)

	r := bufio.NewReaderSize(f, 1<<20)

	var msgs []message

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
func lastMessages(msgs []message, limit int) []message {
	if limit > 0 && len(msgs) > limit {
		return msgs[len(msgs)-limit:]
	}

	return msgs
}

// wrap breaks text into lines of at most width terminal columns.
func wrap(text string, width int) []string {
	if width < 1 {
		width = 1
	}

	var lines []string

	runes := []rune(text)
	for len(runes) > 0 {
		w, i := 0, 0
		for i < len(runes) {
			rw := max(runewidth.RuneWidth(runes[i]), 1)
			if w+rw > width {
				break
			}

			w += rw
			i++
		}

		if i == 0 {
			i = 1
		}

		lines = append(lines, string(runes[:i]))
		runes = runes[i:]
	}

	return lines
}

// buildPreview reads the end of the session's conversation and wraps it to the screen width.
func buildPreview(s session, width int) []previewLine {
	w := max(width-3, 10)
	out := []previewLine{{fmt.Sprintf("✳ preview  %s  %s", short(s.uuid), s.title), styleTitle}}
	out = append(out, previewLine{"", styleNormal})

	var msgs []message
	if s.harness == hAgy {
		msgs = readAgy(s.uuid, 200)
	} else {
		msgs = readConversation(s.path, 200)
	}

	for _, m := range msgs {
		roleStyle := styleClaude
		if m.role == "agy" || m.role == "task" {
			roleStyle = harnessStyle(hAgy)
		}

		if m.role == "you" {
			roleStyle = styleUser
		}

		out = append(out, previewLine{m.role, roleStyle})
		for _, ln := range wrap(m.text, w) {
			out = append(out, previewLine{"  " + ln, styleNormal})
		}

		out = append(out, previewLine{"", styleNormal})
	}

	if len(msgs) == 0 {
		out = append(out, previewLine{"(no messages)", styleDim})
	}

	return out
}

// previewKeys and previewRunes map keys to a scroll step.
var (
	previewKeys = map[tcell.Key]int{
		tcell.KeyUp: -1, tcell.KeyDown: 1, tcell.KeyPgUp: -10, tcell.KeyPgDn: 10,
		tcell.KeyHome: moveTop, tcell.KeyEnd: moveBottom,
	}
	previewRunes = map[rune]int{'k': -1, 'j': 1, 'g': moveTop, 'G': moveBottom}
)

// moveTop and moveBottom are the scroll steps that jump to either end.
const (
	moveTop    = -1 << 30
	moveBottom = 1 << 30
)

// previewKey scrolls the preview and closes it on Esc, Enter or q.
func (a *app) previewKey(ev *tcell.EventKey) {
	key := ev.Key()
	if key == tcell.KeyEsc || key == tcell.KeyEnter || (key == tcell.KeyRune && ev.Rune() == 'q') {
		a.mode = modeNormal

		return
	}

	step, ok := previewKeys[key]
	if key == tcell.KeyRune {
		step, ok = previewRunes[ev.Rune()]
	}

	if ok {
		a.previewScroll(step)
	}
}

// previewScroll scrolls the preview by d rows, within its length.
func (a *app) previewScroll(d int) {
	a.pvOffset += d
	a.clampPreview()
}

// clampPreview keeps the body (everything after the header line) in range.
func (a *app) clampPreview() {
	maxOff := max(len(a.preview)-1-a.pvRows, 0)
	if a.pvOffset < 0 {
		a.pvOffset = 0
	}

	if a.pvOffset > maxOff {
		a.pvOffset = maxOff
	}
}

// drawPreview draws the preview over the whole screen.
func (a *app) drawPreview(scr tcell.Screen, w, h int) {
	rows := h - 2
	a.pvRows = rows
	a.clampPreview()

	if len(a.preview) > 0 {
		put(scr, 0, 0, w, styleTitle, a.preview[0].text)
	}

	for i := range rows {
		idx := 1 + a.pvOffset + i
		if idx >= len(a.preview) {
			break
		}

		pl := a.preview[idx]
		put(scr, 0, 1+i, w, pl.style, pl.text)
	}

	put(scr, 0, h-1, w, styleDim, "j/k scroll  g/G top/end  q back")
	scr.Show()
}
