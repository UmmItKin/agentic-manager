package sessions

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ErrProjectRunning is why a project cannot be moved while Claude runs in it.
var ErrProjectRunning = errors.New("a session in this project is running; close Claude first")

// ProjectRunning reports whether a live Claude Code process works in the project.
func ProjectRunning(project, path string) bool {
	live := liveSessions()
	if len(live) == 0 {
		return false
	}

	files, _ := filepath.Glob(filepath.Join(ProjectsDir, project, "*.jsonl"))

	own := map[string]bool{}
	for _, f := range files {
		own[strings.TrimSuffix(filepath.Base(f), ".jsonl")] = true
	}

	for _, li := range live {
		inProject := path != "" && (li.Cwd == path || strings.HasPrefix(li.Cwd, path+"/"))
		if own[li.SessionID] || inProject {
			return true
		}
	}

	return false
}

// jsonEscape returns s escaped as the inside of a JSON string, without HTML escaping.
func jsonEscape(s string) []byte {
	var buf bytes.Buffer

	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s) // encoding into a buffer cannot fail

	b := bytes.TrimSpace(buf.Bytes())

	return b[1 : len(b)-1]
}

// replaceCwd rewrites "cwd" values that equal from or lie under it. It works
// on the raw bytes so every other byte of the transcript stays as it was, and
// it matches only real keys: a copy quoted inside a tool result has backslashes.
func replaceCwd(data []byte, from, to string) ([]byte, bool) {
	prefix := append([]byte(`"cwd":"`), jsonEscape(from)...)
	repl := append([]byte(`"cwd":"`), jsonEscape(to)...)

	var out []byte

	changed := false

	rest := data
	for {
		i := bytes.Index(rest, prefix)
		if i < 0 {
			break
		}

		end := i + len(prefix)

		out = append(out, rest[:i]...)
		if end < len(rest) && (rest[end] == '"' || rest[end] == '/') {
			out = append(out, repl...)
			changed = true
		} else {
			out = append(out, prefix...)
		}

		rest = rest[end:]
	}

	if !changed {
		return data, false
	}

	return append(out, rest...), true
}

// savedFile is a transcript as it was before a move, kept so a failed move can
// put it back exactly.
type savedFile struct {
	path  string
	data  []byte
	mode  os.FileMode
	mtime time.Time
}

// writeAtomic replaces a transcript's content through a temp file in the same
// folder, keeping its mode and modification time.
func writeAtomic(path string, data []byte, mode os.FileMode, mtime time.Time) error {
	tmp := path + ".mv.tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}

	_ = os.Chtimes(tmp, mtime, mtime) // keeps the list order, so a failure is harmless

	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}

	return nil
}

// restore puts every saved transcript back as it was before the move.
func restore(saved []savedFile) error {
	var first error
	for _, sf := range saved {
		if err := writeAtomic(sf.path, sf.data, sf.mode, sf.mtime); err != nil && first == nil {
			first = err
		}
	}

	return first
}

// moveTarget checks that project may move to newPath and returns the new
// project key, the project's old path and its two folders. Nothing is changed.
func moveTarget(project, newPath string) (newKey, oldPath, src, dst string, err error) {
	if newPath == "" || newPath == "/" {
		return "", "", "", "", errors.New("empty path")
	}

	newKey = ProjectKey(newPath)
	if newKey == project {
		return "", "", "", "", errors.New("that is the project's current path")
	}

	oldPath = ProjectPath(project)
	if ProjectRunning(project, oldPath) {
		return "", "", "", "", ErrProjectRunning
	}

	src = filepath.Join(ProjectsDir, project)

	dst = filepath.Join(ProjectsDir, newKey)
	if _, err := os.Lstat(dst); err == nil {
		return "", "", "", "", errors.New("a project for that path already exists")
	}

	return newKey, oldPath, src, dst, nil
}

// readTranscripts reads every transcript of a project folder, subagent ones
// included, with the mode and time each must get back. An unreadable one is an
// error, so the move can be refused before anything changes.
func readTranscripts(src string) ([]savedFile, error) {
	files, _ := filepath.Glob(filepath.Join(src, "*.jsonl"))
	subagents, _ := filepath.Glob(filepath.Join(src, "*", "subagents", "*.jsonl"))

	var saved []savedFile

	for _, f := range append(files, subagents...) {
		info, err := os.Stat(f)
		if err != nil {
			return nil, fmt.Errorf("cannot read %s; the project was not moved: %w", filepath.Base(f), err)
		}

		data, err := os.ReadFile(f)
		if err != nil {
			return nil, fmt.Errorf("cannot read %s; the project was not moved: %w", filepath.Base(f), err)
		}

		saved = append(saved, savedFile{f, data, info.Mode().Perm(), info.ModTime()})
	}

	return saved, nil
}

// MoveProject re-points a project at newPath, as if the folder had always been
// opened from there: the project folder is renamed to the new key (memory and
// per-session folders go with it) and the "cwd" paths in its transcripts are
// rewritten. Nothing outside ~/.claude/projects is touched, and the repo
// folder itself is not moved. It returns the new folder name and the number of
// transcripts rewritten.
func MoveProject(project, newPath string) (string, int, error) {
	newPath = ExpandPath(newPath)

	newKey, oldPath, src, dst, err := moveTarget(project, newPath)
	if err != nil {
		return "", 0, err
	}

	// Read every transcript before anything changes. An unreadable one refuses
	// the move, and the kept bytes let a failed move put the others back.
	saved, err := readTranscripts(src)
	if err != nil {
		return "", 0, err
	}
	// Rewrite the transcripts, then rename the folder. A failure at either step
	// puts every changed transcript back, so the project is either fully moved
	// or unchanged, and the same move can be retried.
	var changed []savedFile

	fail := func(cause error) (string, int, error) {
		if rerr := restore(changed); rerr != nil {
			return "", 0, fmt.Errorf("could not move (%w), and could not restore the transcripts (%w); check the files under %s", cause, rerr, src)
		}

		return "", 0, fmt.Errorf("could not move (%w); the project and its transcripts are unchanged, so retry the move", cause)
	}

	if oldPath != "" {
		for _, sf := range saved {
			out, touched := replaceCwd(sf.data, oldPath, newPath)
			if !touched {
				continue
			}

			if err := writeAtomic(sf.path, out, sf.mode, sf.mtime); err != nil {
				return fail(err)
			}

			changed = append(changed, sf)
		}
	}

	if err := os.Rename(src, dst); err != nil {
		return fail(err)
	}

	return newKey, len(changed), nil
}
