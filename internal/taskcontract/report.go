package taskcontract

import (
	"encoding/hex"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/movila/gae/internal/ci"
)

// WriteReport prints an advisory assessment. The snapshot supplies declarations,
// and only local Git state supplies the paths and revisions being assessed.
func WriteReport(out io.Writer, source io.Reader, root, head, taskID string) {
	s, err := readSnapshot(source)
	if err != nil {
		fmt.Fprintf(out, "Task contract unverified (%s)\n", err)
		return
	}
	repository, pr, ok := s.reference()
	if !ok {
		fmt.Fprintln(out, "Task contract unverified (invalid GitHub issue or PR reference)")
		return
	}
	remote := gitValue(root, "config", "--get", "remote.origin.url")
	if !strings.EqualFold(repository, originRepository(remote)) {
		fmt.Fprintln(out, "Task contract unverified (snapshot repository differs from origin or origin is unavailable)")
		return
	}
	id := s.taskID(repository)
	fmt.Fprintf(out, "Task contract %s (local snapshot)\n", id)
	if taskID != "" && taskID != id {
		fmt.Fprintf(out, "  correlation warning: GAE_TASK_ID %q differs from snapshot ID %q\n", taskID, id)
	}
	metadata, sections := parseBody(s.Body)
	objective := sections["Objective"]
	objectiveLabel := "Objective (snapshot section)"
	if objective.count == 0 {
		objective = field{value: s.Title, count: 1}
		objectiveLabel = "Objective (GitHub title)"
	}
	describe(out, objectiveLabel, objective, "undeclared")
	driver := metadata["Task driver"]
	driverLabel := "Driver (task handoff)"
	if driver.count == 0 && len(s.Assignees) == 1 {
		driver = field{value: s.Assignees[0].Login, count: 1}
		driverLabel = "Driver (sole GitHub assignee)"
	}
	describe(out, driverLabel, driver, "unverified (no explicit driver or sole assignee)")
	start := metadata["Starting commit"]
	if value := start.text(); start.count < 2 &&
		(!commitID(value, len(head)) || gitValue(root, "cat-file", "-t", value) != "commit") {
		fmt.Fprintln(out, "  Starting commit: unverified (expected a full local commit ID)")
	} else {
		describe(out, "Starting commit (task handoff)", start, "undeclared")
	}
	describe(out, "Dependencies (task handoff)", metadata["Dependencies"], "undeclared")
	describe(out, "Constraints (task handoff)", metadata["Constraints"], "undeclared")
	describe(out, "Acceptance criteria (declared text)", sections["Acceptance criteria"], "undeclared")
	describe(out, "Verification (declared text)", sections["Verification"], "undeclared")
	reportScope(out, root, head, s, pr, metadata["Write scope"])
}

func describe(out io.Writer, label string, f field, empty string) {
	switch {
	case f.count > 1:
		fmt.Fprintf(out, "  %s: unverified (duplicate declarations)\n", label)
	case f.text() == "":
		fmt.Fprintf(out, "  %s: %s\n", label, empty)
	default:
		fmt.Fprintf(out, "  %s: %q\n", label, f.text())
	}
}

func reportScope(out io.Writer, root, head string, s snapshot, pr bool, declaration field) {
	scope, valid := parseScope(declaration.text())
	if !valid {
		fmt.Fprintln(out, "  Scope unverified (expected one declaration of repository-relative paths)")
		return
	}
	fmt.Fprintf(out, "  Declared write scope: %q\n", scope)
	base := gitValue(root, "rev-parse", "--verify", "refs/remotes/origin/main^{commit}")
	if base == "" || head == "" {
		fmt.Fprintln(out, "  Scope unverified (local origin/main base or candidate head is unavailable)")
		return
	}
	fmt.Fprintf(out, "  Scope base %s, candidate %s\n", base, head)
	if pr && (s.BaseRefName != "main" || s.BaseRefOID != base) {
		fmt.Fprintln(out, "  Scope unverified (PR base differs from local origin/main)")
		return
	}
	if pr && s.HeadRefOID != head {
		fmt.Fprintln(out, "  Scope unverified (PR head differs from checkout)")
		return
	}
	changed, err := ci.ChangedFiles(root, base, head)
	if err != nil {
		fmt.Fprintln(out, "  Scope unverified (could not compare base and candidate)")
		return
	}
	if len(changed) == 0 {
		fmt.Fprintln(out, "  Scope: no committed changes")
		return
	}
	outside := 0
	for _, name := range changed {
		if !inScope(name, scope) {
			fmt.Fprintf(out, "  Scope warning: %q is outside declared scope\n", name)
			outside++
		}
	}
	if outside == 0 {
		fmt.Fprintf(out, "  Scope: %d committed path(s) within declared scope\n", len(changed))
	}
}

func inScope(name string, scope []string) bool {
	for _, pattern := range scope {
		if name == pattern || (strings.HasSuffix(pattern, "/") && strings.HasPrefix(name, pattern)) {
			return true
		}
	}
	return false
}

func gitValue(root string, args ...string) string {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func commitID(value string, length int) bool {
	if (length != 40 && length != 64) || len(value) != length {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}
