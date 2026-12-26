#!/usr/bin/env python3
"""Before editing shared paths, list other work that touches them.

  scripts/task_overlap.py PATH [PATH...]    files or directories you intend to change

Looks at open pull requests and at the other local worktrees (committed and uncommitted), since work in progress
often has no PR yet. It cannot see other machines' unpushed work or an intention nobody has written down.
Exit 0: no overlap found. 1: overlap. 2: could not check.
"""

import json
import subprocess
import sys


def run(*cmd, cwd=None):
    return subprocess.run(cmd, cwd=cwd, check=True, capture_output=True, text=True).stdout


def overlapping(intended, changed):
    wanted = [p.removeprefix("./").rstrip("/") for p in intended]
    return sorted(f for f in set(changed) if any(w in ("", ".") or f == w or f.startswith(w + "/") for w in wanted))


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


def worktree_changes(path, base, done_heads, head):
    changed = names(path, "diff", "--name-only", "--no-renames", "HEAD")
    changed += names(path, "ls-files", "--others", "--exclude-standard")
    # A squash-merged or closed branch still differs from the merge base; its PR head tells us it is finished.
    if head not in done_heads:
        changed += names(path, "diff", "--name-only", "--no-renames", base + "...HEAD")
    return changed


def main(intended):
    if not intended or intended[0].startswith("-"):
        print(__doc__)
        return 0 if intended[:1] in (["-h"], ["--help"]) else 2
    try:
        run("git", "fetch", "--quiet", "origin")
        here = run("git", "rev-parse", "--show-toplevel").strip()
        branch = run("git", "branch", "--show-current").strip()
        prs = json.loads(run("gh", "pr", "list", "--state", "open", "--limit", "100",
                             "--json", "number,headRefName,files"))
        closed = json.loads(run("gh", "pr", "list", "--state", "closed", "--limit", "100", "--json", "headRefOid"))
        done_heads = {p["headRefOid"] for p in closed}  # merged or abandoned
        found = []
        for pr in prs:
            hits = overlapping(intended, [f["path"] for f in pr["files"]])
            if hits and pr["headRefName"] != branch:
                found.append((f"PR #{pr['number']} ({pr['headRefName']})", hits))
        for tree in parse_worktrees(run("git", "worktree", "list", "--porcelain")):
            if tree["path"] == here or tree.get("prunable"):
                continue
            hits = overlapping(intended, worktree_changes(tree["path"], "origin/main", done_heads, tree["head"]))
            if hits:
                # Never print the directory: it holds a home path.
                found.append((f"worktree {tree['branch'] or 'detached ' + tree['head'][:7]}", hits))
        behind = run("git", "rev-list", "--count", "HEAD..origin/main").strip()
    except (OSError, subprocess.CalledProcessError, ValueError) as err:
        print(f"task overlap: could not check ({type(err).__name__})", file=sys.stderr)
        return 2
    for label, hits in found:
        print(f"{label}: {', '.join(hits)}")
    print(f"behind origin/main: {behind}")
    print("overlap: agree a handoff before editing" if found else "no overlap found")
    return 1 if found else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
