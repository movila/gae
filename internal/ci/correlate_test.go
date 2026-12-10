package ci

import (
	"strings"
	"testing"

	"github.com/gae-dev/gae/internal/engine"
	"github.com/gae-dev/gae/internal/evidence"
)

func mk(hook, id, turn, digest string, res engine.Result, seq int) evidence.Entry {
	return evidence.Entry{Seq: seq, Hook: hook, ToolUseID: id, TurnID: turn, ToolName: "Bash", InputDigest: digest,
		Decision: engine.Decision{Result: res}}
}

func has(fs []Finding, sub string) bool {
	for _, f := range fs {
		if strings.Contains(f.Message, sub) {
			return true
		}
	}
	return false
}

func TestNoPostEntriesMeansNoConclusions(t *testing.T) {
	es := []evidence.Entry{mk("PreToolUse", "c1", "t1", "d1", engine.Deny, 1), mk("PermissionRequest", "", "t1", "d2", engine.Approval, 2)}
	fs, c := Correlate("f", es)
	if len(fs) != 0 || c.Executed != 0 || c.ApprovalNotRun != 0 {
		t.Fatalf("a log without PostToolUse says nothing about execution: %+v %+v", fs, c)
	}
}

func TestAllowedThenExecutedIsClean(t *testing.T) {
	es := []evidence.Entry{mk("PreToolUse", "c1", "t1", "d1", engine.Allow, 1), mk("PostToolUse", "c1", "t1", "d1", engine.Allow, 2)}
	fs, c := Correlate("f", es)
	if len(fs) != 0 || c.Executed != 1 {
		t.Fatalf("%+v %+v", fs, c)
	}
}

func TestExecutedDespitePreToolUseDeny(t *testing.T) {
	es := []evidence.Entry{mk("PreToolUse", "c1", "t1", "d1", engine.Deny, 1), mk("PostToolUse", "c1", "t1", "d1", engine.Deny, 2)}
	fs, _ := Correlate("f", es)
	if !has(fs, "ran although PreToolUse denied") {
		t.Fatalf("%+v", fs)
	}
}

func TestExecutedWithoutPreDecision(t *testing.T) {
	es := []evidence.Entry{mk("PostToolUse", "c9", "t1", "d1", engine.Allow, 1)}
	fs, _ := Correlate("f", es)
	if !has(fs, "no PreToolUse decision recorded") {
		t.Fatalf("%+v", fs)
	}
}

func TestChainedCommandCountsAsOneCall(t *testing.T) {
	// "a && b" yields two actions (two entries) under one tool_use_id.
	es := []evidence.Entry{
		mk("PreToolUse", "c1", "t1", "d1", engine.Allow, 1), mk("PreToolUse", "c1", "t1", "d1", engine.Allow, 2),
		mk("PostToolUse", "c1", "t1", "d1", engine.Allow, 3), mk("PostToolUse", "c1", "t1", "d1", engine.Allow, 4),
	}
	fs, c := Correlate("f", es)
	if len(fs) != 0 || c.Executed != 1 {
		t.Fatalf("%+v %+v", fs, c)
	}
}

func TestPromptedAndRunVersusApprovalNotRun(t *testing.T) {
	es := []evidence.Entry{
		// call A: prompted, then ran (approved or auto-approved)
		mk("PreToolUse", "a", "t1", "dA", engine.Allow, 1), mk("PermissionRequest", "", "t1", "dA", engine.Approval, 2), mk("PostToolUse", "a", "t1", "dA", engine.Allow, 3),
		// call B: prompted, never ran (inferred declined)
		mk("PreToolUse", "b", "t1", "dB", engine.Allow, 4), mk("PermissionRequest", "", "t1", "dB", engine.Approval, 5),
	}
	fs, c := Correlate("f", es)
	if len(fs) != 0 || c.Executed != 1 || c.ApprovalNotRun != 1 {
		t.Fatalf("%+v %+v", fs, c)
	}
}

func TestRanAfterPermissionRequestDeny(t *testing.T) {
	es := []evidence.Entry{
		mk("PreToolUse", "a", "t1", "dA", engine.Allow, 1), mk("PermissionRequest", "", "t1", "dA", engine.Deny, 2), mk("PostToolUse", "a", "t1", "dA", engine.Allow, 3),
	}
	fs, _ := Correlate("f", es)
	if !has(fs, "PermissionRequest hook denied") {
		t.Fatalf("%+v", fs)
	}
}

func TestSameCommandInDifferentTurnsIsNotConfused(t *testing.T) {
	es := []evidence.Entry{
		mk("PermissionRequest", "", "t1", "d", engine.Approval, 1),                                            // turn 1: prompted, not run
		mk("PreToolUse", "x", "t2", "d", engine.Allow, 2), mk("PostToolUse", "x", "t2", "d", engine.Allow, 3), // turn 2: ran
	}
	_, c := Correlate("f", es)
	if c.ApprovalNotRun != 1 {
		t.Fatalf("%+v", c)
	}
}

func TestClaudeCodeAskedThenDeclinedOrRan(t *testing.T) {
	// Claude Code: GAE returns "ask" in PreToolUse, so the approval decision carries the call id.
	es := []evidence.Entry{
		mk("PreToolUse", "m1", "", "dM1", engine.Approval, 1), mk("PostToolUse", "m1", "", "dM1", engine.Approval, 2), // asked, ran
		mk("PreToolUse", "m2", "", "dM2", engine.Approval, 3), // asked, never ran
		mk("PreToolUse", "ok", "", "dOK", engine.Allow, 4), mk("PostToolUse", "ok", "", "dOK", engine.Allow, 5),
	}
	fs, c := Correlate("f", es)
	if len(fs) != 0 || c.Executed != 2 || c.ApprovalNotRun != 1 {
		t.Fatalf("%+v %+v", fs, c)
	}
}

func TestFailedRunCountsAsExecuted(t *testing.T) {
	// A Bash call that exits non-zero arrives as PostToolUseFailure. It still ran, so it must not look blocked.
	es := []evidence.Entry{mk("PreToolUse", "f1", "", "d", engine.Approval, 1), mk("PostToolUseFailure", "f1", "", "d", engine.Approval, 2)}
	fs, c := Correlate("f", es)
	if len(fs) != 0 || c.Executed != 1 || c.ApprovalNotRun != 0 {
		t.Fatalf("%+v %+v", fs, c)
	}
	deny := []evidence.Entry{mk("PreToolUse", "f2", "", "d", engine.Deny, 1), mk("PostToolUseFailure", "f2", "", "d", engine.Deny, 2)}
	if fs, _ := Correlate("f", deny); !has(fs, "ran although PreToolUse denied") {
		t.Fatalf("a denied call that ran and failed is still a bypass: %+v", fs)
	}
}

func TestCodexApprovalNotDoubleCounted(t *testing.T) {
	// Codex defer mode: PreToolUse approval (silent) plus a PermissionRequest entry for the same call.
	pre := mk("PreToolUse", "c1", "t1", "d", engine.Approval, 1)
	perm := mk("PermissionRequest", "", "t1", "d", engine.Approval, 2)
	other := mk("PostToolUse", "z", "t1", "dz", engine.Allow, 3)
	_, c := Correlate("f", []evidence.Entry{pre, perm, other})
	if c.ApprovalNotRun != 1 {
		t.Fatalf("one call, one count: %+v", c)
	}
}
