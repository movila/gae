package main

import "testing"

// Doctor must find the program in a hook command however `gae agent configure` quoted it.
func TestHookProgram(t *testing.T) {
	for _, path := range []string{"/opt/gae", "/a b/gae", "/it's/gae", `/a "b" $HOME $(false) ; & \c/gae`} {
		got, checked := hookProgram("/repo", shellQuote(path)+" hook codex")
		if !checked || got != path {
			t.Errorf("%q: got %q, checked=%t", path, got, checked)
		}
	}
	if got, checked := hookProgram("/repo", `"$CLAUDE_PROJECT_DIR"/bin/gae hook claude-code`); !checked || got != "/repo/bin/gae" {
		t.Errorf("project dir: got %q, checked=%t", got, checked)
	}
	if _, checked := hookProgram("/repo", "$TOOLS/gae hook codex"); checked {
		t.Error("an unknown variable must be reported as not checked")
	}
}
