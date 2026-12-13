package main

import (
	"os"
	"testing"
)

func TestEvalRejectsPositionalArgumentsBeforeReadingInput(t *testing.T) {
	t.Chdir(t.TempDir())
	stdin, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stdin
	os.Stdin = stdin
	t.Cleanup(func() {
		os.Stdin = original
		stdin.Close()
	})

	for _, tc := range []struct {
		name string
		args []string
	}{
		{name: "stdin", args: []string{"stray.json"}},
		{name: "missing input file", args: []string{"-f", "missing.json", "stray.json"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := cmdEval(tc.args)
			if err == nil || err.Error() != `unexpected eval argument "stray.json"` {
				t.Fatalf("unexpected result: %v", err)
			}
		})
	}
}

func TestEvalAcceptsInputFileFlag(t *testing.T) {
	t.Chdir(t.TempDir())
	const path = "action.json"
	action := []byte(`{"action":{"type":"file.read","paths":["README.md"]}}`)
	if err := os.WriteFile(path, action, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := cmdEval([]string{"-f", path}); err != nil {
		t.Fatal(err)
	}
}
