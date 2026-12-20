package sessions

import "testing"

func TestMissingToolsContributeNothing(t *testing.T) {
	pointTools(t)

	if n := len(scanCodex()) + len(scanOpenCode()) + len(scanAgy()); n != 0 {
		t.Fatalf("found %d sessions with no tools installed", n)
	}
}

func TestCodexAndOpenCodeNeverBlockRename(t *testing.T) {
	if err := CanRename(Session{Harness: Codex, UUID: "x"}); err != nil {
		t.Fatalf("codex refused: %v", err)
	}

	if err := CanRename(Session{Harness: OpenCode, UUID: "x"}); err != nil {
		t.Fatalf("opencode refused: %v", err)
	}
}
