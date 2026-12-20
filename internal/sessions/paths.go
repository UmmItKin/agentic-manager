package sessions

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	ProjectsDir = filepath.Join(homeDir(), ".claude", "projects")
	archiveDir  = filepath.Join(homeDir(), ".claude", "session-archive")
	sessionsDir = filepath.Join(homeDir(), ".claude", "sessions")
)

func homeDir() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return "."
	}

	return h
}

func PrettyPath(p string) string {
	home := homeDir()
	if home != "" && strings.HasPrefix(p, home) {
		return "~" + p[len(home):]
	}

	return p
}

var nonAlnum = regexp.MustCompile(`[^A-Za-z0-9]`)

func isPlainName(s string) bool {
	return s != "" && s != "." && s != ".." && filepath.Base(s) == s
}

func ProjectKey(path string) string { return nonAlnum.ReplaceAllString(path, "-") }

func ExpandPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "~" || strings.HasPrefix(p, "~/") {
		p = filepath.Join(homeDir(), p[1:])
	}

	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}

	return filepath.Clean(p)
}

func ProjectExists(key string) bool {
	_, err := os.Lstat(filepath.Join(ProjectsDir, key))

	return err == nil
}

func ProjectPath(project string) string {
	files, _ := filepath.Glob(filepath.Join(ProjectsDir, project, "*.jsonl"))
	for _, f := range files {
		if _, cwd := readMeta(f); cwd != "" && ProjectKey(cwd) == project {
			return cwd
		}
	}

	return ""
}

func CompleteDir(p string) (string, []string) { return CompletePath(p, false) }

func CompletePath(p string, files bool) (string, []string) {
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
		if st, err := os.Stat(filepath.Join(ExpandPath(dir), names[0])); err == nil && !st.IsDir() {
			return dir + names[0], nil
		}

		return dir + names[0] + "/", nil
	}

	if common := commonPrefix(names); len(common) > len(prefix) {
		return dir + common, names
	}

	return p, names
}

func matchNames(dir, prefix string, files bool) ([]string, bool) {
	entries, err := os.ReadDir(ExpandPath(dir))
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

		if st, err := os.Stat(filepath.Join(ExpandPath(dir), name)); err == nil && (files || st.IsDir()) {
			names = append(names, name)
		}
	}

	return names, true
}

func commonPrefix(names []string) string {
	common := names[0]
	for _, n := range names[1:] {
		for !strings.HasPrefix(n, common) {
			common = common[:len(common)-1]
		}
	}

	return common
}
