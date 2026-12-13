package controls

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

type FileWarning struct {
	Path  string
	Lines int
}

type ModularityReport struct {
	Warnings []FileWarning
	Problems []error
}

// Scan assesses tracked Go source in the current worktree, including staged additions.
// Files that cannot be read are reported separately from threshold warnings.
func (m Modularity) Scan(dir string) ModularityReport {
	var report ModularityReport
	list := exec.Command("git", "ls-files", "--cached", "--deduplicate", "-z", "--", "*.go")
	list.Dir = dir
	out, err := list.Output()
	if err != nil {
		report.Problems = []error{fmt.Errorf("list tracked Go files: %w", err)}
		return report
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		report.Problems = []error{err}
		return report
	}
	defer root.Close()
	for name := range strings.SplitSeq(string(out), "\x00") {
		if name == "" || strings.HasSuffix(name, "_test.go") {
			continue
		}
		lines, generated, err := inspectGoFile(root, name)
		if err != nil {
			report.Problems = append(report.Problems, fmt.Errorf("%q: %w", name, err))
			continue
		}
		if !generated && lines > m.MaxFileLines {
			report.Warnings = append(report.Warnings, FileWarning{Path: name, Lines: lines})
		}
	}
	return report
}

func inspectGoFile(root *os.Root, name string) (lines int, generated bool, err error) {
	if !fs.ValidPath(name) || name == "." {
		return 0, false, fmt.Errorf("invalid tracked file path")
	}
	// Keep repository symlinks and special files out of the scan.
	for part := name; part != "."; part = path.Dir(part) {
		info, err := root.Lstat(filepath.FromSlash(part))
		if err != nil {
			return 0, false, err
		}
		if part == name && !info.Mode().IsRegular() || part != name && !info.IsDir() {
			return 0, false, fmt.Errorf("not a regular worktree file")
		}
	}
	data, err := root.ReadFile(filepath.FromSlash(name))
	if err != nil {
		return 0, false, err
	}
	f, _ := parser.ParseFile(token.NewFileSet(), name, data, parser.PackageClauseOnly|parser.ParseComments)
	if f != nil && ast.IsGenerated(f) {
		return 0, true, nil
	}
	lines = bytes.Count(data, []byte{'\n'})
	if len(data) > 0 && data[len(data)-1] != '\n' {
		lines++
	}
	return lines, false, nil
}
