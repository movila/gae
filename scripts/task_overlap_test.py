#!/usr/bin/env python3
"""Tests for task_overlap.py, using a disposable repository."""

import os
import tempfile
import unittest

import task_overlap as t


class Overlap(unittest.TestCase):
    def test_paths(self):
        changed = ["docs/a.md", "docs-old/b.md", "cmd/gae/main.go"]
        self.assertEqual(t.overlapping(["docs/"], changed), ["docs/a.md"])
        self.assertEqual(t.overlapping(["./cmd/gae/main.go"], changed), ["cmd/gae/main.go"])
        self.assertEqual(t.overlapping(["internal"], changed), [])

    def test_worktree_changes(self):
        with tempfile.TemporaryDirectory() as d:
            def git(*a):
                return t.run("git", "-c", "user.name=t", "-c", "user.email=t@example.com", *a, cwd=d)

            def write(name):
                with open(os.path.join(d, name), "w") as f:
                    f.write("x\n")

            git("init", "-q", "-b", "main")
            git("commit", "-q", "--allow-empty", "-m", "base")
            git("checkout", "-q", "-b", "task")
            write("committed")
            git("add", "committed")
            git("commit", "-q", "-m", "work")
            write("untracked")
            head = git("rev-parse", "HEAD").strip()
            self.assertEqual(set(t.worktree_changes(d, "main", set(), head)), {"committed", "untracked"})
            self.assertEqual(t.worktree_changes(d, "main", {head}, head), ["untracked"])


if __name__ == "__main__":
    unittest.main()
