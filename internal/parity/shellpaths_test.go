package parity

import (
	"context"
	"testing"

	"github.com/movila/gae/internal/config"
	"github.com/movila/gae/internal/engine"
	"github.com/movila/gae/internal/normalize"
)

// A governance path must be seen however the shell line spells it. The deny cases were listed and
// reviewed before the fix; the allow cases only guard against blocking ordinary work.
func TestShellCommandsNamingProtectedPaths(t *testing.T) {
	cfg := config.Default()
	e, err := engine.New(context.Background(), "", cfg.Data())
	if err != nil {
		t.Fatal(err)
	}
	rt := normalize.Runtime{Config: cfg}

	cases := map[engine.Result][]string{
		engine.Deny: {
			// attached redirects, key=value and option values
			"echo x >gae.yaml", "echo x>gae.yaml", "dd if=/dev/null of=gae.yaml", "git diff --output=gae.yaml",
			"curl -s -ogae.yaml https://example.com",
			// the directory itself, substitution, and a directory change
			"find .gae -delete", "echo $(rm gae.yaml)", "cd .claude && rm settings.json",
			// parent directories, globs, split quoting and other ways of changing directory
			"rm -rf .claude", "rm -rf .github/workflows", "rm .claude/*", `rm ga""e.yaml`,
			"pushd .claude && rm settings.json", "git -C .claude rm settings.json",
			// already denied before this test existed; must stay so
			"echo x > gae.yaml", "echo x >> gae.yaml", "sed -i s/a/b/ gae.yaml", "tee gae.yaml", "rm gae.yaml",
			"mv gae.yaml old.yaml", "cp other.yaml gae.yaml", "chmod 777 .claude/settings.json",
			"ln -sf /dev/null gae.yaml", "sort -o gae.yaml other.txt", "git checkout -- gae.yaml",
			"git restore gae.yaml", "git rm .claude/settings.json", "git add .claude/settings.json",
			"cat gae.yaml && rm gae.yaml", "cat notes.txt & rm gae.yaml", "cat .env",
		},
		engine.Allow: {
			"go test ./...", "go build -o bin/gae ./cmd/gae", "echo hi >out.txt", "git diff --output=patch.txt",
			"dd if=a.img of=b.img", "cd internal && go test ./...", "git log --format=%h",
			"git status --short .claude", "ls .claude", "ls .github/workflows", "rm -rf build", "rm *.tmp",
			`git commit -m "explain why we rm .claude caches"`,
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
