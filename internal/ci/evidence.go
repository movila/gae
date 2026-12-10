package ci

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strings"

	"github.com/gae-dev/gae/internal/engine"
	"github.com/gae-dev/gae/internal/evidence"
	"github.com/gae-dev/gae/internal/normalize"
)

// AgentCommits returns the short SHAs of commits in base..head whose message matches any pattern.
func AgentCommits(dir, base, head string, patterns []string) ([]string, error) {
	var res []*regexp.Regexp
	for _, p := range patterns {
		re, err := regexp.Compile(p)
		if err != nil {
			return nil, fmt.Errorf("agentCommitPatterns %q: %w", p, err)
		}
		res = append(res, re)
	}
	cmd := exec.Command("git", "log", "--format=%h%x00%B%x01", base+".."+head)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git log %s..%s: %w", base, head, err)
	}
	var shas []string
	for _, rec := range strings.Split(string(out), "\x01") {
		sha, msg, ok := strings.Cut(strings.TrimLeft(rec, "\n"), "\x00")
		if !ok {
			continue
		}
		for _, re := range res {
			if re.MatchString(msg) {
				shas = append(shas, sha)
				break
			}
		}
	}
	return shas, nil
}

// Finding is one problem found while checking evidence.
type Finding struct {
	File    string `json:"file,omitempty"`
	Message string `json:"message"`
}

// EvidenceReport summarizes the evidence checks.
type EvidenceReport struct {
	Files          int       `json:"files"`
	Entries        int       `json:"entries"`
	AgentCommits   []string  `json:"agent_commits,omitempty"`
	Findings       []Finding `json:"findings,omitempty"`
	Executed       int       `json:"executed,omitempty"`
	ApprovalNotRun int       `json:"approval_not_run,omitempty"`
	// Signers maps evidence file to the identity that attested it.
	Signers map[string]string `json:"signers,omitempty"`
	// ApprovalEntries counts logged actions that were (or now are) approval-class.
	ApprovalEntries int `json:"approval_entries,omitempty"`
}

// CheckEvidence verifies each evidence file and re-evaluates every logged action with the CI's
// policy. The agent's own machine may have run weaker or tampered policy; CI does not trust its verdicts.
//
//   - broken chain / bad hash / downgrade from HMAC -> finding
//   - logged "allow" that current policy no longer allows -> finding
//   - agent-authored commits but no evidence at all -> finding
//
// verify, when non-nil, must also attest each file (Sigstore); a file it rejects is a finding.
func CheckEvidence(ctx context.Context, e *engine.Engine, files []EvidenceFile, key []byte, agentCommits []string, verify func(file string) (string, error)) EvidenceReport {
	r := EvidenceReport{Files: len(files), AgentCommits: agentCommits}
	if len(agentCommits) > 0 && len(files) == 0 {
		r.Findings = append(r.Findings, Finding{Message: fmt.Sprintf(
			"%d agent-authored commit(s) (%s) but no evidence files; run 'gae evidence export' and commit the result",
			len(agentCommits), strings.Join(agentCommits, ", "))})
	}
	for _, file := range files {
		f := file.Name
		if verify != nil {
			signer, err := verify(file.Path)
			if err != nil {
				r.Findings = append(r.Findings, Finding{File: f, Message: "attestation: " + strings.ReplaceAll(err.Error(), file.Path, f)})
				continue
			}
			if r.Signers == nil {
				r.Signers = map[string]string{}
			}
			r.Signers[f] = signer
		}
		entries, err := evidence.Verify(file.Path, key)
		if err != nil {
			r.Findings = append(r.Findings, Finding{File: f, Message: strings.ReplaceAll(err.Error(), file.Path, f)})
			continue
		}
		cf, cc := Correlate(f, entries)
		r.Findings = append(r.Findings, cf...)
		r.Executed += cc.Executed
		r.ApprovalNotRun += cc.ApprovalNotRun
		for _, en := range entries {
			r.Entries++
			now, err := e.Evaluate(ctx, en.Action)
			if err != nil {
				r.Findings = append(r.Findings, Finding{File: f, Message: fmt.Sprintf("entry %d: cannot re-evaluate: %v", en.Seq, err)})
				continue
			}
			if (en.Hook == "PostToolUse" || en.Hook == "PostToolUseFailure") && now.Result == engine.Deny {
				r.Findings = append(r.Findings, Finding{File: f, Message: fmt.Sprintf(
					"entry %d (%s) was executed but policy denies it: %s", en.Seq, describe(en.Action.Action), strings.Join(now.Reasons, "; "))})
				continue
			}
			if en.Decision.Result == engine.Allow && now.Result != engine.Allow {
				r.Findings = append(r.Findings, Finding{File: f, Message: fmt.Sprintf(
					"entry %d (%s) was allowed on the agent's machine but policy now says %s: %s",
					en.Seq, describe(en.Action.Action), now.Result, strings.Join(now.Reasons, "; "))})
			}
			if en.Decision.Result == engine.Approval || now.Result == engine.Approval {
				r.ApprovalEntries++
			}
		}
	}
	return r
}

func describe(b normalize.Body) string {
	switch {
	case b.Command != "":
		return b.Type + ": " + b.Command
	case len(b.Paths) > 0:
		return b.Type + ": " + strings.Join(b.Paths, ",")
	}
	return b.Type
}
