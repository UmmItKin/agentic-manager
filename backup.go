package main

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// backupDefault is the path the backup dialog suggests.
func backupDefault(s session) string {
	return filepath.Join("~", "Downloads", "agentic-manager",
		fmt.Sprintf("%s-%s-%s.tar.gz", s.harness, short(s.uuid), time.Now().Format("20060102")))
}

// agyFamily lists a conversation and the subagent conversations under it.
func agyFamily(id string) []string {
	ids := []string{id}
	db, err := openDB(filepath.Join(agyHome, "conversation_summaries.db"), false)
	if db == nil || err != nil {
		return ids
	}
	defer db.Close()
	for i := 0; i < len(ids); i++ {
		rows, err := db.Query(`select conversation_id from conversation_summaries where parent_conversation_id = ?`, ids[i])
		if err != nil {
			break
		}
		for rows.Next() {
			var c string
			if rows.Scan(&c) == nil {
				ids = append(ids, c)
			}
		}
		rows.Close()
	}
	return ids
}

// backupRoots are the files and folders that make up a session on disk.
func backupRoots(s session) ([]string, error) {
	switch s.harness {
	case hClaude:
		roots := []string{s.path}
		if side := sidecarDir(s); side != "" {
			roots = append(roots, side)
		}
		return roots, nil
	case hCodex:
		if s.path == "" {
			return nil, errors.New("this Codex thread has no rollout file")
		}
		return []string{s.path}, nil
	case hAgy:
		var roots []string
		for _, id := range agyFamily(s.uuid) {
			if filepath.Base(id) != id {
				return nil, fmt.Errorf("refusing odd conversation id %q", id)
			}
			c := filepath.Join(agyHome, "conversations", id+".db")
			roots = append(roots, c, c+"-wal", c+"-shm",
				filepath.Join(agyHome, "brain", id), filepath.Join(agyHome, "annotations", id+".pbtxt"))
		}
		return roots, nil
	}
	return nil, errors.New(s.harness.String() + " keeps its sessions in a database, so backup is not supported")
}

// backupSession writes a session's files to a .tar.gz at dest, stored with
// paths relative to the home folder so extracting in ~ puts them back. It
// only reads the session, and refuses to overwrite an existing file. Only
// files are saved: the list entries other tools keep in databases are not.
func backupSession(s session, dest string) (string, int, error) {
	dest = expandPath(dest)
	if !strings.HasSuffix(dest, ".tar.gz") && !strings.HasSuffix(dest, ".tgz") {
		dest += ".tar.gz"
	}
	roots, err := backupRoots(s)
	if err != nil {
		return "", 0, err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", 0, err
	}
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if os.IsExist(err) {
			return "", 0, errors.New("that file already exists")
		}
		return "", 0, err
	}
	n, err := writeTarGz(out, roots)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && n == 0 {
		err = errors.New("no session files found")
	}
	if err != nil {
		os.Remove(dest)
		return "", 0, err
	}
	return dest, n, nil
}

func writeTarGz(w io.Writer, roots []string) (int, error) {
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	home, n := homeDir()+"/", 0
	for _, root := range roots {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if os.IsNotExist(err) && p == root {
					return nil // an optional file, such as a -wal that is not there
				}
				return err
			}
			if !d.Type().IsRegular() {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			hdr, err := tar.FileInfoHeader(info, "")
			if err != nil {
				return err
			}
			hdr.Name = strings.TrimPrefix(strings.TrimPrefix(p, home), "/")
			if err := tw.WriteHeader(hdr); err != nil {
				return err
			}
			f, err := os.Open(p)
			if err != nil {
				return err
			}
			defer f.Close()
			if _, err := io.Copy(tw, f); err != nil {
				return err
			}
			n++
			return nil
		})
		if err != nil {
			return n, err
		}
	}
	if err := tw.Close(); err != nil {
		return n, err
	}
	return n, gz.Close()
}
