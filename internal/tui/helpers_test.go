package tui

import (
	"os"
	"testing"
)

// workProj is the project folder the fixtures claim to belong to.
const workProj = "/work/proj"

// mustMkdir creates a folder tree for a test, or fails the test.
func mustMkdir(t *testing.T, path string) {
	t.Helper()

	if err := os.MkdirAll(path, 0o750); err != nil {
		t.Fatal(err)
	}
}

// mustWrite writes a fixture file for a test, or fails the test.
func mustWrite(t *testing.T, path string, data []byte) {
	t.Helper()

	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}
