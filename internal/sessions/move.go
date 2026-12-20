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

var ErrProjectRunning = errors.New("a session in this project is running; close Claude first")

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

func jsonEscape(s string) []byte {
	var buf bytes.Buffer

	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)

	b := bytes.TrimSpace(buf.Bytes())

	return b[1 : len(b)-1]
}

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

type savedFile struct {
	path  string
	data  []byte
	mode  os.FileMode
	mtime time.Time
}

func writeAtomic(path string, data []byte, mode os.FileMode, mtime time.Time) error {
	tmp := path + ".mv.tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}

	_ = os.Chtimes(tmp, mtime, mtime)

	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}

	return nil
}

func restore(saved []savedFile) error {
	var first error
	for _, sf := range saved {
		if err := writeAtomic(sf.path, sf.data, sf.mode, sf.mtime); err != nil && first == nil {
			first = err
		}
	}

	return first
}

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

func MoveProject(project, newPath string) (string, int, error) {
	newPath = ExpandPath(newPath)

	newKey, oldPath, src, dst, err := moveTarget(project, newPath)
	if err != nil {
		return "", 0, err
	}

	saved, err := readTranscripts(src)
	if err != nil {
		return "", 0, err
	}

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
