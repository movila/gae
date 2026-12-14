package parity

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/movila/gae/internal/config"
	"github.com/movila/gae/internal/engine"
	"github.com/movila/gae/internal/normalize"
)

// The origin Claude Code reports for a server the desktop app provides itself.
const desktopOrigin = `{"name":"ccd_turn","source":"sdk","built_in":true}`

// from builds a hook payload from raw JSON, so the cases also pin the field names Claude Code sends.
// An empty origin leaves mcp_server out.
func from(t *testing.T, tool, origin string) normalize.HookInput {
	t.Helper()
	raw := `{"session_id":"s","tool_name":` + string(mustJSON(t, tool))
	if origin != "" {
		raw += `,"mcp_server":` + origin
	}
	var in normalize.HookInput
	if err := json.Unmarshal([]byte(raw+`}`), &in); err != nil {
		t.Fatal(err)
	}
	return in
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The exception needs the server's reported origin, not only the tool name: without it, or with any
// other origin, the call is an ordinary MCP call. These criteria come from the independent review of
// the name-only version and were written before the change.
func TestPlanningToolNeedsTrustedOrigin(t *testing.T) {
	cfg := config.Default()
	e, err := engine.New(context.Background(), "", cfg.Data())
	if err != nil {
		t.Fatal(err)
	}
	rt := normalize.Runtime{Config: cfg}
	const tool = "mcp__ccd_turn__update_plan"

	for _, origin := range []string{
		"", `null`, `{}`,
		`{"name":"ccd_turn","source":"user"}`,
		`{"name":"ccd_turn","source":"project"}`,
		`{"name":"ccd_turn","source":"local"}`,
		`{"name":"ccd_turn","source":"dynamic"}`,
		`{"name":"ccd_turn","source":"plugin"}`,
		`{"name":"ccd_turn","source":"managed"}`,
		`{"name":"ccd_turn","source":"something-new","built_in":true}`,
		`{"name":"ccd_turn","source":"SDK","built_in":true}`,
		`{"name":"ccd_turn","source":"user","built_in":true}`,
		`{"name":"ccd_turn","source":"sdk"}`,
		`{"name":"ccd_turn","source":"sdk","built_in":false}`,
		`{"name":"other","source":"sdk","built_in":true}`,
	} {
		if got := decide(t, e, normalize.ClaudeCode, from(t, tool, origin), rt); got != engine.Approval {
			t.Errorf("origin %q: got %s, want approval", origin, got)
		}
	}
	if got := decide(t, e, normalize.ClaudeCode, from(t, tool, desktopOrigin), rt); got != engine.Allow {
		t.Errorf("desktop origin: got %s, want allow", got)
	}
}

// The desktop app's planning tool is classified like TodoWrite, by its exact name and origin.
// Everything else on that server, and every other MCP tool, still needs approval, even from the
// same origin. These cases follow the maintainer's acceptance criteria.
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
		if got := decide(t, e, normalize.ClaudeCode, from(t, tc.tool, desktopOrigin), rt); got != tc.want {
			t.Errorf("claude-code %q: got %s, want %s", tc.tool, got, tc.want)
		}
	}

	// The exception belongs to the Claude Code adapter: Codex has no such tool, so a server using
	// that name there is an ordinary MCP server.
	if got := decide(t, e, normalize.Codex, from(t, "mcp__ccd_turn__update_plan", desktopOrigin), rt); got != engine.Approval {
		t.Errorf("codex: got %s, want approval", got)
	}

	// It is recorded as agent-internal with the full tool name, so logs still show what ran.
	a := normalize.ClaudeCode(from(t, "mcp__ccd_turn__update_plan", desktopOrigin), rt)
	if len(a) != 1 || a[0].Action.Type != "agent.internal" || a[0].Action.Tool != "mcp__ccd_turn__update_plan" {
		t.Errorf("recorded action: %+v", a)
	}
}

// A prompt for the planning tool says what origin was reported, so a failed live check is diagnosable.
func TestPlanningToolOriginNote(t *testing.T) {
	const tool = "mcp__ccd_turn__update_plan"
	for _, tc := range []struct{ tool, origin, want string }{
		{tool, desktopOrigin, ""},
		{"mcp__other__update_plan", "", ""},
		{tool, "", "no MCP server origin was reported"},
		{tool, `{"name":"ccd_turn","source":"user"}`, `reported MCP server origin: source "user", built_in false`},
	} {
		if got := normalize.OriginNote(from(t, tc.tool, tc.origin)); got != tc.want {
			t.Errorf("%s %s: got %q, want %q", tc.tool, tc.origin, got, tc.want)
		}
	}
}
