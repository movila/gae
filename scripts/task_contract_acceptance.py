"""Black-box acceptance cases for the proposed advisory Task Contract report."""

import argparse
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest


REMOTE = "https://github.com/example-fixture/gae-demo"
BINARY = None
BASELINE = None


class TaskContract(unittest.TestCase):
    def setUp(self):
        checkout = tempfile.TemporaryDirectory()
        self.addCleanup(checkout.cleanup)
        self.root = Path(checkout.name)
        self.git("init", "--template=", "-q", "-b", "task-fixture")
        self.git("remote", "add", "origin", REMOTE + ".git")
        self.write("docs/guide.md", "original")
        self.commit("Start fixture")
        self.start = self.git("rev-parse", "HEAD")
        self.git("update-ref", "refs/remotes/origin/main", self.start)
        self.body = (
            "## Objective\nClarify delivery guidance\n\n"
            "## Acceptance criteria\nThe guide explains the required review\n\n"
            "## Verification\nReview the changed guide\n\n"
            "## Decisions\n"
            f"Starting commit: {self.start}\n"
            "Write scope: docs/\n"
            "Dependencies: settings review\n"
            "Constraints: preserve approvals\n"
        )
        self.issue = {
            "url": REMOTE + "/issues/42",
            "number": 42,
            "title": "Delivery guidance",
            "body": self.body,
            "assignees": [{"login": "fixture-driver"}],
        }

    def git(self, *args, input_text=None):
        return subprocess.run(
            ["git", "-c", "user.name=Task Fixture", "-c", "user.email=fixture@example.invalid",
             "-c", "commit.gpgsign=false", *args],
            cwd=self.root, input=input_text, capture_output=True, text=True, check=True,
        ).stdout.strip()

    def write(self, path, text):
        target = self.root / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(text + "\n", encoding="utf-8")

    def commit(self, message):
        self.git("add", "-A")
        self.git("commit", "-qm", message)

    def doctor(self, *args, task_id="", input_text=None, binary=None):
        return subprocess.run(
            [binary or BINARY, "doctor", *args], cwd=self.root, input=input_text,
            env={**os.environ, "GAE_TASK_ID": task_id}, capture_output=True, text=True, check=False,
        )

    def assess(self, snapshot=None, **options):
        data = json.dumps(self.issue if snapshot is None else snapshot)
        return self.doctor("--task-context", "-", input_text=data, **options)

    def pull_request(self, **overrides):
        return dict(
            self.issue, url=REMOTE + "/pull/42", **{
                "baseRefName": "main",
                "baseRefOid": self.git("rev-parse", "origin/main"),
                "headRefOid": self.git("rev-parse", "HEAD"),
                **overrides,
            },
        )

    def advisory(self, result, *fragments):
        report = result.stdout + result.stderr
        self.assertEqual(result.returncode, 0, report)
        for fragment in fragments:
            self.assertIn(fragment.casefold(), report.casefold())

    def test_normal_doctor_keeps_legacy_task_id(self):
        self.write("gae.yaml", "spec: {}")
        result = self.doctor(task_id="legacy-task")
        baseline = self.doctor(task_id="legacy-task", binary=BASELINE)
        self.advisory(result, "legacy-task")
        self.assertEqual(
            (result.returncode, result.stdout, result.stderr),
            (baseline.returncode, baseline.stdout, baseline.stderr),
        )

    def test_derive_contract_and_assess_committed_paths(self):
        self.write("docs/guide.md", "reviewed")
        self.commit("Update guide")
        self.advisory(
            self.assess(), "example-fixture/gae-demo#42", "clarify delivery guidance", "fixture-driver",
            self.start, self.git("rev-parse", "HEAD"), "docs/", "settings review", "preserve approvals",
            "the guide explains the required review", "review the changed guide", "within declared scope",
        )

    def test_ssh_remote_uses_same_task_identity(self):
        self.git("remote", "set-url", "origin", "git@github.com:example-fixture/gae-demo.git")
        self.advisory(self.assess(), "example-fixture/gae-demo#42", "no committed changes")

    def test_warn_on_sibling_and_both_rename_paths(self):
        self.write("documentation/extra.md", "outside")
        self.git("mv", "docs/guide.md", "moved.md")
        self.commit("Move guide")
        result = self.assess(dict(self.issue, body=self.body.replace("docs/", "docs/other.md")))
        self.advisory(result, "outside declared scope", "docs/guide.md", "moved.md", "documentation/extra.md")
        result = self.assess()
        self.advisory(result, "outside declared scope", "moved.md", "documentation/extra.md")

    def test_missing_scope_and_ambiguous_driver_stay_unverified(self):
        result = self.assess(dict(
            self.issue, body=self.body.replace("Write scope: docs/\n", ""),
            assignees=[{"login": "first"}, {"login": "second"}],
        ))
        self.advisory(result, "scope", "driver", "unverified")
        self.assertNotIn("within declared scope", result.stdout.casefold())

    def test_ignore_hidden_metadata_and_prefer_explicit_driver(self):
        body = (
            self.body + "Task driver: explicit-driver\n"
            "<!-- Write scope: src/ -->\n"
            "```text\nWrite scope: scripts/\n```\n"
        )
        self.write("docs/guide.md", "reviewed")
        self.commit("Update guide")
        result = self.assess(dict(self.issue, body=body), task_id="legacy-task")
        self.advisory(result, "explicit-driver", "legacy-task", "correlation", "within declared scope")

    def test_unsafe_or_duplicate_scope_is_unverified(self):
        for scope in ("../docs/", "/fixture/docs/", "docs/*", "docs/\nWrite scope: cmd/"):
            with self.subTest(scope=scope):
                body = self.body.replace("Write scope: docs/", f"Write scope: {scope}")
                self.advisory(self.assess(dict(self.issue, body=body)), "scope", "unverified")

    def test_stale_pr_head_or_base_are_unverified(self):
        self.write("docs/guide.md", "candidate")
        self.commit("Update guide")
        self.advisory(self.assess(self.pull_request(headRefOid=self.start)), "head", "unverified")
        self.advisory(self.assess(self.pull_request(baseRefOid=self.git("rev-parse", "HEAD"))), "base", "unverified")

    def test_main_sync_ignores_inherited_paths(self):
        self.write("docs/guide.md", "candidate")
        self.commit("Update guide")
        self.git("switch", "-qc", "upstream", self.start)
        self.write("outside.md", "from main")
        self.commit("Change main")
        self.git("update-ref", "refs/remotes/origin/main", self.git("rev-parse", "HEAD"))
        self.git("switch", "-q", "task-fixture")
        self.git("merge", "--no-edit", "origin/main")
        result = self.assess(self.pull_request())
        self.advisory(result, "within declared scope")
        self.assertNotIn("outside.md", result.stdout + result.stderr)

    def test_late_declared_start_cannot_hide_out_of_scope_commit(self):
        self.write("outside.md", "candidate change")
        self.commit("Change outside declaration")
        body = self.body.replace(self.start, self.git("rev-parse", "HEAD"))
        self.advisory(self.assess(dict(self.issue, body=body)), "outside declared scope", "outside.md")

    def test_missing_base_is_unverified(self):
        self.git("update-ref", "-d", "refs/remotes/origin/main")
        self.advisory(self.assess(), "base", "unverified")

    def test_matching_pr_head_and_command_text_remain_advisory(self):
        self.write("docs/guide.md", "candidate")
        self.commit("Update guide")
        body = self.body.replace("Review the changed guide", "`touch should-not-exist`")
        pr = self.pull_request(body=body)
        self.advisory(self.assess(pr), "within declared scope", "touch should-not-exist")
        self.assertFalse((self.root / "should-not-exist").exists())

    def test_wrong_repository_and_unreadable_snapshot_are_advisory(self):
        foreign = dict(self.issue, url="https://github.com/example-fixture/another-repo/issues/42")
        self.advisory(self.assess(foreign), "repository", "unverified")
        self.advisory(self.doctor("--task-context", "missing.json"), "unverified")
        self.advisory(self.doctor("--task-context", "-", input_text="{"), "unverified")

    def test_existing_configuration_errors_still_fail(self):
        self.write("gae.yaml", "spec:\n  policy:\n    protectedBranches: 7")
        for result in (self.doctor(), self.assess()):
            self.assertNotEqual(result.returncode, 0)
            report = result.stderr.casefold()
            self.assertTrue("protectedbranches" in report or "cannot unmarshal" in report, report)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path, help="path to the GAE candidate binary")
    parser.add_argument("--baseline-binary", type=Path, required=True, help="GAE built before the Task Contract change")
    args, unittest_args = parser.parse_known_args()
    BINARY = str(args.binary.resolve(strict=True))
    BASELINE = str(args.baseline_binary.resolve(strict=True))
    unittest.main(argv=[__file__, *unittest_args])
