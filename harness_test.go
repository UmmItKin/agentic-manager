package main

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

func TestMissingToolsContributeNothing(t *testing.T) {
	pointTools(t)

	if n := len(scanCodex()) + len(scanOpenCode()) + len(scanAgy()); n != 0 {
		t.Fatalf("found %d sessions with no tools installed", n)
	}
}

func TestSameUUIDInOneFileIsTheSameSession(t *testing.T) {
	// Every opencode session shares one database path, so only the id tells
	// them apart when the TUI updates its list.
	a := session{harness: hOpenCode, path: openCodeDB, uuid: "ses_1", title: "a"}
	b := session{harness: hOpenCode, path: openCodeDB, uuid: "ses_2", title: "b"}
	app := &app{full: []session{a, b}}
	app.applyFilter()
	app.setTitle(a, "renamed")

	if app.full[0].title != "renamed" || app.full[1].title != "b" {
		t.Fatalf("titles = %q, %q", app.full[0].title, app.full[1].title)
	}

	if sameSession(a, session{harness: hClaude, path: openCodeDB, uuid: "ses_1"}) {
		t.Fatal("a Claude session matched an opencode session")
	}
}

func TestOtherToolsRefuseClaudeOnlyKeys(t *testing.T) {
	pointTools(t)

	codex := session{harness: hCodex, path: "/nowhere/x.jsonl", uuid: "x", title: "t"}

	app := &app{full: []session{codex}, view: []session{codex}}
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

func TestCodexAndOpenCodeNeverBlockRename(t *testing.T) {
	// Both are background services that read their records on every lookup,
	// so a running process must not stop a rename. Claude and agy do stop it.
	if err := canRename(session{harness: hCodex, uuid: "x"}); err != nil {
		t.Fatalf("codex refused: %v", err)
	}

	if err := canRename(session{harness: hOpenCode, uuid: "x"}); err != nil {
		t.Fatalf("opencode refused: %v", err)
	}
}

func TestListShowsEveryToolWithItsName(t *testing.T) {
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	defer scr.Fini()

	scr.SetSize(120, 20)

	list := []session{
		{harness: hClaude, uuid: "11111111", project: "p", cwd: "/w/a", title: "claude one", mtime: time.Now()},
		{harness: hCodex, uuid: "22222222", cwd: "/w/b", title: "codex one", mtime: time.Now()},
		{harness: hOpenCode, uuid: "ses_33333333", cwd: "/w/c", title: "opencode one", mtime: time.Now()},
		{harness: hAgy, uuid: "44444444", cwd: "/w/d", title: "agy one", mtime: time.Now()},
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
