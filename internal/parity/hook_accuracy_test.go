package parity

import (
	"context"
	"testing"

	"github.com/movila/gae/internal/config"
	"github.com/movila/gae/internal/engine"
	"github.com/movila/gae/internal/normalize"
)

// The approved cases are in docs/proposals/hook-accuracy.md and run by
// scripts/hook_accuracy_acceptance.py. These keep the adapter boundary under `go test`.
func TestSessionToolsBelongToClaudeCode(t *testing.T) {
	cfg := config.Default()
	e, err := engine.New(context.Background(), "", cfg.Data())
	if err != nil {
		t.Fatal(err)
	}
	rt := normalize.Runtime{Config: cfg}
	for _, tc := range []struct {
		tool    string
		input   map[string]any
		claude  engine.Result
		onCodex engine.Result
	}{
		{"AskUserQuestion", nil, engine.Allow, engine.Deny},
		{"SubagentHandback", nil, engine.Allow, engine.Deny},
		{"SendMessage", nil, engine.Deny, engine.Deny},
		{"Monitor", map[string]any{"command": "go test ./..."}, engine.Allow, engine.Deny},
		{"Monitor", map[string]any{"command": "terraform apply"}, engine.Deny, engine.Deny},
		{"Monitor", map[string]any{"command": "  "}, engine.Deny, engine.Deny},
	} {
		in := call(tc.tool, tc.input)
		if got := decide(t, e, normalize.ClaudeCode, in, rt); got != tc.claude {
			t.Errorf("claude %s %v: got %s, want %s", tc.tool, tc.input, got, tc.claude)
		}
		if got := decide(t, e, normalize.Codex, in, rt); got != tc.onCodex {
			t.Errorf("codex %s %v: got %s, want %s", tc.tool, tc.input, got, tc.onCodex)
		}
	}
}
