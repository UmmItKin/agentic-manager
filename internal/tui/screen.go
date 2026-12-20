package tui

import (
	"fmt"
	"strings"

	"github.com/UmmItKin/agentic-manager/internal/sessions"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"
)

// clip truncates s to w terminal columns, counting wide runes as two.
func clip(s string, w int) string {
	if w <= 0 {
		return ""
	}

	return runewidth.Truncate(s, w, "")
}

// The drawing helpers below take tcell's own arguments (screen, position,
// style), which is why a few have more than four parameters.

// put draws text at (x, y), clipped at maxX, and returns the next free column.
func put(scr tcell.Screen, x, y, maxX int, style tcell.Style, text string) int {
	for _, r := range clip(text, maxX-x) {
		w := max(runewidth.RuneWidth(r), 1)
		scr.SetContent(x, y, r, nil, style)
		x += w
	}

	return x
}

// fill paints blanks in style from x up to maxX.
func fill(scr tcell.Screen, x, y, maxX int, style tcell.Style) {
	for ; x < maxX; x++ {
		scr.SetContent(x, y, ' ', nil, style)
	}
}

// drawRow paints one session line, column by column, in the Tokyo Night palette.
func (a *app) drawRow(scr tcell.Screen, y, w int, s sessions.Session, selected bool) {
	bg := func(st tcell.Style) tcell.Style {
		if selected {
			return st.Background(colSelBg)
		}

		return st
	}

	proj := sessions.PrettyPath(s.CWD)
	if proj == "" {
		proj = s.Project
	}

	mark, markStyle := "  ", styleDim
	if selected {
		mark, markStyle = "❯ ", harnessStyle(s.Harness)
	}

	x := 0
	x = put(scr, x, y, w, bg(markStyle), mark)
	x = put(scr, x, y, w, bg(harnessStyle(s.Harness)), fmt.Sprintf("%-8s", s.Harness.String()))
	x = put(scr, x, y, w, bg(styleNormal), "  ")
	x = put(scr, x, y, w, bg(styleID), fmt.Sprintf("%-8s", sessions.ShortID(s.UUID)))
	x = put(scr, x, y, w, bg(styleNormal), "  ")
	x = put(scr, x, y, w, bg(styleDate), fmt.Sprintf("%-16s", s.MTime.Format("2006-01-02 15:04")))
	x = put(scr, x, y, w, bg(styleNormal), "  ")
	x = put(scr, x, y, w, bg(styleSize), fmt.Sprintf("%6s", sessions.HumanSize(s.Size)))
	x = put(scr, x, y, w, bg(styleNormal), "  ")
	x = put(scr, x, y, w, bg(stylePath), fmt.Sprintf("%-24s", tail(proj, 24)))
	x = put(scr, x, y, w, bg(styleNormal), "  ")

	titleStyle := styleNormal
	if s.Title == sessions.NoTitle {
		titleStyle = styleDim
	}

	x = put(scr, x, y, w, bg(titleStyle), s.Title)
	if selected {
		fill(scr, x, y, w, styleNormal.Background(colSelBg))
	}
}

// draw paints one frame: the list or the preview, then the footer and any dialog.
func (a *app) draw(scr tcell.Screen) {
	scr.Clear()

	w, h := scr.Size()
	if w < 20 || h < 4 {
		scr.Show()
		return
	}

	if a.mode == modePreview {
		a.drawPreview(scr, w, h)
		return
	}

	a.drawList(scr, w, h)
	a.drawFooter(scr, w, h)
	a.drawModal(scr, w, h)
	scr.Show()
}

// drawList draws the title, the column header and the visible rows, and
// scrolls so the cursor stays on screen.
func (a *app) drawList(scr tcell.Screen, w, h int) {
	title, titleStyle := "✳ All sessions", styleTitle

	if a.tool != 0 {
		tool := sessions.Harness(a.tool - 1) //nolint:gosec // a.tool is 1 to 4 here
		title, titleStyle = "✳ "+tool.String()+" sessions", styleTitle.Foreground(harnessColor(tool))
	}

	put(scr, 0, 0, w, titleStyle, title)

	head := fmt.Sprintf("  %-8s  %-8s  %-16s  %6s  %-24s  %s", "from", "id", "date", "size", "project", "title")
	put(scr, 0, 1, w, styleHeader, head)

	rows := h - 4

	if a.cur < a.offset {
		a.offset = a.cur
	}

	if a.cur >= a.offset+rows {
		a.offset = a.cur - rows + 1
	}

	if a.offset > 0 && a.offset > len(a.view)-1 {
		a.offset = max(len(a.view)-1, 0)
	}

	for i := range rows {
		idx := a.offset + i
		if idx >= len(a.view) {
			break
		}

		a.drawRow(scr, 2+i, w, a.view[idx], idx == a.cur)
	}

	if len(a.view) == 0 {
		put(scr, 0, 2, w, styleDim, "no matching sessions")
	}
}

// drawFooter draws the key hint and, below it, the filter being typed, a
// status message, or the selected session's id and folder.
func (a *app) drawFooter(scr tcell.Screen, w, h int) {
	put(scr, 0, h-2, w, styleDim, hint)

	y := h - 1
	if a.mode == modeFilter {
		x := put(scr, 0, y, w, styleDim, "filter: ")
		x = put(scr, x, y, w, styleYellow, a.input)
		put(scr, x, y, w, styleDim, "_")

		return
	}

	if a.status != "" {
		put(scr, 0, y, w, styleCyan, a.status)
		return
	}

	x := 0
	if a.filter != "" {
		x = put(scr, x, y, w, styleDim, "filter: ")
		x = put(scr, x, y, w, styleYellow, a.filter)
		x = put(scr, x, y, w, styleDim, "  ")
	}

	if s, ok := a.selected(); ok {
		x = put(scr, x, y, w, styleID, s.UUID)
		x = put(scr, x, y, w, styleDim, "  ")

		p := sessions.PrettyPath(s.CWD)
		if p == "" {
			p = sessions.PrettyPath(s.Path)
		}

		put(scr, x, y, w, stylePath, p)
	}
}

// drawModal draws the dialog of the current mode over the list, if it has one.
func (a *app) drawModal(scr tcell.Screen, w, h int) {
	switch a.mode {
	case modeConfirm:
		a.drawConfirm(scr, w, h)
	case modeRename:
		a.drawRename(scr, w, h)
	case modeMove:
		a.drawMove(scr, w, h)
	case modeBackup:
		a.drawBackup(scr, w, h)
	case modeImport:
		a.drawImport(scr, w, h)
	default:
		// the list needs no dialog
	}
}

// dimBackdrop fades everything already drawn. Terminals cannot blur text, so
// flattening it to one low-contrast colour keeps the focus on the dialog.
func dimBackdrop(scr tcell.Screen, w, h int) {
	for y := range h {
		for x := 0; x < w; {
			str, _, cw := scr.Get(x, y)
			scr.Put(x, y, str, styleBackdrop)
			x += max(cw, 1)
		}
	}
}

// tailWidth keeps the end of s that fits in w terminal columns.
func tailWidth(s string, w int) string {
	r := []rune(s)

	used, i := 0, len(r)
	for i > 0 {
		rw := max(runewidth.RuneWidth(r[i-1]), 1)
		if used+rw > w {
			break
		}

		used += rw
		i--
	}

	return string(r[i:])
}

// dlgTextWidth is how wide dialog text may be: it grows with the screen up to
// 80 columns and shrinks with it down to 20.
func dlgTextWidth(w int) int { return max(20, min(w-8, 80)) }

// wrapWidth cuts s into rows at most w columns wide. It cuts at any rune, so
// a path with no spaces still wraps.
func wrapWidth(s string, w int) []string {
	var (
		rows []string
		cur  strings.Builder
	)

	used := 0

	for _, r := range s {
		rw := max(runewidth.RuneWidth(r), 1)
		if used+rw > w && used > 0 {
			rows = append(rows, cur.String())
			cur.Reset()

			used = 0
		}

		cur.WriteRune(r)

		used += rw
	}

	return append(rows, cur.String())
}

// wrapRows draws prefix then text as dialog rows that wrap to the screen. Rows
// after the first are indented under the text.
func wrapRows(prefix, text string, w int, style tcell.Style) []dlgLine {
	pw := runewidth.StringWidth(prefix)

	var rows []dlgLine

	for i, part := range wrapWidth(text, max(dlgTextWidth(w)-pw, 4)) {
		p := strings.Repeat(" ", pw)
		if i == 0 {
			p = prefix
		}

		rows = append(rows, dlgLine{p + part, style, false})
	}

	return rows
}

// tail keeps the end of a long path, marked with a leading "…", and cuts at a
// "/" so no folder name is shown half.
func tail(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}

	t := string(r[len(r)-(n-1):])
	if i := strings.Index(t, "/"); i >= 0 {
		t = t[i:]
	}

	return "…" + t
}
