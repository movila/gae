package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestResolveLinkedWorktree(t *testing.T) {
	primary := t.TempDir()
	runGit(t, primary, "init", "-q", "-b", "main")
	runGit(t, primary, "commit", "-q", "--allow-empty", "-m", "baseline")
	linked := filepath.Join(t.TempDir(), "linked workspace")
	runGit(t, primary, "worktree", "add", "-qb", "feature/task", linked)
	runGit(t, linked, "tag", "feature/task")
	nested := filepath.Join(linked, "src", "nested")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}

	ws, err := Resolve(nested)
	if err != nil {
		t.Fatal(err)
	}
	wantRoot, err := filepath.EvalSymlinks(linked)
	if err != nil {
		t.Fatal(err)
	}
	if !ws.IsGit || ws.Root != wantRoot {
		t.Fatalf("workspace = %+v, want linked checkout %q", ws, wantRoot)
	}
	branch, commit, err := ws.Head()
	if err != nil || branch != "feature/task" || len(commit) < 40 {
		t.Fatalf("Head() = %q, %q, %v", branch, commit, err)
	}

	runGit(t, linked, "switch", "--detach", "-q", commit)
	branch, detachedCommit, err := ws.Head()
	if err != nil || branch != "" || detachedCommit != commit {
		t.Fatalf("detached Head() = %q, %q, %v", branch, detachedCommit, err)
	}
}

func TestResolveStandaloneAndInvalidCheckout(t *testing.T) {
	dir := t.TempDir()
	ws, err := Resolve(dir)
	if err != nil || ws.IsGit || ws.Root != ws.Directory {
		t.Fatalf("standalone workspace = %+v, %v", ws, err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git"), []byte("gitdir: missing\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(dir); err == nil {
		t.Fatal("expected Git metadata error")
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{
		"-c", "user.name=Workspace fixture",
		"-c", "user.email=fixture@example.invalid",
		"-c", "commit.gpgsign=false",
	}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}
