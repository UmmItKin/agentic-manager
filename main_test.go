package main

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"
)

func TestHumanSize(t *testing.T) {
	if got := humanSize(0); got != "0K" {
		t.Fatalf("humanSize(0) = %q", got)
	}
	if got := humanSize(1 << 20); got != "1.0M" {
		t.Fatalf("humanSize(1MiB) = %q", got)
	}
}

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

func TestReadMeta(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "s.jsonl")

	os.WriteFile(p, []byte(`{"type":"user","cwd":"/work/proj","message":{"content":"hello world"}}`+"\n"), 0o644)
	if title, cwd := readMeta(p); title != "hello world" || cwd != "/work/proj" {
		t.Fatalf("string content = %q, %q", title, cwd)
	}

	os.WriteFile(p, []byte(`{"type":"user","message":{"content":[{"type":"text","text":"from block"}]}}`+"\n"), 0o644)
	if title, cwd := readMeta(p); title != "from block" || cwd != "" {
		t.Fatalf("block content = %q, %q", title, cwd)
	}

	os.WriteFile(p, []byte(`{"type":"summary","summary":"a summary"}`+"\n"+
		`{"type":"user","cwd":"/work/proj","message":{"content":"later"}}`+"\n"), 0o644)
	if title, cwd := readMeta(p); title != "a summary" || cwd != "/work/proj" {
		t.Fatalf("summary = %q, %q", title, cwd)
	}

	if title, cwd := readMeta(filepath.Join(dir, "missing.jsonl")); title != "(no title)" || cwd != "" {
		t.Fatalf("missing = %q, %q", title, cwd)
	}
}

func TestTitlePriority(t *testing.T) {
	p := filepath.Join(t.TempDir(), "s.jsonl")
	user := `{"type":"user","cwd":"/w","message":{"content":"prompt"}}` + "\n"
	filler := strings.Repeat("{}\n", 400)
	custom := `{"type":"custom-title","customTitle":"mine"}` + "\n"
	ai := `{"type":"ai-title","aiTitle":"auto"}` + "\n"
	for body, want := range map[string]string{
		user + filler + ai:          "auto",
		user + filler + custom + ai: "mine",
		user + filler + ai + custom: "mine",
	} {
		os.WriteFile(p, []byte(body), 0o600)
		if got, cwd := readMeta(p); got != want || cwd != "/w" {
			t.Fatalf("readMeta = %q, %q; want %q", got, cwd, want)
		}
	}
}

func TestReadConversation(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "s.jsonl")
	os.WriteFile(p, []byte(
		`{"type":"user","message":{"content":"hi"}}`+"\n"+
			`{"type":"assistant","message":{"content":[{"type":"text","text":"hello"}]}}`+"\n"+
			`{"type":"user","message":{"content":[{"type":"tool_result","content":"x"}]}}`+"\n"+
			`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"x"}]}}`+"\n"), 0o644)
	msgs := readConversation(p, 10)
	if len(msgs) != 2 || msgs[0].role != "you" || msgs[0].text != "hi" ||
		msgs[1].role != "claude" || msgs[1].text != "hello" {
		t.Fatalf("messages = %+v", msgs)
	}
}

func TestWrap(t *testing.T) {
	lines := wrap("中文ab", 5)
	if len(lines) != 2 || lines[0] != "中文a" || lines[1] != "b" {
		t.Fatalf("wrap = %q", lines)
	}
}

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

func TestArchiveSession(t *testing.T) {
	dir := t.TempDir()
	old := archiveDir
	archiveDir = filepath.Join(dir, "archive")
	defer func() { archiveDir = old }()

	src := filepath.Join(dir, "proj", "s.jsonl")
	side := filepath.Join(dir, "proj", "s")
	if err := os.MkdirAll(side, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(side, "custom-title.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := session{project: "proj", path: src, uuid: "s"}
	dest, err := archiveSession(s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("archived file missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(archiveDir, "proj", "s", "custom-title.json")); err != nil {
		t.Fatalf("archived folder missing: %v", err)
	}
	for _, p := range []string{src, side} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s still exists", p)
		}
	}
}

func TestDeleteSessionRemovesFolder(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "s.jsonl")
	side := filepath.Join(dir, "s")
	os.MkdirAll(filepath.Join(side, "tool-results"), 0o755)
	os.WriteFile(src, []byte("{}\n"), 0o644)
	other := filepath.Join(dir, "other")
	os.MkdirAll(other, 0o755)

	s := session{path: src, uuid: "s"}
	a := &app{full: []session{s}}
	a.applyFilter()
	a.deleteSession(s)
	for _, p := range []string{src, side} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s still exists", p)
		}
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal("delete removed an unrelated folder")
	}
	// A uuid that does not match the file name never touches a folder.
	os.WriteFile(src, []byte("{}\n"), 0o644)
	if sidecarDir(session{path: src, uuid: "other"}) != "" {
		t.Fatal("sidecarDir accepted a mismatched uuid")
	}
}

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

func TestRenameSession(t *testing.T) {
	dir := t.TempDir()
	old := sessionsDir
	sessionsDir = filepath.Join(dir, "live")
	defer func() { sessionsDir = old }()
	if err := os.MkdirAll(sessionsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "proj", "abc.jsonl")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	// No trailing newline: the new records must not glue onto this line.
	os.WriteFile(p, []byte(`{"type":"user","cwd":"/w","message":{"content":"prompt"}}`), 0o600)
	before, _ := os.Stat(p)
	s := session{project: "proj", path: p, uuid: "abc"}

	want := `New 中文 "name" <x>`
	if err := renameSession(s, "  New  中文 \"name\" <x> "); err != nil {
		t.Fatal(err)
	}
	if title, cwd := readMeta(p); title != want || cwd != "/w" {
		t.Fatalf("readMeta = %q, %q", title, cwd)
	}
	raw, _ := os.ReadFile(p)
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d lines: %s", len(lines), raw)
	}
	for i, typ := range []string{"custom-title", "agent-name"} {
		var rec map[string]string
		if err := json.Unmarshal([]byte(lines[i+1]), &rec); err != nil {
			t.Fatalf("line %d is not JSON: %v", i+1, err)
		}
		if rec["type"] != typ || rec["sessionId"] != "abc" || (rec["customTitle"]+rec["agentName"]) != want {
			t.Fatalf("record %d = %v", i, rec)
		}
	}
	side := titlePath(p)
	if st, err := os.Stat(side); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("sidecar: %v %v", st, err)
	}
	var tf titleFile
	b, _ := os.ReadFile(side)
	if json.Unmarshal(b, &tf) != nil || tf.CustomTitle != want || tf.By != "user" || tf.At == "" {
		t.Fatalf("sidecar content = %s", b)
	}
	if after, _ := os.Stat(p); !after.ModTime().Equal(before.ModTime()) {
		t.Fatal("rename changed the modification time")
	}

	// Sidecar alone is enough when the transcript carries no custom title.
	os.WriteFile(p, []byte(`{"type":"user","message":{"content":"prompt"}}`+"\n"), 0o600)
	if title, _ := readMeta(p); title != want {
		t.Fatalf("sidecar title = %q", title)
	}

	// A live session is refused and left untouched.
	live := fmt.Sprintf(`{"pid":%d,"sessionId":"abc"}`, os.Getpid())
	os.WriteFile(filepath.Join(sessionsDir, "1.json"), []byte(live), 0o600)
	size, _ := os.Stat(p)
	if err := renameSession(s, "other"); !errors.Is(err, errRunning) {
		t.Fatalf("running session: err = %v", err)
	}
	if now, _ := os.Stat(p); now.Size() != size.Size() {
		t.Fatal("running session was modified")
	}
	if err := renameSession(session{path: p, uuid: "zzz"}, "ok"); err != nil {
		t.Fatalf("other session blocked: %v", err)
	}
	if err := renameSession(s, "   "); err == nil {
		t.Fatal("empty title accepted")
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

func TestMoveProject(t *testing.T) {
	dir := t.TempDir()
	oldProjects, oldLive := projectsDir, sessionsDir
	projectsDir, sessionsDir = filepath.Join(dir, "projects"), filepath.Join(dir, "live")
	defer func() { projectsDir, sessionsDir = oldProjects, oldLive }()
	os.MkdirAll(sessionsDir, 0o755)

	const oldPath, newPath = "/old/proj", "/new/place"
	key := projectKey(oldPath)
	src := filepath.Join(projectsDir, key)
	os.MkdirAll(filepath.Join(src, "abc", "tool-results"), 0o755)
	os.MkdirAll(filepath.Join(src, "memory"), 0o755)
	os.WriteFile(filepath.Join(src, "memory", "m.md"), []byte("mem"), 0o600)
	os.WriteFile(filepath.Join(src, "abc", "custom-title.json"), []byte(`{"customTitle":"t"}`), 0o600)
	body := `{"type":"user","cwd":"/old/proj","message":{"content":"a"}}` + "\n" +
		`{"type":"user","cwd":"/old/proj/sub dir","message":{"content":"b"}}` + "\n" +
		`{"type":"user","cwd":"/old/proj2","message":{"content":"c"}}` + "\n" +
		`{"type":"user","cwd":"/old/projX/old/proj","message":{"content":"d \"cwd\":\"/old/proj\""}}` + "\n"
	tr := filepath.Join(src, "abc.jsonl")
	os.WriteFile(tr, []byte(body), 0o640)
	subDir := filepath.Join(src, "abc", "subagents")
	os.MkdirAll(subDir, 0o755)
	os.WriteFile(filepath.Join(subDir, "agent-1.jsonl"), []byte(`{"cwd":"/old/proj/sub dir","isSidechain":true}`+"\n"), 0o600)
	mt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	os.Chtimes(tr, mt, mt)

	// A live session in the project blocks the move and leaves it untouched.
	live := fmt.Sprintf(`{"pid":%d,"sessionId":"abc","cwd":"/old/proj"}`, os.Getpid())
	os.WriteFile(filepath.Join(sessionsDir, "1.json"), []byte(live), 0o600)
	if _, _, err := moveProject(key, newPath); !errors.Is(err, errProjectRunning) {
		t.Fatalf("running project: err = %v", err)
	}
	if _, err := os.Stat(tr); err != nil {
		t.Fatal("running project was moved")
	}
	os.Remove(filepath.Join(sessionsDir, "1.json"))

	if _, _, err := moveProject(key, oldPath); err == nil {
		t.Fatal("moving onto the same path was accepted")
	}
	newKey, n, err := moveProject(key, newPath)
	if err != nil || n != 2 || newKey != projectKey(newPath) {
		t.Fatalf("moveProject = %q, %d, %v", newKey, n, err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatal("old project folder still exists")
	}
	dst := filepath.Join(projectsDir, newKey)
	for _, f := range []string{"memory/m.md", "abc/custom-title.json", "abc/tool-results"} {
		if _, err := os.Stat(filepath.Join(dst, f)); err != nil {
			t.Fatalf("%s did not move: %v", f, err)
		}
	}
	got, _ := os.ReadFile(filepath.Join(dst, "abc.jsonl"))
	want := strings.NewReplacer(
		`"cwd":"/old/proj"`, `"cwd":"/new/place"`,
		`"cwd":"/old/proj/sub dir"`, `"cwd":"/new/place/sub dir"`,
	).Replace(body)
	if string(got) != want {
		t.Fatalf("transcript:\n%s\nwant:\n%s", got, want)
	}
	if st, _ := os.Stat(filepath.Join(dst, "abc.jsonl")); !st.ModTime().Equal(mt) || st.Mode().Perm() != 0o640 {
		t.Fatalf("mtime/mode not kept: %v %v", st.ModTime(), st.Mode())
	}
	if sub, _ := os.ReadFile(filepath.Join(dst, "abc", "subagents", "agent-1.jsonl")); string(sub) != `{"cwd":"/new/place/sub dir","isSidechain":true}`+"\n" {
		t.Fatalf("subagent transcript: %s", sub)
	}
	if p := projectPath(newKey); p != newPath {
		t.Fatalf("projectPath = %q", p)
	}

	// An existing project for the target path is never merged into.
	os.MkdirAll(filepath.Join(projectsDir, projectKey("/third")), 0o755)
	if _, _, err := moveProject(newKey, "/third"); err == nil {
		t.Fatal("moved onto an existing project")
	}
}

func TestResumeDir(t *testing.T) {
	dir := t.TempDir()
	old := projectsDir
	projectsDir = dir
	defer func() { projectsDir = old }()

	key := projectKey("/work/proj")
	if got := resumeDir(session{project: key, cwd: "/work/proj"}); got != "/work/proj" {
		t.Fatalf("matching cwd: %q", got)
	}
	// A transcript that started in a subfolder falls back to the project's own path.
	os.MkdirAll(filepath.Join(dir, key), 0o755)
	os.WriteFile(filepath.Join(dir, key, "a.jsonl"),
		[]byte(`{"type":"user","cwd":"/work/proj","message":{"content":"x"}}`+"\n"), 0o600)
	if got := resumeDir(session{project: key, cwd: "/work/proj/sub"}); got != "/work/proj" {
		t.Fatalf("fallback: %q", got)
	}
	if got := resumeDir(session{project: "-none"}); got != "" {
		t.Fatalf("unknown project: %q", got)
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

func TestBackupWritesSessionAndSidecarRelativeToHome(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "projects", "p", "s1.jsonl")
	os.MkdirAll(filepath.Join(dir, "projects", "p", "s1", "tool-results"), 0o755)
	os.WriteFile(src, []byte("{}\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "projects", "p", "s1", "tool-results", "r.txt"), []byte("out"), 0o644)
	os.WriteFile(filepath.Join(dir, "projects", "p", "other.jsonl"), []byte("x"), 0o644)
	s := session{path: src, uuid: "s1"}

	dest := filepath.Join(dir, "out", "nested", "b") // no suffix: ".tar.gz" is added
	got, n, err := backupSession(s, dest)
	if err != nil || n != 2 || !strings.HasSuffix(got, "b.tar.gz") {
		t.Fatalf("got %q, %d files, %v", got, n, err)
	}
	f, _ := os.Open(got)
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err != nil {
			break
		}
		names = append(names, h.Name)
	}
	if len(names) != 2 || strings.Contains(strings.Join(names, " "), "other") {
		t.Fatalf("want only s1.jsonl and its folder, got %v", names)
	}
	if _, _, err := backupSession(s, got); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("a second backup to the same file must refuse, got %v", err)
	}
	if _, _, err := backupSession(session{harness: hOpenCode}, dest+"2"); err == nil {
		t.Fatal("opencode has no files to back up")
	}
}

func writeTestTar(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, _ := os.Create(path)
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg, ModTime: time.Unix(1_700_000_000, 0)})
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	f.Close()
}

func TestImportRestoresRefusesOverwriteAndEscapes(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "projects", "p", "s1.jsonl")
	os.MkdirAll(filepath.Join(dir, "projects", "p", "s1"), 0o755)
	os.WriteFile(src, []byte("{}\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "projects", "p", "s1", "custom-title.json"), []byte("t"), 0o644)
	arc, _, err := backupSession(session{path: src, uuid: "s1"}, filepath.Join(dir, "b"))
	if err != nil {
		t.Fatal(err)
	}

	// Round trip into an empty folder: the files come back with their content and time.
	out := filepath.Join(dir, "restore")
	n, _, err := importArchive(arc, out)
	if err != nil || n != 2 {
		t.Fatalf("import: %d files, %v", n, err)
	}
	var got string
	filepath.WalkDir(out, func(p string, d os.DirEntry, _ error) error {
		if !d.IsDir() && strings.HasSuffix(p, "s1.jsonl") {
			b, _ := os.ReadFile(p)
			got = string(b)
		}
		return nil
	})
	if got != "{}\n" {
		t.Fatalf("restored transcript = %q", got)
	}

	// A second import into the same folder would overwrite, so it changes nothing.
	if _, _, err := importArchive(arc, out); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("overwrite must be refused, got %v", err)
	}

	// An entry that climbs out of the destination is refused before anything is written.
	evil := filepath.Join(dir, "evil.tar.gz")
	writeTestTar(t, evil, map[string]string{"ok.txt": "a", "../escape.txt": "b"})
	dest := filepath.Join(dir, "safe")
	if _, _, err := importArchive(evil, dest); err == nil || !strings.Contains(err.Error(), "unsafe") {
		t.Fatalf("path escape must be refused, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "ok.txt")); err == nil {
		t.Fatal("a refused import still wrote a file")
	}
	if _, err := os.Stat(filepath.Join(dir, "escape.txt")); err == nil {
		t.Fatal("an entry escaped the destination")
	}

	os.WriteFile(filepath.Join(dir, "plain.txt"), []byte("x"), 0o644)
	if _, _, err := importArchive(filepath.Join(dir, "plain.txt"), dest); err == nil {
		t.Fatal("a file that is not a .tar.gz must be refused")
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
