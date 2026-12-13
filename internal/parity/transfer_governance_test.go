package parity

import (
	"context"
	"path"
	"testing"

	"github.com/movila/gae/internal/config"
	"github.com/movila/gae/internal/engine"
	"github.com/movila/gae/internal/normalize"
)

func TestProtectedDirectoryBackupNeedsSeparateContext(t *testing.T) {
	cfg := config.Default()
	e, err := engine.New(context.Background(), "", cfg.Data())
	if err != nil {
		t.Fatal(err)
	}
	rt := normalize.Runtime{Config: cfg}
	in := call("Bash", map[string]any{"command": "cp -R .claude /tmp/gae-review-backup"})
	if got := decide(t, e, normalize.ClaudeCode, in, rt); got != engine.Deny {
		t.Errorf("claude-code got %s, want conservative deny", got)
	}
	if got := decide(t, e, normalize.Codex, in, rt); got != engine.Deny {
		t.Errorf("codex got %s, want conservative deny", got)
	}
}

func TestTransferGovernanceTargets(t *testing.T) {
	cfg := config.Default()
	e, err := engine.New(context.Background(), "", cfg.Data())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, operation, directory, entry string
		want                              engine.Result
	}{
		{"recursive copy of Claude settings directory", "cp", ".", ".claude", engine.Deny},
		{"recursive copy of Codex settings directory", "cp", ".", ".codex", engine.Deny},
		{"recursive copy of GitHub settings directory", "cp", ".", ".github", engine.Deny},
		{"recursive copy into an explicit current directory", "cp", "./", ".claude", engine.Deny},
		{"move into a directory", "mv", "checkout", ".codex", engine.Deny},
		{"link in a workflow directory", "ln", ".github", "workflows", engine.Deny},
		{"write into the evidence directory", "cp", ".", ".gae", engine.Deny},
		{"write ordinary project files", "cp", "backup", "notes", engine.Allow},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Evaluate the possible filesystem target as policy data. No shell
			// command or real file operation is needed to verify the decision.
			a := normalize.FileChange(normalize.Runtime{Config: cfg}, path.Join(tc.directory, tc.entry))
			a.Execution.Channel = "local-agent"
			a.Action.Type, a.Action.Command = "shell.execute", tc.operation
			got, err := e.Evaluate(context.Background(), a)
			if err != nil {
				t.Fatal(err)
			}
			if got.Result != tc.want {
				t.Fatalf("got %s, want %s", got.Result, tc.want)
			}
		})
	}
}
