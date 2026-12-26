package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/UmmItKin/agentic-manager/internal/sessions"

	"github.com/gdamore/tcell/v2"
)

func TestConfirmDimsBackdrop(t *testing.T) {
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	defer scr.Fini()

	scr.SetSize(100, 30)

	for _, prefix := range []string{"", "a"} {
		s := sessions.Session{UUID: "12345678", CWD: "/work", Path: "/p", Title: prefix + strings.Repeat("中", 40)}

		a := &app{mode: modeConfirm, pending: &s}
		for range 26 {
			a.view = append(a.view, s)
		}

		a.draw(scr)

		if str, st, _ := scr.Get(0, 2); str != "❯" || st != styleBackdrop {
			t.Fatalf("backdrop cell = %q, dimmed = %v", str, st == styleBackdrop)
		}

		borders := 0

		for y := range 30 {
			for x := range 100 {
				if str, st, _ := scr.Get(x, y); str == "│" && st == styleBorder {
					borders++

					if _, _, cw := scr.Get(x-1, y); cw == 2 {
						t.Fatalf("wide rune covers border at %d,%d", x, y)
					}
				}
			}
		}

		if borders == 0 {
			t.Fatal("dialog border missing")
		}

		a.mode = modeNormal
		a.draw(scr)

		if _, st, _ := scr.Get(0, 2); st == styleBackdrop {
			t.Fatal("backdrop still dimmed after closing the dialog")
		}
	}
}

func TestShortDeletePromptDeletesOnlyOnY(t *testing.T) {
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	defer scr.Fini()

	scr.SetSize(60, 12)

	p := filepath.Join(t.TempDir(), "s.jsonl")
	mustWrite(t, p, []byte("{}\n"))

	s := sessions.Session{UUID: "12345678", Path: p, Title: "t"}
	a := &app{full: []sessions.Session{s}, view: []sessions.Session{s}}

	press := func(key tcell.Key, r rune) bool {
		a.askDelete()
		a.draw(scr)
		a.confirmKey(tcell.NewEventKey(key, r, tcell.ModNone))

		_, err := os.Stat(p)

		return err == nil
	}

	if !press(tcell.KeyEnter, 0) || a.status != statusCancelled {
		t.Fatalf("enter deleted the session, status = %q", a.status)
	}

	if press(tcell.KeyRune, 'y') {
		t.Fatalf("y kept the session, status = %q", a.status)
	}
}

func TestRenameDialogDraws(t *testing.T) {
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	defer scr.Fini()

	scr.SetSize(100, 30)

	s := sessions.Session{UUID: "12345678", CWD: "/work", Path: "/p", Title: "old"}
	a := &app{mode: modeRename, pending: &s, input: "新名 draft", view: []sessions.Session{s}}
	a.draw(scr)

	var screen strings.Builder

	for y := range 30 {
		for x := 0; x < 100; x++ {
			str, _, cw := scr.Get(x, y)
			screen.WriteString(str)

			if cw == 2 {
				x++
			}
		}

		screen.WriteByte('\n')
	}

	for _, want := range []string{"Rename session", "> 新名 draft_", "[Enter] Save"} {
		if !strings.Contains(screen.String(), want) {
			t.Fatalf("dialog is missing %q:\n%s", want, screen.String())
		}
	}
}

func TestMoveDialogDraws(t *testing.T) {
	dir := t.TempDir()
	old := sessions.ProjectsDir

	sessions.ProjectsDir = dir
	defer func() { sessions.ProjectsDir = old }()

	key := sessions.ProjectKey(workProj)
	mustMkdir(t, filepath.Join(dir, key))
	mustWrite(t, filepath.Join(dir, key, "a.jsonl"),
		[]byte(`{"type":"user","cwd":"/work/proj","message":{"content":"x"}}`+"\n"))

	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	defer scr.Fini()

	scr.SetSize(100, 30)

	s := sessions.Session{UUID: "12345678", Project: key, CWD: workProj, Path: "/p", Title: "t"}
	a := &app{mode: modeMove, pending: &s, moveFrom: workProj, input: "/work/elsewhere", full: []sessions.Session{s}, view: []sessions.Session{s}}
	a.draw(scr)

	var screen strings.Builder

	for y := range 30 {
		for x := 0; x < 100; x++ {
			str, _, cw := scr.Get(x, y)
			screen.WriteString(str)

			if cw == 2 {
				x++
			}
		}

		screen.WriteByte('\n')
	}

	for _, want := range []string{"Move project", "1 sessions", "from  /work/proj", "to    > /work/elsewhere_", "-> -work-elsewhere", "[Enter] Move"} {
		if !strings.Contains(screen.String(), want) {
			t.Fatalf("dialog is missing %q:\n%s", want, screen.String())
		}
	}
}
