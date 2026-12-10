package ci

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gae-dev/gae/internal/attest"
)

// EvidenceFile pairs the Git path shown in reports with a private staged copy.
type EvidenceFile struct {
	Name string
	Path string
}

// StageEvidence copies changed evidence and its bundles from the candidate commit.
// The caller owns stagingDir and removes it after verification.
func StageEvidence(repo, head, evidenceDir, stagingDir string, changed []string, withBundles bool) ([]EvidenceFile, error) {
	prefix := strings.TrimSuffix(evidenceDir, "/") + "/"
	var files []EvidenceFile
	for _, name := range changed {
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		// Give staged files independent names so PR paths are never used as destination paths.
		path := filepath.Join(stagingDir, fmt.Sprintf("%d.jsonl", len(files)))
		present, err := stageBlob(repo, head, name, path)
		if err != nil {
			return nil, err
		}
		if !present {
			continue // a deleted log is not evidence for this PR
		}
		if withBundles {
			if _, err := stageBlob(repo, head, attest.BundlePath(name), attest.BundlePath(path)); err != nil {
				return nil, err
			}
		}
		files = append(files, EvidenceFile{Name: name, Path: path})
	}
	return files, nil
}

func stageBlob(repo, head, name, dest string) (bool, error) {
	tree := exec.Command("git", "--literal-pathspecs", "ls-tree", "-z", "--full-tree", head, "--", name)
	tree.Dir = repo
	result, err := tree.Output()
	if err != nil {
		return false, fmt.Errorf("read tree entry %q: %w", name, err)
	}
	if len(result) == 0 {
		return false, nil
	}
	record, tail, ok := strings.Cut(string(result), "\x00")
	meta, path, hasPath := strings.Cut(record, "\t")
	fields := strings.Fields(meta)
	if !ok || tail != "" || !hasPath || path != name || len(fields) != 3 ||
		fields[1] != "blob" || (fields[0] != "100644" && fields[0] != "100755") {
		return false, fmt.Errorf("evidence path %q must be a regular file in the candidate commit", name)
	}

	f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return false, err
	}
	blob := exec.Command("git", "cat-file", "blob", fields[2])
	blob.Dir, blob.Stdout = repo, f
	readErr := blob.Run()
	closeErr := f.Close()
	if readErr != nil {
		return false, fmt.Errorf("read evidence blob %q: %w", name, readErr)
	}
	return true, closeErr
}
