package ci

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gae-dev/gae/internal/config"
	"github.com/gae-dev/gae/internal/engine"
	"github.com/gae-dev/gae/internal/evidence"
	"github.com/gae-dev/gae/internal/normalize"
)

func testEvidenceFiles(path string) []EvidenceFile {
	return []EvidenceFile{{Name: path, Path: path}}
}

func logged(t *testing.T, dir string, key []byte, path string, result engine.Result) string {
	t.Helper()
	cfg := config.Default()
	a := normalize.FileChange(normalize.Runtime{Config: cfg}, path)
	a.Execution.Channel = "local-agent"
	err := evidence.Append(dir, "s1", evidence.Entry{Hook: "PreToolUse", Action: a,
		Decision: engine.Decision{Result: result, Reasons: []string{"x"}}}, key)
	if err != nil {
		t.Fatal(err)
	}
	return evidence.SessionFile(dir, "s1")
}

func eng(t *testing.T) *engine.Engine {
	e, err := engine.New(context.Background(), "", config.Default().Data())
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestCleanEvidencePasses(t *testing.T) {
	f := logged(t, t.TempDir(), nil, "src/a.go", engine.Allow)
	r := CheckEvidence(context.Background(), eng(t), testEvidenceFiles(f), nil, []string{"abc1234"}, nil)
	if len(r.Findings) != 0 || r.Entries != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestLocalAllowThatCIDeniesIsCaught(t *testing.T) {
	// The agent's machine ran weakened policy and logged an allow for a secret write.
	f := logged(t, t.TempDir(), nil, ".env", engine.Allow)
	r := CheckEvidence(context.Background(), eng(t), testEvidenceFiles(f), nil, nil, nil)
	if len(r.Findings) != 1 || !strings.Contains(r.Findings[0].Message, "allowed on the agent's machine") {
		t.Fatalf("%+v", r)
	}
}

func TestLoggedDenyIsNotAFinding(t *testing.T) {
	f := logged(t, t.TempDir(), nil, ".env", engine.Deny)
	if r := CheckEvidence(context.Background(), eng(t), testEvidenceFiles(f), nil, nil, nil); len(r.Findings) != 0 {
		t.Fatalf("a blocked action is evidence the control worked: %+v", r)
	}
}

func TestAgentCommitsWithoutEvidenceFail(t *testing.T) {
	r := CheckEvidence(context.Background(), eng(t), nil, nil, []string{"abc1234"}, nil)
	if len(r.Findings) != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestTamperedEvidenceFails(t *testing.T) {
	f := logged(t, t.TempDir(), nil, "src/a.go", engine.Allow)
	b, _ := os.ReadFile(f)
	os.WriteFile(f, []byte(strings.Replace(string(b), "src/a.go", "src/b.go", 1)), 0o644)
	if r := CheckEvidence(context.Background(), eng(t), testEvidenceFiles(f), nil, nil, nil); len(r.Findings) != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestSignedEvidenceRequiredWhenKeyPresent(t *testing.T) {
	f := logged(t, t.TempDir(), nil, "src/a.go", engine.Allow) // agent produced an unsigned log
	if r := CheckEvidence(context.Background(), eng(t), testEvidenceFiles(f), []byte("ci-key"), nil, nil); len(r.Findings) != 1 {
		t.Fatalf("%+v", r)
	}
	g := logged(t, t.TempDir(), []byte("ci-key"), "src/a.go", engine.Allow)
	if r := CheckEvidence(context.Background(), eng(t), testEvidenceFiles(g), []byte("ci-key"), nil, nil); len(r.Findings) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestApprovalClassEvidenceNeedsReviewer(t *testing.T) {
	f := logged(t, t.TempDir(), nil, "gae.yaml", engine.Allow) // local-agent write is a deny now; use approval entry
	_ = f
	cfg := config.Default()
	a := normalize.FileChange(normalize.Runtime{Config: cfg}, "x")
	a.Action = normalize.Body{Type: "git.pr.merge", Command: "gh pr merge 3"}
	a.Execution.Channel = "local-agent"
	dir := t.TempDir()
	evidence.Append(dir, "s2", evidence.Entry{Hook: "PreToolUse", Action: a,
		Decision: engine.Decision{Result: engine.Approval, Reasons: []string{"merge"}}}, nil)
	ev := CheckEvidence(context.Background(), eng(t), testEvidenceFiles(evidence.SessionFile(dir, "s2")), nil, nil, nil)
	if ev.ApprovalEntries != 1 || len(ev.Findings) != 0 {
		t.Fatalf("%+v", ev)
	}
	base := Report{}.WithEvidence(ev)
	if base.Pass {
		t.Fatal("approval-class evidence must need a non-author reviewer")
	}
	base.Approvers = []string{"bob"}
	base.finalize()
	if !base.Pass {
		t.Fatalf("should pass once approved: %s", base.Summary)
	}
}

func TestAgentCommitDetection(t *testing.T) {
	dir := repoWith(t, map[string]string{"a.go": "x"})
	// amend the commit message to carry an agent trailer
	git(t, dir, "commit", "-q", "--amend", "-m", "feat\n\nCo-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>")
	got, err := AgentCommits(dir, "main", "feature", config.DefaultAgentPatterns)
	if err != nil || len(got) != 1 {
		t.Fatalf("got %v err=%v", got, err)
	}
	none, _ := AgentCommits(dir, "main", "main", config.DefaultAgentPatterns)
	if len(none) != 0 {
		t.Fatalf("%v", none)
	}
	_ = filepath.Join
}

func TestAttestationRejectionIsAFindingAndSkipsTrust(t *testing.T) {
	f := logged(t, t.TempDir(), nil, "src/a.go", engine.Allow)
	reject := func(string) (string, error) { return "", fmt.Errorf("no attestation bundle") }
	r := CheckEvidence(context.Background(), eng(t), testEvidenceFiles(f), nil, nil, reject)
	if len(r.Findings) != 1 || !strings.Contains(r.Findings[0].Message, "attestation") || r.Entries != 0 {
		t.Fatalf("unattested evidence must not be trusted or counted: %+v", r)
	}
	accept := func(string) (string, error) { return "dev@example.com", nil }
	r = CheckEvidence(context.Background(), eng(t), testEvidenceFiles(f), nil, nil, accept)
	if len(r.Findings) != 0 || r.Signers[f] != "dev@example.com" {
		t.Fatalf("%+v", r)
	}
}
