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

// readConversation collects the last limit text messages of a session.
func readConversation(path string, limit int) []message {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	var msgs []message
	for {
		line, err := r.ReadString('\n')
		if line != "" {
			var o jsonLine
			isTurn := json.Unmarshal([]byte(line), &o) == nil && (o.Type == "user" || o.Type == "assistant") && !o.IsMeta
			if isTurn {
				t := strings.Join(strings.Fields(userText(o.Message.Content)), " ")
				isNoise := t == "" || strings.HasPrefix(t, "<") || strings.HasPrefix(t, "[Request interrupted")
				if !isNoise {
					role := "you"
					if o.Type == "assistant" {
						role = "claude"
					}
					msgs = append(msgs, message{role: role, text: t})
				}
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
			rw := runewidth.RuneWidth(runes[i])
			if rw < 1 {
				rw = 1
			}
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
	w := width - 3
	if w < 10 {
		w = 10
	}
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

// previewKey scrolls the preview and closes it on Esc or Enter.
func (a *app) previewKey(ev *tcell.EventKey) {
	switch ev.Key() {
	case tcell.KeyEsc, tcell.KeyEnter:
		a.mode = modeNormal
	case tcell.KeyUp:
		a.previewScroll(-1)
	case tcell.KeyDown:
		a.previewScroll(1)
	case tcell.KeyPgUp:
		a.previewScroll(-10)
	case tcell.KeyPgDn:
		a.previewScroll(10)
	case tcell.KeyHome:
		a.pvOffset = 0
	case tcell.KeyEnd:
		a.pvOffset = len(a.preview)
		a.clampPreview()
	case tcell.KeyRune:
		switch ev.Rune() {
		case 'q':
			a.mode = modeNormal
		case 'j':
			a.previewScroll(1)
		case 'k':
			a.previewScroll(-1)
		case 'g':
			a.pvOffset = 0
		case 'G':
			a.pvOffset = len(a.preview)
			a.clampPreview()
		}
	}
}

// previewScroll scrolls the preview by d rows, within its length.
func (a *app) previewScroll(d int) {
	a.pvOffset += d
	a.clampPreview()
}

// clampPreview keeps the body (everything after the header line) in range.
func (a *app) clampPreview() {
	maxOff := len(a.preview) - 1 - a.pvRows
	if maxOff < 0 {
		maxOff = 0
	}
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
