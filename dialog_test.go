package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestConfirmDimsBackdrop(t *testing.T) {
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	defer scr.Fini()
	scr.SetSize(100, 30)

	// Shift the wide title by one column so both alignments hit the border.
	for _, prefix := range []string{"", "a"} {
		s := session{uuid: "12345678", cwd: "/work", path: "/p", title: prefix + strings.Repeat("中", 40)}
		a := &app{mode: modeConfirm, pending: &s}
		for i := 0; i < 26; i++ {
			a.view = append(a.view, s)
		}
		a.draw(scr)

		if str, st, _ := scr.Get(0, 2); str != "❯" || st != styleBackdrop {
			t.Fatalf("backdrop cell = %q, dimmed = %v", str, st == styleBackdrop)
		}
		borders := 0
		for y := 0; y < 30; y++ {
			for x := 0; x < 100; x++ {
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

func TestRenameDialogDraws(t *testing.T) {
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	defer scr.Fini()
	scr.SetSize(100, 30)

	s := session{uuid: "12345678", cwd: "/work", path: "/p", title: "old"}
	a := &app{mode: modeRename, pending: &s, input: "新名 draft", view: []session{s}}
	a.draw(scr)

	var screen strings.Builder
	for y := 0; y < 30; y++ {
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
	old := projectsDir
	projectsDir = dir
	defer func() { projectsDir = old }()
	key := projectKey("/work/proj")
	os.MkdirAll(filepath.Join(dir, key), 0o755)
	os.WriteFile(filepath.Join(dir, key, "a.jsonl"),
		[]byte(`{"type":"user","cwd":"/work/proj","message":{"content":"x"}}`+"\n"), 0o600)

	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	defer scr.Fini()
	scr.SetSize(100, 30)

	s := session{uuid: "12345678", project: key, cwd: "/work/proj", path: "/p", title: "t"}
	a := &app{mode: modeMove, pending: &s, moveFrom: "/work/proj", input: "/work/elsewhere", full: []session{s}, view: []session{s}}
	a.draw(scr)

	var screen strings.Builder
	for y := 0; y < 30; y++ {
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
