package main

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBackupWritesSessionAndSidecarRelativeToHome(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "projects", "p", "s1.jsonl")
	mustMkdir(t, filepath.Join(dir, "projects", "p", "s1", "tool-results"))
	mustWrite(t, src, []byte("{}\n"))
	mustWrite(t, filepath.Join(dir, "projects", "p", "s1", "tool-results", "r.txt"), []byte("out"))
	mustWrite(t, filepath.Join(dir, "projects", "p", "other.jsonl"), []byte("x"))

	s := session{path: src, uuid: "s1"}

	dest := filepath.Join(dir, "out", "nested", "b") // no suffix: ".tar.gz" is added

	got, n, err := backupSession(s, dest)
	if err != nil || n != 2 || !strings.HasSuffix(got, "b.tar.gz") {
		t.Fatalf("got %q, %d files, %v", got, n, err)
	}

	f, _ := os.Open(got)
	defer closeQuietly(f)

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

// writeTestTar writes a .tar.gz holding the given name to body pairs.
func writeTestTar(t *testing.T, path string, files map[string]string) {
	t.Helper()

	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}

	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)

	for name, body := range files {
		hdr := &tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg, ModTime: time.Unix(1_700_000_000, 0)}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}

		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}

	for _, c := range []interface{ Close() error }{tw, gz, f} {
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestImportRestoresFilesAndRefusesToOverwrite(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "projects", "p", "s1.jsonl")
	mustMkdir(t, filepath.Join(dir, "projects", "p", "s1"))
	mustWrite(t, src, []byte("{}\n"))
	mustWrite(t, filepath.Join(dir, "projects", "p", "s1", "custom-title.json"), []byte("t"))

	arc, _, err := backupSession(session{path: src, uuid: "s1"}, filepath.Join(dir, "b"))
	if err != nil {
		t.Fatal(err)
	}

	// Round trip into an empty folder: the files come back with their content.
	out := filepath.Join(dir, "restore")

	n, _, err := importArchive(arc, out)
	if err != nil || n != 2 {
		t.Fatalf("import: %d files, %v", n, err)
	}

	var got string

	err = filepath.WalkDir(out, func(p string, d os.DirEntry, _ error) error {
		if !d.IsDir() && strings.HasSuffix(p, "s1.jsonl") {
			b, _ := os.ReadFile(p)
			got = string(b)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if got != "{}\n" {
		t.Fatalf("restored transcript = %q", got)
	}

	// A second import into the same folder would overwrite, so it changes nothing.
	if _, _, err := importArchive(arc, out); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("overwrite must be refused, got %v", err)
	}
}

func TestImportRefusesEscapesAndNonArchives(t *testing.T) {
	dir := t.TempDir()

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

	mustWrite(t, filepath.Join(dir, "plain.txt"), []byte("x"))

	if _, _, err := importArchive(filepath.Join(dir, "plain.txt"), dest); err == nil {
		t.Fatal("a file that is not a .tar.gz must be refused")
	}
}
