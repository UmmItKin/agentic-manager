package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/UmmItKin/agentic-manager/internal/tui"
)

func main() {
	var projectFilter string
	flag.StringVar(&projectFilter, "p", "", "only project folders whose name contains this text")
	flag.StringVar(&projectFilter, "project", "", "alias of -p")
	flag.Parse()

	if err := tui.Run(projectFilter); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
