"""Cases for privacy_check.py. Sensitive-looking strings are assembled here so this file passes the check."""

import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

CHECK = str(Path(__file__).with_name("privacy_check.py"))
AT = "@"
HOME = "/" + "Users/" + "someone/project/file.go"
PERSONAL = "someone" + AT + "mail-provider.com"
NOREPLY = "1+someone" + AT + "users.noreply.github.com"


def check(cwd, *args):
    result = subprocess.run([sys.executable, CHECK, *args], cwd=cwd, capture_output=True, text=True)
    return result.returncode, result.stdout


class Files(unittest.TestCase):
    def scan(self, content):
        with tempfile.TemporaryDirectory() as d:
            Path(d, "artifact").write_text(content + "\n", encoding="utf-8")
            return check(d, "artifact")

    def test_flags_without_echoing_the_value(self):
        for name, content in {
            "macOS home": HOME,
            "Linux home": "/" + "home/" + "someone/x",
            "Windows home": "C:" + "\\\\Users\\\\" + "someone\\\\x",
            "macOS temp": "/" + "var/folders/" + "ab/cdef/T/x",
            "scratch temp": "/" + "private/tmp/" + "tool-501/x",
            "personal email": PERSONAL,
            "personal email in escaped JSON": r"\u003c" + PERSONAL + r"\u003e",
            "token": "ghp_" + "a" * 36,
            "Unix temp": "/" + "tmp/" + "tmp.someone/x",
            "Unix var temp": "/" + "var/tmp/" + "someone",
        }.items():
            with self.subTest(name):
                code, output = self.scan(f'{{"command": "{content}"}}')
                self.assertEqual(code, 1, output)
                self.assertIn("artifact:1: ", output)
                self.assertNotIn("someone", output)

    def test_allows_what_identifies_nobody(self):
        for content in [
            "internal/ci/ci.go",
            NOREPLY,
            "noreply" + AT + "anthropic.com",
            "you" + AT + "example.com",
            "git" + AT + "github.com:owner/repo.git",
            r"Co-Authored-By: Agent \u003cnoreply" + AT + r"anthropic.com\u003e",
            r"line one\nnoreply" + AT + "anthropic.com",
            "actions/checkout" + AT + "v4",
            "/" + "home/runner/work/repo",
            "build/" + "tmp/out",
            "./" + "tmp/out",
        ]:
            with self.subTest(content):
                self.assertEqual(self.scan(content)[0], 0)

    def test_file_name_is_checked_and_not_echoed(self):
        with tempfile.TemporaryDirectory() as d:
            Path(d, PERSONAL).write_text("", encoding="utf-8")
            code, output = check(d, PERSONAL)
            self.assertEqual(code, 1, output)
            self.assertIn("file name: email address", output)
            self.assertNotIn(PERSONAL, output)

    def test_unreadable_file_name_is_not_echoed(self):
        with tempfile.TemporaryDirectory() as d:
            result = subprocess.run([sys.executable, CHECK, PERSONAL], cwd=d, capture_output=True, text=True)
            self.assertEqual(result.returncode, 2)
            self.assertNotIn(PERSONAL, result.stdout + result.stderr)

    def test_missing_file_is_not_a_pass(self):
        with tempfile.TemporaryDirectory() as d:
            self.assertEqual(check(d, "absent")[0], 2)


class Branch(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory()
        self.dir = self.temporary.name
        self.git("init", "-q", "-b", "main")
        self.commit("base.txt", HOME + "\n", NOREPLY)  # already published: not this branch's finding
        self.git("checkout", "-q", "-b", "feature")

    def tearDown(self):
        self.temporary.cleanup()

    def git(self, *args, email=NOREPLY):
        subprocess.run(
            ["git", "-c", "user.name=t", "-c", "user.email=" + email, "-c", "commit.gpgsign=false", *args],
            cwd=self.dir, check=True, capture_output=True,
        )

    def commit(self, path, content, email=NOREPLY, message="change"):
        Path(self.dir, path).write_text(content, encoding="utf-8")
        self.git("add", path, email=email)
        self.git("commit", "-q", "-m", message, email=email)

    def run_check(self):
        return check(self.dir, "--base", "main")

    def test_clean_branch(self):
        self.commit("a.txt", "hello\n")
        self.assertEqual(self.run_check()[0], 0)

    def test_removing_a_line_is_clean(self):
        self.commit("base.txt", "")
        self.assertEqual(self.run_check()[0], 0)

    def test_added_line(self):
        self.commit("a.txt", "one\n" + HOME + "\n")
        code, output = self.run_check()
        self.assertEqual(code, 1)
        self.assertIn("a.txt:2: home directory path", output)

    def test_commit_email(self):
        self.commit("a.txt", "hello\n", email=PERSONAL)
        code, output = self.run_check()
        self.assertEqual(code, 1)
        self.assertIn("author email address", output)

    def test_commit_message(self):
        self.commit("a.txt", "hello\n", message="see " + HOME)
        self.assertEqual(self.run_check()[0], 1)

    def test_staged_but_uncommitted(self):
        Path(self.dir, "a.txt").write_text(HOME + "\n", encoding="utf-8")
        self.git("add", "a.txt")
        self.assertEqual(self.run_check()[0], 1)

    def assert_flagged_without_name(self):
        code, output = self.run_check()
        self.assertEqual(code, 1, output)
        self.assertNotIn(PERSONAL, output)
        return output

    def test_empty_file_with_a_flagged_name(self):
        self.commit(PERSONAL, "")
        self.assertIn("file name: email address", self.assert_flagged_without_name())

    def test_flagged_name_is_not_echoed_with_its_content(self):
        self.commit(PERSONAL, HOME + "\n")
        self.assertIn("home directory path", self.assert_flagged_without_name())

    def test_staged_flagged_name(self):
        Path(self.dir, PERSONAL).write_text("", encoding="utf-8")
        self.git("add", PERSONAL)
        self.assert_flagged_without_name()

    def test_added_then_removed_before_push(self):
        self.commit("a.txt", HOME + "\n")
        self.commit("a.txt", "hello\n")
        self.assertIn("a.txt:1: home directory path", self.run_check()[1])

    def test_merging_the_base_does_not_report_what_it_already_published(self):
        self.commit("a.txt", "hello\n")
        self.git("checkout", "-q", "main")
        self.commit("more.txt", HOME + "\n")
        self.git("checkout", "-q", "feature")
        self.git("merge", "-q", "--no-edit", "main")
        self.assertEqual(self.run_check()[0], 0)

    def test_added_while_merging(self):
        self.commit("a.txt", "hello\n")
        self.git("checkout", "-q", "main")
        self.commit("more.txt", "ok\n")
        self.git("checkout", "-q", "feature")
        self.git("merge", "-q", "--no-commit", "main")
        self.commit("extra.txt", HOME + "\n")
        self.commit("extra.txt", "")
        self.assertIn("extra.txt:1: home directory path", self.run_check()[1])

    def test_unknown_base_is_not_a_pass(self):
        self.assertEqual(check(self.dir, "--base", "nowhere")[0], 2)


if __name__ == "__main__":
    unittest.main()
