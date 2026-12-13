// Package ci is the hard gate: it re-evaluates what a pull request changes using the same
// policies as the agent hooks, but in a channel the agent cannot influence.
package ci

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"

	"github.com/movila/gae/internal/engine"
	"github.com/movila/gae/internal/normalize"
)

// ChangedFiles lists paths changed between base and head (merge-base diff). Renames are split
// into a delete and an add so both paths are evaluated.
func ChangedFiles(dir, base, head string) ([]string, error) {
	cmd := exec.Command("git", "diff", "--name-only", "--no-renames", "-z", base+"..."+head)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		msg := ""
		if ee, ok := err.(*exec.ExitError); ok {
			msg = strings.TrimSpace(string(ee.Stderr))
		}
		return nil, fmt.Errorf("git diff %s...%s: %v %s", base, head, err, msg)
	}
	var files []string
	for _, f := range strings.Split(string(out), "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files, nil
}

// Review mirrors the fields we need from the GitHub "list reviews" API.
type Review struct {
	User  struct{ Login string } `json:"user"`
	State string                 `json:"state"`
}

func LoadReviews(path string) ([]Review, error) {
	if path == "" {
		return nil, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rs []Review
	if err := json.Unmarshal(b, &rs); err != nil {
		return nil, fmt.Errorf("reviews file: %w", err)
	}
	return rs, nil
}

// Approvers returns reviewers whose latest decisive review is an approval, excluding the author
// (self-approval is not human oversight). Reviews must be in chronological order, as GitHub returns them.
func Approvers(reviews []Review, author string) []string {
	latest := map[string]string{}
	for _, r := range reviews {
		login := strings.ToLower(r.User.Login)
		switch strings.ToUpper(r.State) {
		case "APPROVED", "CHANGES_REQUESTED", "DISMISSED":
			latest[login] = strings.ToUpper(r.State)
		}
	}
	var out []string
	for login, st := range latest {
		if st == "APPROVED" && login != strings.ToLower(author) {
			out = append(out, login)
		}
	}
	sort.Strings(out)
	return out
}

type FileResult struct {
	Path     string          `json:"path"`
	Decision engine.Decision `json:"decision"`
}

type Report struct {
	Files     []FileResult    `json:"files"`
	Denied    []FileResult    `json:"denied,omitempty"`
	NeedsOK   []FileResult    `json:"needs_approval,omitempty"`
	Approvers []string        `json:"approvers,omitempty"`
	Evidence  *EvidenceReport `json:"evidence,omitempty"`
	Pass      bool            `json:"pass"`
	Summary   string          `json:"summary"`

	allowApprovalWithoutReview bool
}

// Check evaluates every changed file. Deny always fails. Approval-class changes require a
// non-author review unless the trusted repository configuration opts out.
func Check(ctx context.Context, e *engine.Engine, rt normalize.Runtime, files []string, reviews []Review, author string) (Report, error) {
	var r Report
	r.allowApprovalWithoutReview = rt.Config != nil && rt.Config.Spec.CI.AllowApprovalWithoutReview
	for _, f := range files {
		d, err := e.Evaluate(ctx, normalize.FileChange(rt, f))
		if err != nil {
			return r, err
		}
		fr := FileResult{Path: f, Decision: d}
		r.Files = append(r.Files, fr)
		switch d.Result {
		case engine.Deny:
			r.Denied = append(r.Denied, fr)
		case engine.Approval:
			r.NeedsOK = append(r.NeedsOK, fr)
		}
	}
	r.Approvers = Approvers(reviews, author)
	r.finalize()
	return r, nil
}

// WithEvidence folds an evidence report into the result and recomputes pass/fail.
func (r Report) WithEvidence(ev EvidenceReport) Report {
	r.Evidence = &ev
	r.finalize()
	return r
}

func (r *Report) finalize() {
	needs := len(r.NeedsOK)
	findings := 0
	if r.Evidence != nil {
		needs += r.Evidence.ApprovalEntries
		findings = len(r.Evidence.Findings)
	}
	switch {
	case len(r.Denied) > 0:
		r.Pass, r.Summary = false, fmt.Sprintf("FAIL: %d file(s) violate policy", len(r.Denied))
	case findings > 0:
		r.Pass, r.Summary = false, fmt.Sprintf("FAIL: %d evidence problem(s)", findings)
	case needs > 0 && r.allowApprovalWithoutReview:
		r.Pass, r.Summary = true, fmt.Sprintf("PASS: %d approval-class item(s) reported; non-author review is disabled by repository policy", needs)
	case needs > 0 && len(r.Approvers) == 0:
		r.Pass, r.Summary = false, fmt.Sprintf("FAIL: %d change(s)/logged action(s) need approval and no reviewer other than the author has approved", needs)
	case needs > 0:
		r.Pass, r.Summary = true, fmt.Sprintf("PASS: approval-class items approved by %s", strings.Join(r.Approvers, ", "))
	default:
		r.Pass, r.Summary = true, fmt.Sprintf("PASS: %d changed file(s) satisfy policy", len(r.Files))
	}
}

// Markdown renders the report for logs and $GITHUB_STEP_SUMMARY.
func (r Report) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "### GAE gate: %s\n\n", r.Summary)
	for _, f := range append(append([]FileResult{}, r.Denied...), r.NeedsOK...) {
		fmt.Fprintf(&b, "- `%s` **%s**: %s\n", f.Path, f.Decision.Result, strings.Join(f.Decision.Reasons, "; "))
	}
	if r.Evidence != nil {
		fmt.Fprintf(&b, "\nEvidence: %d file(s), %d logged action(s), %d agent-authored commit(s)\n",
			r.Evidence.Files, r.Evidence.Entries, len(r.Evidence.AgentCommits))
		if r.Evidence.Executed > 0 {
			fmt.Fprintf(&b, "Executed: %d tool call(s) recorded as run; %d approval-class call(s) never ran (declined, blocked or abandoned: inferred)\n",
				r.Evidence.Executed, r.Evidence.ApprovalNotRun)
		}
		for f, who := range r.Evidence.Signers {
			fmt.Fprintf(&b, "- `%s` attested by %s\n", f, who)
		}
		for _, f := range r.Evidence.Findings {
			if f.File != "" {
				fmt.Fprintf(&b, "- `%s`: %s\n", f.File, f.Message)
			} else {
				fmt.Fprintf(&b, "- %s\n", f.Message)
			}
		}
	}
	return b.String()
}
