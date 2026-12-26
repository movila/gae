#!/usr/bin/env python3
"""Tests for task_overlap.py, using a disposable repository and a stand-in gh."""

import contextlib
import io
import json
import os
import tempfile
import unittest

import task_overlap as t

REAL_RUN = t.run
AT = "@"  # keeps this file from tripping privacy_check.py on its own fixtures


class Overlap(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.d = os.path.join(temp.name, "main")
        self.other = os.path.join(temp.name, "other")
        os.mkdir(self.d)
        self.git("init", "-q", "-b", "main")
        self.write("shared/a.txt", "base\n")
        self.git("add", "-A")
        self.git("commit", "-q", "-m", "base")
        self.git("remote", "add", "origin", ".")
        self.git("fetch", "-q", "origin")
        self.git("checkout", "-q", "-b", "task")
        self.git("worktree", "add", "-q", "-b", "peer", self.other, "main")
        self.prs = []
        self.done = []  # finished pull requests
        self.origin = "https://github.com/o/r.git"

        def run(*cmd, cwd=None):
            if "get-url" in cmd:
                return self.origin + "\n"
            if cmd[0] != "gh":
                return REAL_RUN(*cmd, cwd=cwd or self.d)
            # Unless told otherwise, gh may answer for another repository, such as a fork's parent.
            if "o/r" not in " ".join(cmd) and "github.com/o/r" not in cmd:
                return "[]" if cmd[1] == "pr" else ""
            if cmd[1] == "api":
                pr = next(p for p in self.prs if f"/pulls/{p['number']}/files" in " ".join(cmd))
                return "".join(json.dumps([f["path"], f.get("was")]) + "\n" for f in pr["files"])
            return json.dumps(self.prs if "open" in cmd else self.done)

        t.run = run
        self.addCleanup(setattr, t, "run", REAL_RUN)

    def git(self, *args, cwd=None):
        return REAL_RUN("git", "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false",
                        *args, cwd=cwd or self.d)

    def write(self, name, text, root=None):
        path = os.path.join(root or self.d, name)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w") as f:
            f.write(text)

    def pr(self, number=1, branch="peer-pr", files=("shared/a.txt",), **extra):
        self.prs.append({"number": number, "headRefName": branch, "isCrossRepository": False,
                         "files": [{"path": p} for p in files], "changedFiles": len(files), **extra})

    def check(self, *paths):
        out = io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(out):
            code = t.main(list(paths or ["shared/"]))
        return code, out.getvalue()

    def test_clear(self):
        self.assertEqual(self.check()[0], 0)

    def test_path_boundaries(self):
        changed = ["docs/a.md", "docs-old/b.md", "cmd/gae/main.go"]
        self.assertEqual(t.overlapping(["docs/"], changed), ["docs/a.md"])
        self.assertEqual(t.overlapping(["./cmd/gae/main.go"], changed), ["cmd/gae/main.go"])
        self.assertEqual(t.overlapping(["internal"], changed), [])

    def test_uncommitted_and_committed_work(self):
        self.write("shared/new.txt", "x\n", self.other)
        self.assertEqual(self.check()[0], 1)
        self.git("add", "-A", cwd=self.other)
        self.git("commit", "-q", "-m", "work", cwd=self.other)
        self.assertEqual(self.check()[0], 1)

    def test_staged_change_restored_in_working_copy(self):
        self.write("shared/a.txt", "staged\n", self.other)
        self.git("add", "-A", cwd=self.other)
        self.write("shared/a.txt", "base\n", self.other)
        self.assertEqual(self.check()[0], 1)

    def test_fork_pr_with_my_branch_name(self):
        self.pr(branch="task", isCrossRepository=True)
        self.assertEqual(self.check()[0], 1)

    def test_own_pr_is_skipped(self):
        self.pr(branch="task")
        self.assertEqual(self.check()[0], 0)

    def test_pr_renaming_a_path_away(self):
        self.pr(files=("moved.txt",))
        self.prs[0]["files"][0]["was"] = "shared/a.txt"
        self.assertEqual(self.check()[0], 1)

    def test_incomplete_lists_are_not_clear(self):
        self.pr(files=("elsewhere",), changedFiles=2)
        self.assertEqual(self.check()[0], 2)
        self.prs.clear()
        for n in range(100):
            self.pr(number=n, files=("elsewhere",))
        self.assertEqual(self.check()[0], 2)

    def test_unmatchable_paths_are_rejected(self):
        self.pr()
        for path in ("../shared", os.path.join(self.d, "shared"), "shared/*"):
            with self.subTest(path=path):
                self.assertEqual(self.check(path)[0], 2)

    def test_equivalent_spellings_of_a_path(self):
        self.pr()
        for path in ("shared/./a.txt", "shared//a.txt", "./shared/", "Shared/A.txt"):
            with self.subTest(path=path):
                self.assertEqual(self.check(path)[0], 1)

    def commit_in_peer(self):
        self.write("shared/a.txt", "work\n", self.other)
        self.git("commit", "-q", "-am", "work", cwd=self.other)
        return self.git("rev-parse", "HEAD", cwd=self.other).strip()

    def test_finished_pr_hides_only_its_own_branch(self):
        head = self.commit_in_peer()
        self.done = [{"headRefName": "another", "headRefOid": head, "isCrossRepository": False}]
        self.assertEqual(self.check()[0], 1)
        self.done = [{"headRefName": "peer", "headRefOid": head, "isCrossRepository": True}]
        self.assertEqual(self.check()[0], 1)
        self.done = [{"headRefName": "peer", "headRefOid": head, "isCrossRepository": False}]
        self.assertEqual(self.check()[0], 0)

    def test_every_origin_form_names_the_repository(self):
        self.pr()
        for url in ("https://github.com/o/r", "git@github.com:o/r.git", "ssh://git@github.com/o/r.git"):
            with self.subTest(url=url):
                self.origin = url
                self.assertEqual(self.check()[0], 1)

    def test_unknown_origin_is_not_clear(self):
        self.origin = "../elsewhere"
        self.assertEqual(self.check()[0], 2)

    def test_file_where_a_directory_is_needed(self):
        self.write("new", "a file\n", self.other)
        self.assertEqual(self.check("new/thing.txt")[0], 1)
        self.assertEqual(self.check("newer/thing.txt")[0], 0)

    def test_sensitive_names_are_not_printed(self):
        name = f"shared/someone{AT}corp-mail.io.txt"
        self.pr(files=(name,))
        code, out = self.check()
        self.assertEqual(code, 1)
        self.assertNotIn("someone", out)


if __name__ == "__main__":
    unittest.main()
