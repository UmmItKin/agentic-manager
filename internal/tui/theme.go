package tui

import (
	"github.com/UmmItKin/agentic-manager/internal/sessions"
	"github.com/gdamore/tcell/v2"
)

var (
	colBg      = tcell.ColorDefault
	colFg      = tcell.NewHexColor(0xc0caf5)
	colComment = tcell.NewHexColor(0x565f89)
	colBlue    = tcell.NewHexColor(0x7aa2f7)
	colCyan    = tcell.NewHexColor(0x7dcfff)
	colGreen   = tcell.NewHexColor(0x9ece6a)
	colYellow  = tcell.NewHexColor(0xe0af68)
	colPurple  = tcell.NewHexColor(0xbb9af7)
	colAccent  = tcell.NewHexColor(0xd97757)
	colRed     = tcell.NewHexColor(0xf7768e)
	colSelBg   = tcell.NewHexColor(0x292e42)
	colModalBg = tcell.NewHexColor(0x16161e)

	styleNormal = tcell.StyleDefault.Background(colBg).Foreground(colFg)
	styleDim    = styleNormal.Foreground(colComment)
	styleHeader = styleNormal.Foreground(colComment)
	styleTitle  = styleNormal.Foreground(colAccent).Bold(true)
	styleID     = styleNormal.Foreground(colBlue)
	styleDate   = styleNormal.Foreground(colYellow)
	styleYellow = styleNormal.Foreground(colYellow)
	styleSize   = styleNormal.Foreground(colGreen)
	stylePath   = styleNormal.Foreground(colPurple)
	styleCyan   = styleNormal.Foreground(colCyan)
	styleRed    = styleNormal.Foreground(colRed).Bold(true)
	styleUser   = styleNormal.Foreground(colCyan).Bold(true)
	styleClaude = styleNormal.Foreground(colAccent).Bold(true)

	styleBackdrop = tcell.StyleDefault.Background(tcell.ColorDefault).Foreground(tcell.NewHexColor(0x343850))

	styleModalBg    = tcell.StyleDefault.Background(colModalBg)
	styleModal      = styleModalBg.Foreground(colFg)
	styleModalTitle = styleModalBg.Foreground(colRed).Bold(true)
	styleModalDim   = styleModalBg.Foreground(colComment)
	styleModalSel   = tcell.StyleDefault.Background(colSelBg).Foreground(colFg)
	styleBorder     = styleModalBg.Foreground(colRed)
)

func harnessColor(h sessions.Harness) tcell.Color {
	return [...]tcell.Color{
		sessions.Claude:   colAccent,
		sessions.Codex:    tcell.NewHexColor(0x10a37f),
		sessions.OpenCode: colYellow,
		sessions.Agy:      tcell.NewHexColor(0x4d9bff),
	}[h]
}

func harnessStyle(h sessions.Harness) tcell.Style {
	return styleNormal.Foreground(harnessColor(h)).Bold(true)
}

var (
	styleModalAccent  = styleModalBg.Foreground(colAccent).Bold(true)
	styleBorderAccent = styleModalBg.Foreground(colAccent)
	styleModalWarn    = styleModalBg.Foreground(colYellow)
)
