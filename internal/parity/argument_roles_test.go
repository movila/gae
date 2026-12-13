package parity

import (
	"context"
	"testing"

	"github.com/movila/gae/internal/config"
	"github.com/movila/gae/internal/engine"
	"github.com/movila/gae/internal/normalize"
)

func TestShellArgumentRoles(t *testing.T) {
	cfg := config.Default()
	e, err := engine.New(context.Background(), "", cfg.Data())
	if err != nil {
		t.Fatal(err)
	}
	rt := normalize.Runtime{Config: cfg}
	for _, tc := range []struct{ name, command string }{
		{"literal commit message", "git commit -m \"example=gae.yaml\""},
		{"dry-run feature ref", "git push --dry-run origin refs/heads/docs/keyboard.key"},
		{"recursive backup of ordinary source", "cp -R docs /tmp/gae-review-backup"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := call("Bash", map[string]any{"command": tc.command})
			for name, convert := range map[string]func(normalize.HookInput, normalize.Runtime) []normalize.Action{"claude-code": normalize.ClaudeCode, "codex": normalize.Codex} {
				if got := decide(t, e, convert, in, rt); got != engine.Allow {
					t.Errorf("%s: got %s, want allow", name, got)
				}
			}
		})
	}
}
