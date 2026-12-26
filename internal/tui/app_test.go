package tui

import (
	"path/filepath"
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

func pointTools(t *testing.T) {
	t.Helper()

	codex, openCode := sessions.CodexHome, sessions.OpenCodeDB
	sessions.CodexHome = t.TempDir()
	sessions.OpenCodeDB = filepath.Join(t.TempDir(), "opencode.db")

	t.Cleanup(func() { sessions.CodexHome, sessions.OpenCodeDB = codex, openCode })
}

func TestCodexAndOpenCodeOpenPreviewAndDeleteButNotArchiveOrMove(t *testing.T) {
	pointTools(t)

	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	defer scr.Fini()

	for _, h := range []sessions.Harness{sessions.Codex, sessions.OpenCode} {
		s := sessions.Session{Harness: h, Path: "/nowhere/x.jsonl", UUID: "x", Title: "t"}
		app := &app{full: []sessions.Session{s}, view: []sessions.Session{s}}

		for r, want := range map[rune]mode{'d': modeConfirm, 'a': modeNormal, 'm': modeNormal} {
			app.mode = modeNormal
			app.normalKey(scr, tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))

			if app.mode != want {
				t.Fatalf("%s key %q: mode=%v status=%q", h, r, app.mode, app.status)
			}

			if want == modeNormal && app.status != "archive and move work on claude sessions only" {
				t.Fatalf("%s key %q: status=%q", h, r, app.status)
			}
		}

		app.mode = modeNormal
		app.normalKey(scr, tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone))

		if app.mode != modePreview {
			t.Fatalf("%s: enter did not open the preview, status=%q", h, app.status)
		}

		if len(app.full) != 1 {
			t.Fatal("a refused action removed the session from the list")
		}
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
