package tui

import (
	"strings"
	"testing"

	"github.com/mattn/go-runewidth"
)

func TestClip(t *testing.T) {
	if got := clip("abcdef", 4); got != "abcd" {
		t.Fatalf("clip ascii = %q", got)
	}

	if got := clip("中文ab", 5); got != "中文a" {
		t.Fatalf("clip cjk = %q", got)
	}

	if got := clip("abc", 10); got != "abc" {
		t.Fatalf("clip short = %q", got)
	}
}

func TestTailWidth(t *testing.T) {
	if got := tailWidth("abcdef", 4); got != "cdef" {
		t.Fatalf("tailWidth = %q", got)
	}

	if got := tailWidth("中文ab", 5); got != "文ab" {
		t.Fatalf("tailWidth cjk = %q", got)
	}
}

func TestWrapRowsFollowTheScreenAndKeepEveryRune(t *testing.T) {
	path := "~/Downloads/agentic-manager-bak/claude-6b7f6bc7-20261220.tar.gz_"
	for _, w := range []int{30, 60, 100, 200} {
		rows := wrapRows("> ", path, w, styleModal)

		var joined strings.Builder

		for _, r := range rows {
			if got := runewidth.StringWidth(r.text); got > dlgTextWidth(w) {
				t.Fatalf("w=%d row %q is %d wide, max %d", w, r.text, got, dlgTextWidth(w))
			}

			joined.WriteString(strings.TrimPrefix(r.text, "  "))
		}

		if strings.TrimPrefix(joined.String(), "> ") != path {
			// continuation rows carry a 2 space indent that TrimPrefix above removes per row
			t.Fatalf("w=%d lost text: %q", w, joined.String())
		}
	}

	if n := len(wrapRows("> ", path, 200, styleModal)); n != 1 {
		t.Fatalf("a wide screen should not wrap a %d char path, got %d rows", len(path), n)
	}

	if n := len(wrapRows("> ", path, 40, styleModal)); n < 2 {
		t.Fatalf("a narrow screen should wrap, got %d rows", n)
	}

	if got := wrapWidth("中文中文", 4); len(got) != 2 || got[0] != "中文" {
		t.Fatalf("wide runes: %q", got)
	}
}

func TestTailCutsAtFolder(t *testing.T) {
	for in, want := range map[string]string{
		"acme/agentic-manager":               "acme/agentic-manager",
		"~/Git/acme-corp/toolbox-project":    "…/acme-corp/toolbox-project",
		"~/Git/Organizations/billing-portal": "…/billing-portal",
		"averyveryverylongsinglefoldername1": "…ryverylongsinglefoldername1",
	} {
		if got := tail(in, 28); got != want || len([]rune(got)) > 28 {
			t.Errorf("tail(%q) = %q, want %q", in, got, want)
		}
	}
}
