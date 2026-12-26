package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// Agents run hook commands through a shell. An unquoted path with a space exits 127, which Claude Code
// treats as a non-blocking error, so the tool call would run without a policy check.
func TestHookCommandsRunFromAwkwardPaths(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as a stand-in binary")
	}
	for _, name := range []string{"plain", "with space", "it's", `a "b" $HOME $(false) ; & \c`} {
		dir := filepath.Join(t.TempDir(), name)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		exe := filepath.Join(dir, "gae")
		if err := os.WriteFile(exe, []byte("#!/bin/sh\necho \"$@\"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		for _, agent := range []string{"claude-code", "codex"} {
			hooks := map[string]any{}
			setHooks(hooks, agent, exe, agent == "codex")
			if len(hooks) == 0 {
				t.Fatalf("%s: no hooks installed", agent)
			}
			for event, v := range hooks {
				command := v.([]any)[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)["command"].(string)
				out, err := exec.Command("sh", "-c", command).CombinedOutput()
				if err != nil || len(out) < 5 || string(out[:5]) != "hook " {
					t.Errorf("%s %s in %q: err=%v output=%q", agent, event, name, err, out)
				}
			}
		}
	}
}
