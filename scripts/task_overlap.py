#!/usr/bin/env python3
"""Before editing shared paths, list other work that touches them.

  scripts/task_overlap.py PATH [PATH...]    files or directories you intend to change

Run it from the repository root with repository-relative paths, without wildcards.

Looks at open pull requests and at the other local worktrees (committed and uncommitted), since work in progress
often has no PR yet. It cannot see other machines' unpushed work or an intention nobody has written down.
Exit 0: no overlap found. 1: overlap. 2: could not check.
Names that privacy_check.py would flag are replaced by a number.
"""

import json
import posixpath
import subprocess
import sys
import unicodedata

from privacy_check import Names

LIMIT = 100  # open pull requests listed; a full page may be a truncated one


def run(*cmd, cwd=None):
    return subprocess.run(cmd, cwd=cwd, check=True, capture_output=True, text=True).stdout


def key(path):
    """One spelling per file. Case is ignored because macOS usually does, at the cost of an extra warning elsewhere."""
    return unicodedata.normalize("NFC", posixpath.normpath(path)).casefold()


def overlapping(intended, changed):
    wanted = [key(p) for p in intended]
    return sorted(f for f in set(changed) if any(w == "." or key(f) == w or key(f).startswith(w + "/") for w in wanted))


def pr_paths(pr):
    """Every path a pull request touches, both sides of a rename. gh's own file list is capped and omits old names."""
    lines = run("gh", "api", "--paginate", f"repos/{{owner}}/{{repo}}/pulls/{pr['number']}/files",
                "--jq", ".[] | [.filename, .previous_filename] | @json").splitlines()
    if len(lines) < pr["changedFiles"]:
        raise ValueError("incomplete file list")
    return [name for line in lines for name in json.loads(line) if name]


def parse_worktrees(porcelain):
    trees = []
    for line in porcelain.splitlines():
        key, _, value = line.partition(" ")
        if key == "worktree":
            trees.append({"path": value, "head": "", "branch": ""})
        elif key == "HEAD":
            trees[-1]["head"] = value
        elif key == "branch":
            trees[-1]["branch"] = value.removeprefix("refs/heads/")
        elif key == "prunable":
            trees[-1]["prunable"] = True
    return trees


def names(cwd, *args):
    return [n for n in run("git", *args, "-z", cwd=cwd).split("\0") if n]


def worktree_changes(path, base, landed, tree):
    # Index and working copy separately: a diff against HEAD misses a staged change later undone on disk.
    changed = names(path, "diff", "--name-only", "--no-renames", "--cached", "HEAD")
    changed += names(path, "diff", "--name-only", "--no-renames")
    changed += names(path, "ls-files", "--others", "--exclude-standard")
    # A squash-merged branch still differs from the merge base. Its own merged PR says it landed; another branch
    # at the same commit may still be active, so the name has to match too.
    if (tree["branch"], tree["head"]) not in landed:
        changed += names(path, "diff", "--name-only", "--no-renames", base + "...HEAD")
    return changed


def main(intended):
    if not intended or intended[0].startswith("-"):
        print(__doc__)
        return 0 if intended[:1] in (["-h"], ["--help"]) else 2
    if any(p.startswith("/") or ".." in p.split("/") or set(p) & set("*?[") for p in intended):
        print("task overlap: could not check (give repository-relative paths, without wildcards)", file=sys.stderr)
        return 2
    try:
        run("git", "fetch", "--quiet", "origin")
        here = run("git", "rev-parse", "--show-toplevel").strip()
        if run("git", "rev-parse", "--show-prefix").strip():
            raise ValueError("not at the repository root")
        branch = run("git", "branch", "--show-current").strip()
        prs = json.loads(run("gh", "pr", "list", "--state", "open", "--limit", str(LIMIT),
                             "--json", "number,headRefName,isCrossRepository,changedFiles"))
        if len(prs) >= LIMIT:
            raise ValueError("too many open pull requests")
        merged = json.loads(run("gh", "pr", "list", "--state", "merged", "--base", "main", "--limit", str(LIMIT),
                                "--json", "headRefName,headRefOid,isCrossRepository"))
        landed = {(p["headRefName"], p["headRefOid"]) for p in merged if not p["isCrossRepository"]}
        found, safe = [], Names()
        for pr in prs:
            # A fork may use the same branch name; only this repository's branch is the caller's own.
            if pr["headRefName"] == branch and not pr["isCrossRepository"]:
                continue
            hits = overlapping(intended, pr_paths(pr))
            if hits:
                found.append((f"PR #{pr['number']} ({safe.label(pr['headRefName'])})", hits))
        for tree in parse_worktrees(run("git", "worktree", "list", "--porcelain")):
            if tree["path"] == here or tree.get("prunable"):
                continue
            hits = overlapping(intended, worktree_changes(tree["path"], "origin/main", landed, tree))
            if hits:
                # Never print the directory: it holds a home path.
                name = safe.label(tree["branch"]) if tree["branch"] else "detached " + tree["head"][:7]
                found.append((f"worktree {name}", hits))
        behind = run("git", "rev-list", "--count", "HEAD..origin/main").strip()
    except (OSError, subprocess.CalledProcessError, ValueError) as err:
        # Only our own messages are safe to show: others can carry paths.
        reason = str(err) if type(err) is ValueError else type(err).__name__
        print(f"task overlap: could not check ({reason})", file=sys.stderr)
        return 2
    for label, hits in found:
        print(f"{label}: {', '.join(map(safe.label, hits))}")
    print(f"behind origin/main: {behind}")
    print("overlap: agree a handoff before editing" if found else "no overlap found")
    return 1 if found else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
