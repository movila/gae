package ci

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/movila/gae/internal/config"
	"github.com/movila/gae/internal/engine"
	"github.com/movila/gae/internal/normalize"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// repoWith creates a repo whose "feature" branch adds the given files on top of "main".
func repoWith(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(dir, "README.md"), []byte("hi"), 0o644)
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "base")
	git(t, dir, "checkout", "-q", "-b", "feature")
	for p, c := range files {
		full := filepath.Join(dir, p)
		os.MkdirAll(filepath.Dir(full), 0o755)
		os.WriteFile(full, []byte(c), 0o644)
	}
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "change")
	return dir
}

func run(t *testing.T, files map[string]string, reviews []Review) Report {
	t.Helper()
	dir := repoWith(t, files)
	changed, err := ChangedFiles(dir, "main", "feature")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	e, err := engine.New(context.Background(), "", cfg.Data())
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Check(context.Background(), e, normalize.Runtime{Config: cfg}, changed, reviews, "alice")
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func rev(login, state string) Review {
	var r Review
	r.User.Login, r.State = login, state
	return r
}

func TestOrdinaryChangePassesWithoutReview(t *testing.T) {
	if r := run(t, map[string]string{"src/a.go": "x", "main.tf": "y"}, nil); !r.Pass {
		t.Fatalf("want pass: %s", r.Summary)
	}
}

func TestCommittedSecretFails(t *testing.T) {
	r := run(t, map[string]string{".env": "K=1", "src/a.go": "x"}, []Review{rev("bob", "APPROVED")})
	if r.Pass || len(r.Denied) != 1 || r.Denied[0].Path != ".env" {
		t.Fatalf("want fail on .env, approval must not override deny: %+v", r)
	}
}

func TestGovernanceChangeNeedsHumanApproval(t *testing.T) {
	files := map[string]string{"gae.yaml": "kind: x"}
	cases := []struct {
		name    string
		reviews []Review
		pass    bool
	}{
		{"no reviews", nil, false},
		{"self approval", []Review{rev("alice", "APPROVED")}, false},
		{"comment only", []Review{rev("bob", "COMMENTED")}, false},
		{"other approves", []Review{rev("bob", "APPROVED")}, true},
		{"approval then changes requested", []Review{rev("bob", "APPROVED"), rev("bob", "CHANGES_REQUESTED")}, false},
		{"changes requested then approved", []Review{rev("bob", "CHANGES_REQUESTED"), rev("bob", "APPROVED")}, true},
		{"approval dismissed", []Review{rev("bob", "APPROVED"), rev("bob", "DISMISSED")}, false},
		{"login case differs from author", []Review{rev("Alice", "APPROVED")}, false},
	}
	for _, c := range cases {
		if r := run(t, files, c.reviews); r.Pass != c.pass {
			t.Errorf("%s: pass=%v want %v (%s)", c.name, r.Pass, c.pass, r.Summary)
		}
	}
}

func TestGateWorkflowChangeNeedsApproval(t *testing.T) {
	r := run(t, map[string]string{".github/workflows/gae-gate.yml": "on: pull_request"}, nil)
	if r.Pass || len(r.NeedsOK) != 1 {
		t.Fatalf("editing the gate itself must need approval: %+v", r)
	}
}

func TestRepositoryCanReportApprovalWithoutRequiringReview(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, config.FileName),
		[]byte("spec:\n  ci:\n    allowApprovalWithoutReview: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	e, err := engine.New(ctx, "", cfg.Data())
	if err != nil {
		t.Fatal(err)
	}
	rt := normalize.Runtime{Config: cfg}
	r, err := Check(ctx, e, rt, []string{"gae.yaml"}, nil, "alice")
	if err != nil || !r.Pass || len(r.NeedsOK) != 1 || len(r.Approvers) != 0 {
		t.Fatalf("approval finding should stay visible and pass without review: %+v, %v", r, err)
	}
	r = r.WithEvidence(EvidenceReport{ApprovalEntries: 2})
	if !r.Pass || r.Evidence.ApprovalEntries != 2 {
		t.Fatalf("approval-class evidence should stay visible and pass without review: %+v", r)
	}
	r = r.WithEvidence(EvidenceReport{ApprovalEntries: 2, Findings: []Finding{{Message: "missing required evidence"}}})
	if r.Pass {
		t.Fatalf("evidence failures must still block: %+v", r)
	}
	r, err = Check(ctx, e, rt, []string{"gae.yaml", "fixtures/.ssh/placeholder.txt"}, nil, "alice")
	if err != nil || r.Pass || len(r.Denied) != 1 {
		t.Fatalf("policy denials must still block: %+v, %v", r, err)
	}
}

func TestBadBaseRefErrors(t *testing.T) {
	dir := repoWith(t, map[string]string{"a": "b"})
	if _, err := ChangedFiles(dir, "nope", "feature"); err == nil {
		t.Fatal("expected error for unknown base ref (gate must fail closed)")
	}
}
