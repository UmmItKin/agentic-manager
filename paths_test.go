package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPrettyPath(t *testing.T) {
	if got := prettyPath("/tmp/x"); got != "/tmp/x" {
		t.Fatalf("non-home path = %q", got)
	}
	if home := homeDir(); home != "" {
		if got := prettyPath(home + "/Git/x"); got != "~/Git/x" {
			t.Fatalf("home path = %q", got)
		}
	}
}

func TestProjectKey(t *testing.T) {
	for in, want := range map[string]string{
		"/home/user/Git/site.dev":                    "-home-user-Git-site-dev",
		"/home/user/Git/course/Software Engineering": "-home-user-Git-course-Software-Engineering",
		"/tmp": "-tmp",
	} {
		if got := projectKey(in); got != want {
			t.Fatalf("projectKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCompleteDir(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"alpha", "alpine", "beta", ".hidden"} {
		os.MkdirAll(filepath.Join(root, d), 0o755)
	}
	os.WriteFile(filepath.Join(root, "afile"), nil, 0o600)
	t.Setenv("HOME", root)

	for _, c := range []struct {
		in, want string
		n        int
	}{
		{root + "/be", root + "/beta/", 0},     // one match is finished with "/"
		{root + "/al", root + "/alp", 2},       // several extend to the common prefix
		{root + "/a", root + "/alp", 2},        // afile is a file, so not a candidate
		{root + "/alpha", root + "/alpha/", 0}, // exact name
		{root + "/zz", root + "/zz", 0},        // no match
		{root + "/", root + "/", 3},            // nothing in common, hidden folders skipped
		{root + "/.h", root + "/.hidden/", 0},  // hidden only when asked for
		{"~/be", "~/beta/", 0},                 // ~ stays as typed
		{"~", "~/", 0},
		{"relative", "relative", 0},
	} {
		got, cands := completeDir(c.in)
		if got != c.want || len(cands) != c.n {
			t.Fatalf("completeDir(%q) = %q, %v; want %q, %d candidates", c.in, got, cands, c.want, c.n)
		}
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
