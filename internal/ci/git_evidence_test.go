package ci

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStageEvidenceUsesCandidateCommit(t *testing.T) {
	const log = "gae-evidence/session.jsonl"
	dir := repoWith(t, map[string]string{log: "candidate log", log + ".bundle": "candidate bundle"})
	git(t, dir, "checkout", "-q", "main")

	files, err := StageEvidence(dir, "feature", "gae-evidence", t.TempDir(), []string{log}, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Name != log {
		t.Fatalf("unexpected evidence files: %+v", files)
	}
	for path, want := range map[string]string{files[0].Path: "candidate log", files[0].Path + ".bundle": "candidate bundle"} {
		content, err := os.ReadFile(path)
		if err != nil || string(content) != want {
			t.Fatalf("staged %q: got %q, %v, want %q", path, content, err, want)
		}
	}
}

func TestStageEvidenceRejectsSymlinks(t *testing.T) {
	const log = "gae-evidence/session.jsonl"
	dir := repoWith(t, map[string]string{log: "candidate log"})
	link := filepath.Join(dir, log)
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../README.md", link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	git(t, dir, "add", "--", log)
	git(t, dir, "commit", "-q", "-m", "Replace evidence with a symlink")

	if _, err := StageEvidence(dir, "feature", "gae-evidence", t.TempDir(), []string{log}, false); err == nil {
		t.Fatal("expected the candidate symlink to be rejected")
	}
}
