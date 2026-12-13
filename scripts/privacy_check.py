#!/usr/bin/env python3
"""Check what is about to be published for personal information.

  scripts/privacy_check.py              commits and added lines since origin/main, plus staged changes
  scripts/privacy_check.py FILE...      whole files, such as an exported evidence log or a PR description

It reports where something was found, never the value. Exit 0: nothing found. 1: found. 2: could not check.
It matches known shapes only. A person still has to read session content before it is published.
"""

import argparse
import re
import socket
import subprocess
import sys
from pathlib import Path

PATTERNS = {
    "home directory path": re.compile(
        r"/Users/(?!Shared\b)[A-Za-z0-9._-]+|/home/(?!runner\b)[a-z_][a-z0-9._-]*"
        r"|[A-Za-z]:\\{1,2}Users\\{1,2}[A-Za-z0-9._-]+|-Users-[A-Za-z0-9]+-"
    ),
    "temporary directory path": re.compile(r"/var/folders/[A-Za-z0-9_+]{2}/|/private/tmp/[A-Za-z0-9._-]+"),
    "credential": re.compile(
        r"ghp_[A-Za-z0-9]{36}|github_pat_[A-Za-z0-9_]{40,}|AKIA[0-9A-Z]{16}"
        r"|sk-(?:ant-)?[A-Za-z0-9_-]{32,}|-----BEGIN [A-Z ]*PRIVATE KEY-----"
    ),
}
EMAIL = re.compile(r"[A-Za-z0-9._%+-]+@((?:[A-Za-z0-9-]+\.)+[A-Za-z]{2,})")


def published_address(address, domain):
    """Addresses that identify nobody: GitHub noreply, SSH remotes and reserved example domains."""
    local = address.split("@")[0].lower()
    domain = domain.lower()
    return (
        local in ("noreply", "git")
        or domain == "users.noreply.github.com"
        or domain in ("example.com", "example.org", "example.net")
        or domain.endswith((".invalid", ".test", ".example"))
    )


def unescape(text):
    """Undo JSON string escapes, which otherwise glue themselves to an address in a log."""
    return re.sub(
        r"\\u([0-9a-fA-F]{4})|\\[nrt]", lambda m: chr(int(m.group(1), 16)) if m.group(1) else " ", text
    )


def machine_name():
    name = socket.gethostname().split(".")[0]
    return name if len(name) >= 6 and name.lower() != "localhost" else ""


def scan_line(text):
    found = [kind for kind, pattern in PATTERNS.items() if pattern.search(text)]
    if any(not published_address(m.group(0), m.group(1)) for m in EMAIL.finditer(unescape(text))):
        found.append("email address")
    host = machine_name()
    if host and host.lower() in text.lower():
        found.append("machine name")
    return found


def scan_text(label, text):
    return [f"{label}:{n}: {kind}" for n, line in enumerate(text.splitlines(), 1) for kind in scan_line(line)]


def git(*args):
    return subprocess.run(["git", *args], capture_output=True, check=True).stdout.decode("utf-8", "replace")


def scan_diff(diff):
    findings, path, number = [], "", 0
    in_hunk = False
    for line in diff.split("\n"):
        if line.startswith("diff --git "):
            in_hunk = False
        elif not in_hunk and line.startswith("+++ "):
            path = line[4:].removeprefix("b/")
        elif line.startswith("@@"):
            number = int(re.search(r"\+(\d+)", line).group(1))
            in_hunk = True
        elif in_hunk and line.startswith("+"):
            findings += [f"{path}:{number}: {kind}" for kind in scan_line(line[1:])]
            number += 1
    return findings


def scan_branch(base):
    findings = []
    log = git("log", "--format=%h%x00%ae%x00%ce%x00%B%x01", f"{base}..HEAD")
    for record in log.split("\x01"):
        if not record.strip():
            continue
        commit, author, committer, message = record.lstrip("\n").split("\x00", 3)
        for role, address in (("author", author), ("committer", committer)):
            domain = address.rpartition("@")[2]
            if not published_address(address, domain):
                findings.append(f"commit {commit}: {role} email address")
        findings += scan_text(f"commit {commit} message", message)
    diff = ["diff", "-U0", "--no-color", "--no-ext-diff", "--no-textconv", "--src-prefix=a/", "--dst-prefix=b/"]
    findings += scan_diff(git(*diff, f"{base}...HEAD"))
    findings += scan_diff(git(*diff, "--cached"))
    return findings


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("files", nargs="*", type=Path, help="files to scan instead of the branch")
    parser.add_argument("--base", default="origin/main", help="branch the changes will merge into")
    args = parser.parse_args()
    try:
        if args.files:
            findings = [f for p in args.files for f in scan_text(str(p), p.read_bytes().decode("utf-8", "replace"))]
        else:
            findings = scan_branch(args.base)
    except (OSError, subprocess.CalledProcessError) as error:
        print(f"privacy check could not run: {error}", file=sys.stderr)
        return 2
    for finding in dict.fromkeys(findings):
        print(finding)
    if findings:
        print("privacy check: do not publish until these are resolved", file=sys.stderr)
        return 1
    print("privacy check: nothing found")
    return 0


if __name__ == "__main__":
    sys.exit(main())
