package normalize

// Codex converts a Codex CLI PreToolUse payload into canonical actions.
// Codex uses the same tool names for shell ("Bash") and MCP calls; file edits arrive as "apply_patch".
func Codex(in HookInput, rt Runtime) []Action {
	return convert("codex", in, rt)
}
