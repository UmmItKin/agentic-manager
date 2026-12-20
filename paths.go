package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	projectsDir = filepath.Join(homeDir(), ".claude", "projects")
	archiveDir  = filepath.Join(homeDir(), ".claude", "session-archive")
	sessionsDir = filepath.Join(homeDir(), ".claude", "sessions")
)

// homeDir is the user's home folder, or "." when it cannot be found.
func homeDir() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return "."
	}

	return h
}

// tail keeps the end of a long path, marked with a leading "…", and cuts at a
// "/" so no folder name is shown half.
func tail(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}

	t := string(r[len(r)-(n-1):])
	if i := strings.Index(t, "/"); i >= 0 {
		t = t[i:]
	}

	return "…" + t
}

// prettyPath collapses the home directory to "~".
func prettyPath(p string) string {
	home := homeDir()
	if home != "" && strings.HasPrefix(p, home) {
		return "~" + p[len(home):]
	}

	return p
}

// nonAlnum matches every character Claude Code replaces with "-" when it names
// a project folder after a path: anything but an ASCII letter or digit.
var nonAlnum = regexp.MustCompile(`[^A-Za-z0-9]`)

// isPlainName reports whether s is a single path element, so joining it to a
// folder cannot leave that folder. Ids that come from a database are checked
// with it before they become part of a path.
func isPlainName(s string) bool {
	return s != "" && s != "." && s != ".." && filepath.Base(s) == s
}

// projectKey turns a folder path into the name Claude Code gives its project folder.
func projectKey(path string) string { return nonAlnum.ReplaceAllString(path, "-") }

// expandPath turns "~/x" or a relative path into a clean absolute path.
func expandPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "~" || strings.HasPrefix(p, "~/") {
		p = filepath.Join(homeDir(), p[1:])
	}

	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}

	return filepath.Clean(p)
}

// projectPath returns the folder a project was created for: the first
// working directory in its transcripts whose key is the project's folder name.
func projectPath(project string) string {
	files, _ := filepath.Glob(filepath.Join(projectsDir, project, "*.jsonl"))
	for _, f := range files {
		if _, cwd := readMeta(f); cwd != "" && projectKey(cwd) == project {
			return cwd
		}
	}

	return ""
}

// completeDir completes the last path segment of p against the folders on
// disk, like Tab in a shell: one match is finished with "/", several extend to
// their common prefix. It returns the new text and the matching folder names.
func completeDir(p string) (string, []string) { return completePath(p, false) }

// completePath is completeDir that also offers files when files is true.
func completePath(p string, files bool) (string, []string) {
	if p == "~" {
		return "~/", nil
	}

	i := strings.LastIndex(p, "/")
	if i < 0 {
		return p, nil
	}

	dir, prefix := p[:i+1], p[i+1:]

	names, ok := matchNames(dir, prefix, files)
	if !ok {
		return p, nil
	}

	switch len(names) {
	case 0:
		return p, nil
	case 1:
		if st, err := os.Stat(filepath.Join(expandPath(dir), names[0])); err == nil && !st.IsDir() {
			return dir + names[0], nil
		}

		return dir + names[0] + "/", nil
	}

	if common := commonPrefix(names); len(common) > len(prefix) {
		return dir + common, names
	}

	return p, names
}

// matchNames lists the entries of dir that start with prefix, folders only
// unless files is true. Dot files show only when the prefix starts with a dot.
// It reports false when dir cannot be read.
func matchNames(dir, prefix string, files bool) ([]string, bool) {
	entries, err := os.ReadDir(expandPath(dir))
	if err != nil {
		return nil, false
	}

	var names []string

	for _, e := range entries {
		name := e.Name()

		isHidden := strings.HasPrefix(name, ".") && !strings.HasPrefix(prefix, ".")
		if !strings.HasPrefix(name, prefix) || isHidden {
			continue
		}

		if st, err := os.Stat(filepath.Join(expandPath(dir), name)); err == nil && (files || st.IsDir()) {
			names = append(names, name)
		}
	}

	return names, true
}

// commonPrefix returns the longest prefix shared by every name.
func commonPrefix(names []string) string {
	common := names[0]
	for _, n := range names[1:] {
		for !strings.HasPrefix(n, common) {
			common = common[:len(common)-1]
		}
	}

	return common
}
