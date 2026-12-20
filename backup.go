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

// backupDir is where backups go unless the dialog says otherwise.
var backupDir = filepath.Join("~", "Downloads", "agentic-manager-bak")

// backupDefault is the path the backup dialog suggests.
func backupDefault(s session) string {
	return filepath.Join(backupDir,
		fmt.Sprintf("%s-%s-%s.tar.gz", s.harness, short(s.uuid), time.Now().Format("20060102")))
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
			if !isPlainName(id) {
				return nil, fmt.Errorf("refusing odd conversation id %q", id)
			}

			c := filepath.Join(agyHome, "conversations", id+".db")
			roots = append(roots, c, c+"-wal", c+"-shm",
				filepath.Join(agyHome, "brain", id), filepath.Join(agyHome, "annotations", id+".pbtxt"))
		}

		return roots, nil
	default:
		return nil, errors.New(s.harness.String() + " keeps its sessions in a database, so backup is not supported")
	}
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

	if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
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
		_ = os.Remove(dest) // drop the half-written archive
		return "", 0, err
	}

	return dest, n, nil
}

// writeTarGz writes the regular files under roots as a tar.gz, with names relative to the home folder. A missing optional root is skipped. It returns the number of files.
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
			defer closeQuietly(f)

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

// openBackup opens a .tar.gz written by backupSession.
func openBackup(file string) (*os.File, *tar.Reader, error) {
	f, err := os.Open(expandPath(file))
	if err != nil {
		return nil, nil, err
	}

	gz, err := gzip.NewReader(f)
	if err != nil {
		_ = f.Close()
		return nil, nil, errors.New("not a .tar.gz file")
	}

	return f, tar.NewReader(gz), nil
}

// importTarget is where an archive entry lands under dest. The entry must be a
// plain relative path, so a crafted archive cannot write outside dest.
func importTarget(dest, name string) (string, error) {
	clean := filepath.Clean(name)

	leavesDest := clean == ".." || strings.HasPrefix(clean, "../")
	if name == "" || filepath.IsAbs(name) || leavesDest {
		return "", fmt.Errorf("unsafe path in the archive: %q", name)
	}

	return filepath.Join(dest, clean), nil
}

// importArchive restores the files of a backupSession archive under dest. It
// checks every entry first and refuses the whole import if one would overwrite
// an existing file, so it never replaces a session. It reports the number of
// files and whether any belong to agy.
func importArchive(file, dest string) (int, bool, error) {
	dest = expandPath(dest)

	n, agy, err := checkArchive(file, dest)
	if err != nil {
		return 0, false, err
	}

	if err := extractArchive(file, dest); err != nil {
		return 0, false, err
	}

	return n, agy, nil
}

// checkArchive reads the whole archive and refuses it if any entry is not a
// plain file, would leave dest, or would replace an existing file. Nothing is
// written. It returns the number of files and whether any belong to agy.
func checkArchive(file, dest string) (int, bool, error) {
	f, tr, err := openBackup(file)
	if err != nil {
		return 0, false, err
	}
	defer closeQuietly(f)

	n, agy := 0, false

	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return 0, false, err
		}

		if h.Typeflag == tar.TypeDir {
			continue
		}

		if h.Typeflag != tar.TypeReg {
			return 0, false, fmt.Errorf("unexpected entry %q in the archive", h.Name)
		}

		target, err := importTarget(dest, h.Name)
		if err != nil {
			return 0, false, err
		}

		if _, err := os.Lstat(target); err == nil {
			return 0, false, fmt.Errorf("%s already exists; nothing imported", filepath.Base(target))
		}

		agy = agy || strings.HasPrefix(h.Name, ".gemini/")
		n++
	}

	if n == 0 {
		return 0, false, errors.New("the archive has no files")
	}

	return n, agy, nil
}

// extractArchive writes the files of an archive that checkArchive accepted. It
// never overwrites, and on failure it removes the files it already wrote.
func extractArchive(file, dest string) error {
	f, tr, err := openBackup(file)
	if err != nil {
		return err
	}
	defer closeQuietly(f)

	var made []string

	fail := func(err error) error {
		for _, p := range made {
			_ = os.Remove(p)
		}

		return err
	}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}

		if err != nil {
			return fail(err)
		}

		if h.Typeflag != tar.TypeReg {
			continue
		}

		target, _ := importTarget(dest, h.Name)
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return fail(err)
		}

		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, os.FileMode(h.Mode&0o777))
		if err != nil {
			return fail(err)
		}

		made = append(made, target)

		_, cerr := io.Copy(out, tr)
		if err := out.Close(); cerr == nil {
			cerr = err
		}

		if cerr != nil {
			return fail(cerr)
		}

		_ = os.Chtimes(target, h.ModTime, h.ModTime) // keeps the list order, so a failure is harmless
	}
}
