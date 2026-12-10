// Package workspace resolves the checkout containing a GAE invocation.
package workspace

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Workspace struct {
	Directory string
	Root      string
	IsGit     bool
}

// Resolve finds the root of an ordinary or linked checkout. A directory
// outside Git keeps standalone mode, while an invalid checkout returns an error.
func Resolve(dir string) (Workspace, error) {
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return Workspace{}, err
	}
	directory, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return Workspace{}, fmt.Errorf("resolve workspace directory %q: %w", absolute, err)
	}
	info, err := os.Stat(directory)
	if err != nil {
		return Workspace{}, err
	}
	if !info.IsDir() {
		return Workspace{}, fmt.Errorf("workspace path %q is not a directory", directory)
	}

	for candidate := directory; ; candidate = filepath.Dir(candidate) {
		_, err := os.Lstat(filepath.Join(candidate, ".git"))
		if err == nil {
			root, err := gitOutput(directory, "rev-parse", "--show-toplevel")
			if err != nil {
				return Workspace{}, fmt.Errorf("resolve Git worktree from %q: %w", directory, err)
			}
			if !filepath.IsAbs(root) {
				return Workspace{}, fmt.Errorf("Git reported a non-absolute worktree root %q", root)
			}
			root, err = filepath.EvalSymlinks(root)
			if err != nil {
				return Workspace{}, fmt.Errorf("resolve Git worktree root: %w", err)
			}
			if root != candidate {
				return Workspace{}, fmt.Errorf("Git worktree root %q differs from the checkout containing %q", root, directory)
			}
			return Workspace{Directory: directory, Root: root, IsGit: true}, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return Workspace{}, fmt.Errorf("inspect Git metadata in %q: %w", candidate, err)
		}
		if filepath.Dir(candidate) == candidate {
			return Workspace{Directory: directory, Root: directory}, nil
		}
	}
}

// Head returns an empty branch for a detached HEAD and an empty commit for an
// unborn branch. The caller uses it only for a Git workspace.
func (w Workspace) Head() (branch, commit string, err error) {
	branch, err = gitOutput(w.Root, "symbolic-ref", "--quiet", "HEAD")
	if err != nil && !gitExit(err, 1) {
		return "", "", fmt.Errorf("read current Git branch: %w", err)
	}
	commit, err = gitOutput(w.Root, "rev-parse", "--quiet", "--verify", "HEAD")
	if err != nil && (branch == "" || !gitExit(err, 1)) {
		return "", "", fmt.Errorf("read current Git commit: %w", err)
	}
	return strings.TrimPrefix(branch, "refs/heads/"), commit, nil
}

func gitOutput(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			err = fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exit.Stderr)))
		}
		return "", err
	}
	return strings.TrimSuffix(strings.TrimSuffix(string(out), "\n"), "\r"), nil
}

func gitExit(err error, code int) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == code
}
