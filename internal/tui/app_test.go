package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/UmmItKin/agentic-manager/internal/sessions"

	"github.com/gdamore/tcell/v2"
)

func TestTabCyclesTool(t *testing.T) {
	a := &app{full: []sessions.Session{{Harness: sessions.Claude, UUID: "c"}, {Harness: sessions.Agy, UUID: "a"}}}
	a.applyFilter()

	tab := tcell.NewEventKey(tcell.KeyTab, 0, 0)
	a.normalKey(nil, tab)

	if len(a.view) != 1 || a.view[0].UUID != "c" {
		t.Fatalf("first Tab should show claude only, got %v", a.view)
	}
	// codex and opencode have no sessions, so Tab skips them.
	a.normalKey(nil, tab)

	if a.tool != int(sessions.Agy)+1 || len(a.view) != 1 || a.view[0].UUID != "a" {
		t.Fatalf("second Tab should skip empty tools and show agy, tool=%d view=%v", a.tool, a.view)
	}

	a.normalKey(nil, tab)

	if a.tool != 0 || len(a.view) != 2 {
		t.Fatalf("Tab after the last tool should show all, tool=%d rows=%d", a.tool, len(a.view))
	}
}

func TestSameUUIDInOneFileIsTheSameSession(t *testing.T) {
	// Every opencode session shares one database path, so only the id tells
	// them apart when the TUI updates its list.
	a := sessions.Session{Harness: sessions.OpenCode, Path: "/opencode.db", UUID: "ses_1", Title: "a"}
	b := sessions.Session{Harness: sessions.OpenCode, Path: "/opencode.db", UUID: "ses_2", Title: "b"}
	app := &app{full: []sessions.Session{a, b}}
	app.applyFilter()
	app.setTitle(a, "renamed")

	if app.full[0].Title != "renamed" || app.full[1].Title != "b" {
		t.Fatalf("titles = %q, %q", app.full[0].Title, app.full[1].Title)
	}

	if sessions.SameSession(a, sessions.Session{Harness: sessions.Claude, Path: "/opencode.db", UUID: "ses_1"}) {
		t.Fatal("a Claude session matched an opencode session")
	}
}

func TestOtherToolsRefuseClaudeOnlyKeys(t *testing.T) {
	codex := sessions.Session{Harness: sessions.Codex, Path: "/nowhere/x.jsonl", UUID: "x", Title: "t"}

	app := &app{full: []sessions.Session{codex}, view: []sessions.Session{codex}}
	for _, r := range []rune{'d', 'm', 'a', 'r'} {
		app.mode = modeNormal
		app.status = ""
		app.normalKey(nil, tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))

		if app.mode != modeNormal || !strings.Contains(app.status, "only rename (n)") {
			t.Fatalf("key %q: mode=%v status=%q", r, app.mode, app.status)
		}
	}

	if app.full == nil || len(app.full) != 1 {
		t.Fatal("a refused action removed the session from the list")
	}
}

func TestListShowsEveryToolWithItsName(t *testing.T) {
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	defer scr.Fini()

	scr.SetSize(120, 20)

	list := []sessions.Session{
		{Harness: sessions.Claude, UUID: "11111111", Project: "p", CWD: "/w/a", Title: "claude one", MTime: time.Now()},
		{Harness: sessions.Codex, UUID: "22222222", CWD: "/w/b", Title: "codex one", MTime: time.Now()},
		{Harness: sessions.OpenCode, UUID: "ses_33333333", CWD: "/w/c", Title: "opencode one", MTime: time.Now()},
		{Harness: sessions.Agy, UUID: "44444444", CWD: "/w/d", Title: "agy one", MTime: time.Now()},
	}
	a := &app{full: list, view: list}
	a.draw(scr)

	var screen strings.Builder

	for y := range 20 {
		for x := 0; x < 120; x++ {
			str, _, cw := scr.Get(x, y)
			screen.WriteString(str)

			if cw == 2 {
				x++
			}
		}

		screen.WriteByte('\n')
	}

	for _, want := range []string{"claude", "codex", "opencode", "agy", "claude one", "codex one", "opencode one", "agy one"} {
		if !strings.Contains(screen.String(), want) {
			t.Fatalf("list is missing %q:\n%s", want, screen.String())
		}
	}
}
