package tui

import (
	"fmt"
	"os"
	"strings"

	"github.com/UmmItKin/agentic-manager/internal/sessions"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"
)

// drawMove overlays the move-project prompt with the new folder name as a preview.
func (a *app) drawMove(scr tcell.Screen, w, h int) {
	s := a.pending
	if s == nil {
		return
	}

	count := 0

	for _, x := range a.full {
		if x.Project == s.Project {
			count++
		}
	}

	old := sessions.PrettyPath(a.moveFrom)
	if old == "" {
		old = "(unknown)"
	}

	np := sessions.ExpandPath(a.input)

	hint, hintStyle := "-> "+sessions.ProjectKey(np), styleModalDim
	if strings.TrimSpace(a.input) == "" {
		hint = ""
	} else if sessions.ProjectKey(np) == s.Project {
		hint, hintStyle = "same as the current path", styleModalWarn
	} else if sessions.ProjectExists(sessions.ProjectKey(np)) {
		hint, hintStyle = "a project for that path already exists", styleModalWarn
	} else if _, err := os.Stat(np); err != nil {
		hint, hintStyle = "folder does not exist yet; "+hint, styleModalWarn
	}

	lines := []dlgLine{
		{"Move project", styleModalAccent, false},
		{"", styleModal, false},
		{fmt.Sprintf("%d sessions  %s", count, s.Project), styleModalDim, false},
	}
	lines = append(lines, wrapRows("from  ", old, w, styleModal)...)
	lines = append(lines, wrapRows("to    > ", a.input+"_", w, styleModal)...)
	lines = append(lines, wrapRows("      ", hint, w, hintStyle)...)

	if len(a.cands) > 0 {
		shown := a.cands

		more := ""
		if len(shown) > 6 {
			shown, more = shown[:6], "  ..."
		}

		lines = append(lines, dlgLine{"      " + strings.Join(shown, "/  ") + "/" + more, styleModalAccent, false})
	}

	lines = append(lines,
		dlgLine{"", styleModal, false},
		dlgLine{"[Tab] Complete    [Enter] Move    [Esc] Cancel", styleModalDim, false},
	)
	if !drawDialog(scr, w, h, lines, styleBorderAccent, 58) {
		put(scr, 0, h-1, w, styleCyan, "move to: "+tailWidth(a.input, w-11)+"_")
	}
}

// dlgLine is one row of a dialog. A selected row is highlighted to the edge.
// shortcut: dialogs write these as positional literals, one row per line, which
// reads like the screen; switch to field names if the type grows a field.
type dlgLine struct {
	text       string
	style      tcell.Style
	isSelected bool
}

// drawDialog dims the screen and draws a centered, bordered box. It reports
// false, drawing nothing, when the terminal is too small for the box.
func drawDialog(scr tcell.Screen, w, h int, lines []dlgLine, border tcell.Style, minInner int) bool {
	inner := minInner
	for _, ln := range lines {
		if n := runewidth.StringWidth(ln.text); n > inner {
			inner = n
		}
	}

	inner = max(min(inner, w-8), 20)
	bw := min(inner+4, w)

	bh := len(lines) + 2
	if w < 24 || h < bh+2 {
		return false
	}

	x0 := (w - bw) / 2
	y0 := (h - bh) / 2
	dimBackdrop(scr, w, h)
	drawBox(scr, x0, y0, bw, bh, border)

	for i, ln := range lines {
		end := put(scr, x0+2, y0+1+i, x0+bw-1, ln.style, ln.text)
		if ln.isSelected {
			fill(scr, end, y0+1+i, x0+bw-1, ln.style)
		}
	}

	return true
}

// drawBox clears a bw by bh area at x0, y0 and draws a rounded border around it.
func drawBox(scr tcell.Screen, x0, y0, bw, bh int, border tcell.Style) {
	for y := y0; y < y0+bh; y++ {
		// A wide rune straddling the left edge would hide the border.
		if _, _, cw := scr.Get(x0-1, y); cw == 2 {
			scr.SetContent(x0-1, y, ' ', nil, styleBackdrop)
		}

		for x := x0; x < x0+bw; x++ {
			scr.SetContent(x, y, ' ', nil, styleModalBg)
		}
	}

	scr.SetContent(x0, y0, '╭', nil, border)
	scr.SetContent(x0+bw-1, y0, '╮', nil, border)
	scr.SetContent(x0, y0+bh-1, '╰', nil, border)
	scr.SetContent(x0+bw-1, y0+bh-1, '╯', nil, border)

	for x := x0 + 1; x < x0+bw-1; x++ {
		scr.SetContent(x, y0, '─', nil, border)
		scr.SetContent(x, y0+bh-1, '─', nil, border)
	}

	for y := y0 + 1; y < y0+bh-1; y++ {
		scr.SetContent(x0, y, '│', nil, border)
		scr.SetContent(x0+bw-1, y, '│', nil, border)
	}
}

// drawConfirm overlays a centered prompt screen over the list.
func (a *app) drawConfirm(scr tcell.Screen, w, h int) {
	s := a.pending
	if s == nil {
		return
	}

	cwd := sessions.PrettyPath(s.CWD)
	if cwd == "" {
		cwd = sessions.PrettyPath(s.Path)
	}

	lines := []dlgLine{
		{"Delete session?", styleModalTitle, false},
		{"", styleModal, false},
		{sessions.ShortID(s.UUID) + "  " + s.Title, styleModal, false},
		{cwd, styleModal, false},
		{sessions.PrettyPath(s.Path), styleModalDim, false},
		{"", styleModal, false},
	}
	if a.kids > 0 {
		lines = append(lines[:len(lines)-1], dlgLine{fmt.Sprintf("%d subagent conversations go with it.", a.kids), styleModalDim, false}, lines[len(lines)-1])
	}

	for i, opt := range []string{"Delete", "Cancel"} {
		mark, st := "  ", styleModal
		if i == a.confirm {
			mark, st = "> ", styleModalSel
		}

		lines = append(lines, dlgLine{mark + opt, st, i == a.confirm})
	}

	lines = append(lines,
		dlgLine{"", styleModal, false},
		dlgLine{"[↑/↓] Select    [Enter] Confirm    [Esc] Cancel", styleModalDim, false},
	)
	if !drawDialog(scr, w, h, lines, styleBorder, 0) {
		q := fmt.Sprintf("delete %s %s? [y/N]", sessions.ShortID(s.UUID), s.Title)
		put(scr, 0, h-1, w, styleRed, q)
	}
}

// drawRename overlays the rename prompt with a one-line text field.
func (a *app) drawRename(scr tcell.Screen, w, h int) {
	s := a.pending
	if s == nil {
		return
	}

	where := sessions.PrettyPath(s.CWD)
	if where == "" {
		where = sessions.PrettyPath(s.Path)
	}

	lines := []dlgLine{
		{"Rename session", styleModalAccent, false},
		{"", styleModal, false},
	}
	lines = append(lines, wrapRows("", sessions.ShortID(s.UUID)+"  "+where, w, styleModalDim)...)
	lines = append(lines, dlgLine{"", styleModal, false})
	lines = append(lines, wrapRows("> ", a.input+"_", w, styleModal)...)

	lines = append(lines,
		dlgLine{"", styleModal, false},
		dlgLine{"[Enter] Save    [Esc] Cancel", styleModalDim, false},
	)
	if !drawDialog(scr, w, h, lines, styleBorderAccent, 58) {
		put(scr, 0, h-1, w, styleCyan, "rename: "+tailWidth(a.input, w-10)+"_")
	}
}

// drawBackup draws the backup dialog: which session, and the path to save to.
func (a *app) drawBackup(scr tcell.Screen, w, h int) {
	s := a.pending
	if s == nil {
		return
	}

	lines := []dlgLine{
		{"Back up session", styleModalAccent, false},
		{"", styleModal, false},
	}
	lines = append(lines, wrapRows("", sessions.ShortID(s.UUID)+"  "+s.Harness.String()+"  "+s.Title, w, styleModalDim)...)
	lines = append(lines, dlgLine{"Save as a .tar.gz at this path:", styleModalDim, false})
	lines = append(lines, wrapRows("> ", a.input+"_", w, styleModal)...)

	lines = append(lines,
		dlgLine{"", styleModal, false},
		dlgLine{"[Enter] Save    [Tab] Complete folder    [Esc] Cancel", styleModalDim, false},
	)
	if !drawDialog(scr, w, h, lines, styleBorderAccent, 58) {
		put(scr, 0, h-1, w, styleCyan, "backup to: "+tailWidth(a.input, w-13)+"_")
	}
}

// drawImport draws the import dialog: the backup to restore, and any error.
func (a *app) drawImport(scr tcell.Screen, w, h int) {
	lines := []dlgLine{
		{"Import session backup", styleModalAccent, false},
		{"", styleModal, false},
		{"Path of the backup (.tar.gz) to restore:", styleModalDim, false},
	}

	lines = append(lines, wrapRows("> ", a.input+"_", w, styleModal)...)
	if a.importErr != "" {
		lines = append(lines, wrapRows("", a.importErr, w, styleModalWarn)...)
	}

	lines = append(lines,
		dlgLine{"", styleModal, false},
		dlgLine{"[Enter] Import    [Tab] Complete    [Esc] Cancel", styleModalDim, false},
	)
	if !drawDialog(scr, w, h, lines, styleBorderAccent, 58) {
		put(scr, 0, h-1, w, styleCyan, "import: "+tailWidth(a.input, w-10)+"_")
	}
}
