package ci

import (
	"fmt"

	"github.com/gae-dev/gae/internal/engine"
	"github.com/gae-dev/gae/internal/evidence"
)

// Correlation summarizes what a session's PostToolUse entries say about execution.
type Correlation struct {
	// Executed is the number of distinct tool calls that ran (PostToolUse fired).
	Executed int `json:"executed,omitempty"`
	// ApprovalNotRun counts approval-class calls (GAE said "approval", or Codex raised a PermissionRequest)
	// that never ran. This is an inference: the call may have been declined, blocked by the adapter
	// (Codex PreToolUse cannot ask) or abandoned. No hook event records the person's answer.
	ApprovalNotRun int `json:"approval_not_run,omitempty"`
}

func permKey(e evidence.Entry) string { return e.TurnID + "\x00" + e.ToolName + "\x00" + e.InputDigest }

// Correlate compares what hooks decided with what ran. It only draws conclusions when the session
// has PostToolUse entries; without them the log says nothing about execution and nothing is inferred.
//
// Findings:
//   - a call ran although PreToolUse recorded deny for the same tool_use_id (hook failed open or was bypassed)
//   - a call ran although the PermissionRequest hook denied it
//   - a call ran with no PreToolUse entry for its tool_use_id (hook missing, disabled or untrusted)
func Correlate(file string, entries []evidence.Entry) ([]Finding, Correlation) {
	var c Correlation
	var fs []Finding
	pre := map[string][]evidence.Entry{}
	var perms []evidence.Entry
	ran := map[string]bool{} // permKey of executed calls
	executedIDs := map[string]bool{}
	hasPost := false

	for _, e := range entries {
		switch e.Hook {
		case "PreToolUse":
			if e.ToolUseID != "" {
				pre[e.ToolUseID] = append(pre[e.ToolUseID], e)
			}
		case "PermissionRequest":
			perms = append(perms, e)
		case "PostToolUse", "PostToolUseFailure":
			hasPost = true
			ran[permKey(e)] = true
		}
	}
	if !hasPost {
		return nil, c
	}
	seen := map[string]bool{}
	for _, e := range entries {
		if e.Hook != "PostToolUse" && e.Hook != "PostToolUseFailure" {
			continue
		}
		id := e.ToolUseID
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		executedIDs[id] = true
		ps := pre[id]
		if len(ps) == 0 {
			fs = append(fs, Finding{File: file, Message: fmt.Sprintf(
				"entry %d (%s) ran with no PreToolUse decision recorded (hook missing, disabled or untrusted?)", e.Seq, describe(e.Action.Action))})
			continue
		}
		for _, p := range ps {
			if p.Decision.Result == engine.Deny {
				fs = append(fs, Finding{File: file, Message: fmt.Sprintf(
					"entry %d (%s) ran although PreToolUse denied it (entry %d): the hook failed open or was bypassed",
					e.Seq, describe(e.Action.Action), p.Seq)})
				break
			}
		}
	}
	c.Executed = len(executedIDs)

	counted := map[string]bool{}
	permSeen := map[string]bool{}
	for _, p := range perms {
		permSeen[permKey(p)] = true
	}
	for _, p := range perms {
		k := permKey(p)
		if counted[k] {
			continue
		}
		counted[k] = true
		switch {
		case p.Decision.Result == engine.Deny && ran[k]:
			fs = append(fs, Finding{File: file, Message: fmt.Sprintf(
				"entry %d (%s) ran although the PermissionRequest hook denied it", p.Seq, describe(p.Action.Action))})
		case p.Decision.Result != engine.Deny && !ran[k]:
			c.ApprovalNotRun++
		}
	}
	// Approval-class PreToolUse entries are matched by call id. A call that also has a PermissionRequest
	// entry (Codex) is already counted above.
	byID := map[string]bool{}
	for _, es := range pre {
		for _, p := range es {
			id := p.ToolUseID
			if p.Decision.Result != engine.Approval || byID[id] || permSeen[permKey(p)] {
				continue
			}
			byID[id] = true
			if !executedIDs[id] {
				c.ApprovalNotRun++
			}
		}
	}
	return fs, c
}
