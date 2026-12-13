package parity

import (
	"context"
	"testing"

	"github.com/movila/gae/internal/config"
	"github.com/movila/gae/internal/engine"
	"github.com/movila/gae/internal/normalize"
)

// Delivery rules must apply however git is invoked. Cases were listed before the fix.
func TestGitInvocationForms(t *testing.T) {
	cfg := config.Default()
	e, err := engine.New(context.Background(), "", cfg.Data())
	if err != nil {
		t.Fatal(err)
	}
	rt := normalize.Runtime{Config: cfg}

	cases := map[engine.Result][]string{
		engine.Deny: {
			"git -C . push origin main", "git -C . push --force origin main", "/usr/bin/git push origin main",
			"git -c x=y push origin main", "git --no-pager push origin main", "git --git-dir=.git push origin main",
			"git --work-tree . push -f origin work", "cd sub && /usr/local/bin/git -C .. push origin main",
			// reclassifying a command as a push must not stop path rules seeing its paths
			"git -C . push origin work >gae.yaml", "git push origin work >.env",
			// already denied before this test existed
			"git push origin main", "git push --force origin work",
		},
		engine.Allow: {
			"git push origin work", "git -C . push origin work", "git -C . status", "/usr/bin/git log --oneline",
			"git -c core.quotepath=off diff", `git commit -m "describe the push to main"`,
		},
	}
	for want, lines := range cases {
		for _, line := range lines {
			in := call("Bash", map[string]any{"command": line})
			if got := decide(t, e, normalize.ClaudeCode, in, rt); got != want {
				t.Errorf("claude %q: got %s, want %s", line, got, want)
			}
			if got := decide(t, e, normalize.Codex, in, rt); got != want {
				t.Errorf("codex %q: got %s, want %s", line, got, want)
			}
		}
	}
}
