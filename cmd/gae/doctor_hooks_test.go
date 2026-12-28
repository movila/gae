package main

import "testing"

// Doctor must find the program in a hook command however `gae agent configure` quoted it.
func TestHookProgram(t *testing.T) {
	for _, path := range []string{"/opt/gae", "/a b/gae", "/it's/gae", `/a "b" $HOME $(false) ; & \c/gae`} {
		got, args, checked := hookProgram("/repo", shellQuote(path)+" hook codex")
		if !checked || got != path || !hookArgs("codex").MatchString(args) {
			t.Errorf("%q: got %q, checked=%t", path, got, checked)
		}
	}
	if got, _, checked := hookProgram("/repo", `"$CLAUDE_PROJECT_DIR"/bin/gae hook claude-code`); !checked || got != "/repo/bin/gae" {
		t.Errorf("project dir: got %q, checked=%t", got, checked)
	}
	if _, _, checked := hookProgram("/repo", "$TOOLS/gae hook codex"); checked {
		t.Error("an unknown variable must be reported as not checked")
	}
	for _, command := range []string{"gae hook codex || true", "gae hook codex; true", "gae x hook codex"} {
		if _, args, _ := hookProgram("/repo", command); hookArgs("codex").MatchString(args) {
			t.Errorf("%q must not pass as the configured hook", command)
		}
	}
}
