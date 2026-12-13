package parity

import (
	"context"
	"testing"

	"github.com/movila/gae/internal/config"
	"github.com/movila/gae/internal/engine"
	"github.com/movila/gae/internal/normalize"
)

// The desktop app's planning tool is classified like TodoWrite, by its exact name. Everything else
// on that server, and every other MCP tool, still needs approval. These cases follow the
// maintainer's acceptance criteria and were written before the change.
func TestPlanningToolClassification(t *testing.T) {
	cfg := config.Default()
	e, err := engine.New(context.Background(), "", cfg.Data())
	if err != nil {
		t.Fatal(err)
	}
	rt := normalize.Runtime{Config: cfg}

	for _, tc := range []struct {
		tool string
		want engine.Result
	}{
		{"mcp__ccd_turn__update_plan", engine.Allow},
		// Same server, different tool
		{"mcp__ccd_turn__delete", engine.Approval},
		{"mcp__ccd_turn__update_plan_and_run", engine.Approval},
		{"mcp__ccd_turn__update_plan__run", engine.Approval},
		{"mcp__ccd_turn__Update_Plan", engine.Approval},
		{"mcp__ccd_turn__update_plan ", engine.Approval},
		{"mcp__ccd_turn", engine.Approval},
		// Same tool name, different server
		{"mcp__other__update_plan", engine.Approval},
		{"mcp__ccd_turn_evil__update_plan", engine.Approval},
		{"mcp__CCD_TURN__update_plan", engine.Approval},
		// Sensitive operations
		{"mcp__ccd_pr__set_auto_merge", engine.Approval},
		{"mcp__ccd_session_mgmt__set_session_permission_mode", engine.Approval},
		{"mcp__ccd_session__start_session", engine.Approval},
		{"mcp__github__merge_pull_request", engine.Approval},
		{"mcp__slack__post", engine.Approval},
		{"mcp__db__run_sql", engine.Approval},
	} {
		if got := decide(t, e, normalize.ClaudeCode, call(tc.tool, nil), rt); got != tc.want {
			t.Errorf("claude-code %q: got %s, want %s", tc.tool, got, tc.want)
		}
	}

	// The exception belongs to the Claude Code adapter: Codex has no such tool, so a server using
	// that name there is an ordinary MCP server.
	if got := decide(t, e, normalize.Codex, call("mcp__ccd_turn__update_plan", nil), rt); got != engine.Approval {
		t.Errorf("codex: got %s, want approval", got)
	}

	// It is recorded as agent-internal with the full tool name, so logs still show what ran.
	a := normalize.ClaudeCode(call("mcp__ccd_turn__update_plan", nil), rt)
	if len(a) != 1 || a[0].Action.Type != "agent.internal" || a[0].Action.Tool != "mcp__ccd_turn__update_plan" {
		t.Errorf("recorded action: %+v", a)
	}
}
