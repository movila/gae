package parity

import (
	"context"
	"testing"

	"github.com/movila/gae/internal/config"
	"github.com/movila/gae/internal/engine"
	"github.com/movila/gae/internal/normalize"
)

// The approved cases are in docs/proposals/hook-accuracy.md and run by
// scripts/hook_accuracy_acceptance.py. These keep the boundaries of the two loosened rules under
// `go test`: what counts as a read, and when quotes are honoured.
func TestReadsAndQuotingStayNarrow(t *testing.T) {
	cfg := config.Default()
	e, err := engine.New(context.Background(), "", cfg.Data())
	if err != nil {
		t.Fatal(err)
	}
	rt := normalize.Runtime{Config: cfg}

	cases := map[engine.Result][]string{
		engine.Allow: {
			"cat gae.yaml", `cat "CODEOWNERS" 2>&1 | grep x`, "cd .claude && cat settings.json",
			"git diff --stat gae.yaml", `echo "a; terraform apply"`, `git commit -m "fix: a; rm gae.yaml"`,
		},
		engine.Deny: {
			// Quoted text that something will execute is still split.
			`bash -c "true; terraform apply"`, `sh -c 'echo; terraform destroy'`, `echo "x; terraform apply" | sh`,
			`eval "true; terraform apply"`, `ssh host "cd x; terraform apply"`, `echo "a; terraform apply" & x`,
			// Git accepts abbreviated long options, so unknown flags are not reads.
			"git diff --outp=gae.yaml", "git log --outpu gae.yaml", "git diff -Ogae.yaml",
			// Neither a path, an assignment, a global option nor another redirection is a read.
			"./cat gae.yaml", "PATH=x cat gae.yaml", "git -C . diff gae.yaml", "cat gae.yaml 2>gae.yaml",
			"cat gae.yaml 2>/dev/nullx", "cat gae.yaml >/dev/null", "cat gae.yaml |& tee x",
			"export GIT_EXTERNAL_DIFF=x; git diff gae.yaml", "echo gae.yaml; cat x", "cat gae.yaml; rm x",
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
