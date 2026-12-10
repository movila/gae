package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/movila/gae/internal/workspace"
)

func TestFindExportLogsPreservesLegacySource(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "nested")
	ws := workspace.Workspace{Root: root, Directory: nested, IsGit: true}

	makeLog := func(dir, session string) string {
		t.Helper()
		dir = filepath.Join(dir, ".gae", "sessions")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, session+".jsonl")
		if err := os.WriteFile(path, []byte("routing fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	rootLog := makeLog(root, "current")
	makeLog(root, "shared")
	legacyLog := makeLog(nested, "shared")

	for _, tc := range []struct {
		session    string
		wantFile   string
		wantOrigin string
	}{
		{session: "current", wantFile: rootLog, wantOrigin: root},
		{session: "shared", wantFile: legacyLog, wantOrigin: nested},
		{wantFile: legacyLog, wantOrigin: nested},
	} {
		files, origin, err := findExportLogs(ws, tc.session)
		if err != nil || origin != tc.wantOrigin || len(files) != 1 || files[0] != tc.wantFile {
			t.Fatalf("findExportLogs(%q) = %v, %q, %v", tc.session, files, origin, err)
		}
	}
}
