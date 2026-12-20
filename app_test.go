package main

import (
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestTabCyclesTool(t *testing.T) {
	a := &app{full: []session{{harness: hClaude, uuid: "c"}, {harness: hAgy, uuid: "a"}}}
	a.applyFilter()

	tab := tcell.NewEventKey(tcell.KeyTab, 0, 0)
	a.normalKey(nil, tab)

	if len(a.view) != 1 || a.view[0].uuid != "c" {
		t.Fatalf("first Tab should show claude only, got %v", a.view)
	}
	// codex and opencode have no sessions, so Tab skips them.
	a.normalKey(nil, tab)

	if a.tool != int(hAgy)+1 || len(a.view) != 1 || a.view[0].uuid != "a" {
		t.Fatalf("second Tab should skip empty tools and show agy, tool=%d view=%v", a.tool, a.view)
	}

	a.normalKey(nil, tab)

	if a.tool != 0 || len(a.view) != 2 {
		t.Fatalf("Tab after the last tool should show all, tool=%d rows=%d", a.tool, len(a.view))
	}
}
