package tui

import (
	"fmt"

	"github.com/UmmItKin/agentic-manager/internal/sessions"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"
)

type previewLine struct {
	text  string
	style tcell.Style
}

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

func buildPreview(s sessions.Session, width int) []previewLine {
	w := max(width-3, 10)
	out := []previewLine{{fmt.Sprintf("✳ preview  %s  %s", sessions.ShortID(s.UUID), s.Title), styleTitle}}
	out = append(out, previewLine{"", styleNormal})

	msgs := sessions.Conversation(s, 200)

	for _, m := range msgs {
		roleStyle := styleClaude
		if m.Role == "agy" || m.Role == "task" {
			roleStyle = harnessStyle(sessions.Agy)
		}

		if m.Role == "you" {
			roleStyle = styleUser
		}

		out = append(out, previewLine{m.Role, roleStyle})
		for _, ln := range wrap(m.Text, w) {
			out = append(out, previewLine{"  " + ln, styleNormal})
		}

		out = append(out, previewLine{"", styleNormal})
	}

	if len(msgs) == 0 {
		out = append(out, previewLine{"(no messages)", styleDim})
	}

	return out
}

var (
	previewKeys = map[tcell.Key]int{
		tcell.KeyUp: -1, tcell.KeyDown: 1, tcell.KeyPgUp: -10, tcell.KeyPgDn: 10,
		tcell.KeyHome: moveTop, tcell.KeyEnd: moveBottom,
	}
	previewRunes = map[rune]int{'k': -1, 'j': 1, 'g': moveTop, 'G': moveBottom}
)

const (
	moveTop    = -1 << 30
	moveBottom = 1 << 30
)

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

func (a *app) previewScroll(d int) {
	a.pvOffset += d
	a.clampPreview()
}

func (a *app) clampPreview() {
	maxOff := max(len(a.preview)-1-a.pvRows, 0)
	if a.pvOffset < 0 {
		a.pvOffset = 0
	}

	if a.pvOffset > maxOff {
		a.pvOffset = maxOff
	}
}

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
