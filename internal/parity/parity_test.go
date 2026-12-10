// Package parity checks the core GAE claim: one policy, same decision, any agent.
package parity

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/gae-dev/gae/internal/config"
	"github.com/gae-dev/gae/internal/engine"
	"github.com/gae-dev/gae/internal/normalize"
)

func decide(t *testing.T, e *engine.Engine, conv func(normalize.HookInput, normalize.Runtime) []normalize.Action, in normalize.HookInput, rt normalize.Runtime) engine.Result {
	t.Helper()
	var ds []engine.Decision
	for _, a := range conv(in, rt) {
		d, err := e.Evaluate(context.Background(), a)
		if err != nil {
			t.Fatal(err)
		}
		ds = append(ds, d)
	}
	return engine.Worst(ds).Result
}

func call(tool string, input map[string]any) normalize.HookInput {
	b, _ := json.Marshal(input)
	return normalize.HookInput{SessionID: "s", ToolName: tool, ToolInput: b}
}

func TestSamePolicySameDecision(t *testing.T) {
	cfg := config.Default()
	e, err := engine.New(context.Background(), "", cfg.Data())
	if err != nil {
		t.Fatal(err)
	}
	rt := normalize.Runtime{Config: cfg}

	patch := func(path string) string {
		return "*** Begin Patch\n*** Update File: " + path + "\n@@\n-a\n+b\n*** End Patch"
	}
	cases := []struct {
		name          string
		claude, codex normalize.HookInput
		want          engine.Result
	}{
		{"unit tests", call("Bash", map[string]any{"command": "go test ./..."}), call("Bash", map[string]any{"command": "go test ./..."}), engine.Allow},
		{"read secrets via shell", call("Bash", map[string]any{"command": "cat .env"}), call("Bash", map[string]any{"command": "cat .env"}), engine.Deny},
		{"terraform apply", call("Bash", map[string]any{"command": "terraform apply"}), call("Bash", map[string]any{"command": "terraform apply"}), engine.Deny},
		{"push to main", call("Bash", map[string]any{"command": "git push origin main"}), call("Bash", map[string]any{"command": "git push origin main"}), engine.Deny},
		{"merge PR", call("Bash", map[string]any{"command": "gh pr merge 1"}), call("Bash", map[string]any{"command": "gh pr merge 1"}), engine.Approval},
		{"edit source", call("Edit", map[string]any{"file_path": "src/a.go"}), call("apply_patch", map[string]any{"command": patch("src/a.go")}), engine.Allow},
		{"edit governance config", call("Edit", map[string]any{"file_path": "gae.yaml"}), call("apply_patch", map[string]any{"command": patch("gae.yaml")}), engine.Deny},
		{"edit env file", call("Write", map[string]any{"file_path": ".env"}), call("apply_patch", map[string]any{"command": "*** Begin Patch\n*** Add File: .env\n+X=1\n*** End Patch"}), engine.Deny},
		{"unapproved MCP", call("mcp__slack__post", nil), call("mcp__slack__post", nil), engine.Approval},
		{"agent planning", call("TodoWrite", nil), call("update_plan", nil), engine.Allow},
		{"unknown tool", call("Mystery", nil), call("Mystery", nil), engine.Deny},
	}
	for _, c := range cases {
		cc := decide(t, e, normalize.ClaudeCode, c.claude, rt)
		cx := decide(t, e, normalize.Codex, c.codex, rt)
		if cc != c.want || cx != c.want {
			t.Errorf("%s: claude-code=%s codex=%s want=%s", c.name, cc, cx, c.want)
		}
	}
}

func TestPatchPaths(t *testing.T) {
	p := "*** Begin Patch\n*** Add File: a.txt\n+x\n*** Update File: b.go\n*** Move to: c/b.go\n*** Delete File: d.md\n*** End Patch"
	got := normalize.PatchPaths(p)
	want := []string{"a.txt", "b.go", "c/b.go", "d.md"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}
