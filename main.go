// Command agentic-manager is a terminal UI to browse, preview, rename, move,
// back up and delete the sessions of Claude Code, Codex, OpenCode and
// Antigravity.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/gdamore/tcell/v2"
)

// main reads the flags, opens the screen and runs the UI.
func main() {
	var projectFilter string
	flag.StringVar(&projectFilter, "p", "", "only project folders whose name contains this text")
	flag.StringVar(&projectFilter, "project", "", "alias of -p")
	flag.Parse()

	a := &app{project: projectFilter}
	a.reload()

	if len(a.full) == 0 {
		fmt.Fprintf(os.Stderr, "no sessions under %s\n", projectsDir)
		os.Exit(1)
	}

	scr, err := tcell.NewScreen()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if err := scr.Init(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer scr.Fini()

	scr.SetStyle(tcell.StyleDefault.Background(colBg).Foreground(colFg))
	a.run(scr)
}
