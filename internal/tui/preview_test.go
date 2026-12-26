package tui

import (
	"path/filepath"
	"testing"

	"github.com/UmmItKin/agentic-manager/internal/sessions"

	"github.com/gdamore/tcell/v2"
)

func TestWrap(t *testing.T) {
	lines := wrap("中文ab", 5)
	if len(lines) != 2 || lines[0] != "中文a" || lines[1] != "b" {
		t.Fatalf("wrap = %q", lines)
	}
}

func TestPreviewColorsRolesByTool(t *testing.T) {
	p := filepath.Join(t.TempDir(), "rollout.jsonl")
	mustWrite(t, p, []byte(`{"type":"event_msg","payload":{"type":"user_message","message":"q"}}`+"\n"+
		`{"type":"event_msg","payload":{"type":"agent_message","message":"a"}}`+"\n"))

	styles := map[string]tcell.Style{}
	for _, ln := range buildPreview(sessions.Session{Harness: sessions.Codex, Path: p, UUID: "x"}, 80) {
		styles[ln.text] = ln.style
	}

	if styles["you"] != styleUser || styles["codex"] != harnessStyle(sessions.Codex) {
		t.Fatalf("role styles = %v", styles)
	}
}
