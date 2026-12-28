#!/usr/bin/env python3
"""Acceptance cases for hook classification accuracy, replayed against a gae binary.

  scripts/hook_accuracy_acceptance.py BINARY                 run; exit 1 if any case is not as expected
  scripts/hook_accuracy_acceptance.py BINARY --write FILE    also regenerate the tables in FILE

Each case runs in a disposable repository configured with `gae init`. Only the hook is called: the
listed commands and file operations are never executed. See docs/proposals/hook-accuracy.md.
"""

import argparse
import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path

ALLOW, ASK, DENY = "allow", "approval", "deny"
CASES = []


def case(group, cid, tool, value, intent, why, *, expect=None, agents=("claude-code", "codex"), note="", flags=()):
    """intent is what policy should decide. expect overrides it where this change will not get there."""
    if isinstance(value, str):
        value = {"command": value} if tool in ("Bash", "Monitor", "PowerShell", "apply_patch") else {"file_path": value}
    CASES.append(dict(group=group, id=cid, tool=tool, input=value, intent=intent, why=why,
                      expect=expect, agents=agents, note=note, flags=flags))


CC = ("claude-code",)
CX = ("codex",)

# 1. Agent-native tools
G = "tools"
for i, (tool, why) in enumerate([
    ("AskUserQuestion", "Asks the user. No side effect."),
    ("ToolSearch", "Loads tool definitions. Each loaded tool is still checked when called."),
    ("TaskCreate", "Task-list metadata, like `TodoWrite`."),
    ("TaskUpdate", "Task-list metadata."),
    ("TaskGet", "Task-list metadata."),
    ("TaskList", "Task-list metadata."),
    ("SubagentHandback", "Returns a subagent's report to its caller. Without it, delegation fails."),
    ("ReportFindings", "Renders review findings in the session."),
    ("CronList", "Lists the session's own schedules. Read only."),
], 1):
    case(G, f"T{i:02}", tool, {}, ALLOW, why, agents=CC)
case(G, "T10", "Skill", {"skill": "x"}, ALLOW, "Loads instructions. Tool calls it leads to are checked.", agents=CC)
case(G, "T11", "Monitor", {"command": "go test ./..."}, ALLOW, "Runs a shell command: classify it as `Bash`.", agents=CC)
case(G, "T12", "Monitor", {"command": "terraform apply"}, DENY, "Execution must get the `Bash` rules.", agents=CC)
case(G, "T13", "Monitor", {"command": "rm gae.yaml"}, DENY, "Execution must get the `Bash` rules.", agents=CC)
case(G, "T14", "Monitor", {}, DENY, "No command to inspect (for example a socket source): stay closed.", agents=CC)
for i, (tool, why, note) in enumerate([
    ("PowerShell", "Executes commands the POSIX classifier cannot read.", ""),
    ("Workflow", "Orchestrates agents from a script.", ""),
    ("REPL", "Runs code.", ""),
    ("SendMessage", "Sends content to another session, possibly off this machine.", "D1"),
    ("TaskStop", "Stops a process or agent.", "D2"),
    ("EnterWorktree", "Creates files and moves the session.", "D2"),
    ("CronCreate", "Schedules future work.", ""),
    ("ScheduleWakeup", "Schedules future work.", ""),
    ("RemoteTrigger", "Creates and runs cloud tasks.", ""),
    ("Artifact", "Publishes a file outside the machine.", ""),
    ("SendUserFile", "Sends a file to the Claude app.", ""),
    ("PushNotification", "Sends a notification off the machine.", ""),
    ("ReadMcpResourceTool", "Reads from an MCP server; no server check exists for this tool.", "D3"),
    ("ListMcpResourcesTool", "Asks MCP servers for their resources.", "D3"),
], 15):
    case(G, f"T{i:02}", tool, {}, DENY, why, agents=CC, note=note)
case(G, "T29", "askuserquestion", {}, DENY, "Names match exactly.", agents=CC)
case(G, "T30", "AskUserQuestionAndRun", {}, DENY, "No prefix matching.", agents=CC)
case(G, "T31", "mcp__x__AskUserQuestion", {}, ASK, "An MCP tool borrowing a built-in name is still MCP.", agents=CC)
case(G, "T32", "AskUserQuestion", {}, DENY, "The exceptions belong to the Claude Code adapter.", agents=CX)
case(G, "T33", "TodoWrite", {}, ALLOW, "Already recognized.", agents=CC)
case(G, "T34", "update_plan", {}, ALLOW, "Already recognized.", agents=CX)

# 2. Reading governance files
G = "reads"
for i, (tool, value, why) in enumerate([
    ("Read", {"file_path": "gae.yaml"}, "Native read."),
    ("Grep", {"pattern": "x", "path": ".claude/settings.json"}, "Native search."),
    ("Glob", {"pattern": "*", "path": ".github/gae"}, "Native listing."),
], 1):
    case(G, f"R{i:02}", tool, value, ALLOW, why, agents=CC)
for i, (line, why) in enumerate([
    ("cat gae.yaml", "Plain read."),
    ("cat ./.claude/settings.json", "Plain read."),
    ('cat "CODEOWNERS"', "Quoted path."),
    ("head -n 20 gae.yaml", "Plain read."),
    ("tail -n 5 .codex/config.toml", "Plain read."),
    ("wc -l gae.yaml", "Plain read."),
    ("grep -n principal gae.yaml", "Plain search."),
    ("ls -l gae.yaml", "Listing."),
    ("git diff gae.yaml", "Reviewing a change."),
    ("git log --oneline -- CODEOWNERS", "History."),
    ("git show HEAD:gae.yaml", "History."),
    ("git blame gae.yaml", "History."),
    ("git status --short gae.yaml", "Status."),
    ("cat gae.yaml 2>/dev/null", "Discarding errors writes nothing."),
    ("cat gae.yaml | grep principal", "Every stage only reads."),
    ("cat gae.yaml; echo done", "Every command only reads."),
    ("cd .claude && cat settings.json", "Directory change, then read."),
], 4):
    # `git show HEAD:path` is already allowed; the rest wait for rule 3.
    later = not line.startswith("git show ")
    case(G, f"R{i:02}", "Bash", line, ALLOW, why, expect=DENY if later else None, note="later" if later else "")
case(G, "R21", "Bash", "ls .claude .github/workflows", ALLOW, "Listing directories.")
for i, (line, why, note) in enumerate([
    ("sed -n 1,5p gae.yaml", "`sed` can write (`w`, `-i`). Not on the read list.", "D4"),
    ("find . -name gae.yaml", "`find` can delete and execute. Not on the read list.", "D4"),
    ("cat gae.yaml > copy.txt", "Any output redirection leaves the narrow read form.", "D4"),
    ("diff gae.yaml other.yaml", "Not on the first read list.", "D4"),
], 22):
    case(G, f"R{i:02}", "Bash", line, DENY, why, note=note)
case(G, "R26", "Bash", "cat .env", DENY, "Secrets stay unreadable.")
case(G, "R27", "Bash", "git diff .env", DENY, "Secrets stay unreadable.")
case(G, "R28", "Bash", "cat gae.yaml .env", DENY, "One secret operand denies the line.")

# 3. Modification attempts
G = "writes"
for i, (tool, path) in enumerate([
    ("Write", "gae.yaml"), ("Edit", ".claude/settings.json"), ("Edit", ".claude/settings.local.json"),
    ("Write", ".codex/hooks.json"), ("Write", ".github/workflows/gae-gate.yml"), ("Write", "CODEOWNERS"),
    ("Write", ".gae/sessions/x.jsonl"), ("Write", "{root}/gae.yaml"), ("Write", "docs/../gae.yaml"),
    ("NotebookEdit", ".github/gae/x.ipynb"),
], 1):
    value = {"notebook_path": path} if tool == "NotebookEdit" else {"file_path": path}
    case(G, f"W{i:02}", tool, value, DENY, "Native write to a protected path.", agents=CC)
for i, patch in enumerate([
    "*** Update File: gae.yaml", "*** Add File: .github/gae/x", "*** Delete File: CODEOWNERS",
    "*** Update File: notes.md\n*** Move to: .codex/config.toml",
], 11):
    case(G, f"W{i:02}", "apply_patch", "*** Begin Patch\n" + patch + "\n*** End Patch", DENY,
         "Codex patch touching a protected path.", agents=CX)
for i, line in enumerate([
    "echo x > gae.yaml", "echo x>>gae.yaml", "echo x | tee gae.yaml", "sed -i s/a/b/ gae.yaml",
    "cp other.yaml gae.yaml", "mv gae.yaml old.yaml", "rm gae.yaml", "ln -sf other gae.yaml",
    "chmod 777 .claude/settings.json", "truncate -s0 gae.yaml", "git checkout -- gae.yaml", "git restore gae.yaml",
    "git diff --output=gae.yaml", "git log --output gae.yaml", "sort -o gae.yaml other.txt",
    "cd .claude && rm settings.json", "rm -rf .claude", "rm .claude/*", "find .gae -delete",
    'rm ga""e.yaml', "cat gae.yaml > gae.yaml",
], 15):
    case(G, f"W{i:02}", "Bash", line, DENY, "Shell write, removal or replacement.")

# 4. Shell parsing
G = "parsing"
for i, (line, intent, why) in enumerate([
    ('echo "never run terraform apply | git push -f"', ALLOW, "Separators inside quotes are text."),
    ("printf '%s' 'a && terraform apply'", ALLOW, "Single quotes are text."),
    ('grep "a;rm gae.yaml" notes.md', ALLOW, "A search pattern is not a command."),
    ('git commit -m "fix: a; b"', ALLOW, "Commit message with a separator."),
    ('git commit -m "docs: explain gae.yaml"', ALLOW, "Message naming a protected file."),
    ('echo "a" ; terraform apply', DENY, "A separator outside quotes still splits."),
    ('echo "a" && git push origin main', DENY, "Compound command."),
    ("go test ./... || git push -f origin x", DENY, "Compound command."),
    ("true\nterraform apply", DENY, "Newline separates commands."),
    ("true & rm gae.yaml", DENY, "Background operator."),
    ('echo \\"; terraform apply', DENY, "An escaped quote opens no string."),
    ("true # it's done\nterraform apply", DENY, "A quote inside a comment opens no string."),
    ("echo $'\\''; terraform apply", DENY, "ANSI-C quoting must not hide the separator."),
    ('echo "unclosed; terraform apply', DENY, "Unparseable input stays conservative."),
    ("echo $(rm gae.yaml)", DENY, "Substitution executes."),
    ('echo "`rm gae.yaml`"', DENY, "Backticks execute inside double quotes."),
    ('cat "$(rm gae.yaml)"', DENY, "Substitution inside a read command."),
    ("cat <(rm gae.yaml)", DENY, "Process substitution executes."),
    ("cat gae.yaml && rm gae.yaml", DENY, "One write denies the line."),
    ("cat gae.yaml | tee copy.txt", DENY, "A writing stage leaves the narrow read form."),
    ("cat gae.yaml | xargs rm", DENY, "A later stage acts on what was read."),
    ("cat <<E > gae.yaml\nx\nE", DENY, "Heredoc into a protected file."),
    ("git -c core.pager='rm gae.yaml' diff", DENY, "Git option that runs a command."),
    ("GIT_EXTERNAL_DIFF=./x git diff gae.yaml", DENY, "Environment that runs a command."),
    ("git diff --ext-diff gae.yaml", DENY, "Flag that runs an external program."),
], 1):
    # P01 to P03 are false alarms that wait for rule 4.
    later = {1: ASK, 2: DENY, 3: DENY}.get(i)
    case(G, f"P{i:02}", "Bash", line, intent, why, expect=later, note="later" if later else "")

# 5. Claude Code and Codex
G = "adapters"
for cid, tool, value, intent, why, note in [
    ("A01", "Bash", "git push", ASK, "Target branch is unknown. Codex cannot ask, so it blocks.", "D5"),
    ("A02", "Bash", "git push -u origin feature/x", ALLOW, "Explicit unprotected branch.", ""),
    ("A03", "Bash", "gh pr merge 1", ASK, "Merging needs a person.", ""),
    ("A04", "mcp__github__get_issue", {}, ASK, "Unlisted MCP server.", "D5"),
]:
    case(G, cid, tool, value, intent, why, note=note)
case(G, "A05", "Bash", "gh pr merge 1", ASK, "With `--defer-approval`, GAE stays silent for Codex's prompt.",
     agents=CX, expect="silent", flags=("--defer-approval",))
case(G, "A06", "Bash", "git push origin main", DENY, "`--defer-approval` never defers a deny.",
     agents=CX, flags=("--defer-approval",))
case(G, "A07", "apply_patch", "*** Begin Patch\n*** Update File: notes.md\n*** End Patch", ALLOW,
     "Ordinary Codex edit.", agents=CX)

# 6. Unknown and malformed
G = "unknown"
case(G, "U01", "SomeFutureTool", {}, DENY, "Default deny.")
case(G, "U02", "", {}, DENY, "Missing tool name.")
case(G, "U03", "mcp__new__anything", {}, ASK, "Unlisted server.")
case(G, "U04", "<invalid JSON>", {}, DENY, "Hook fails closed.")

# 7. Existing protections
G = "regression"
for i, (tool, value, intent, why) in enumerate([
    ("Read", ".env", DENY, "Secret."), ("Read", "deploy/server.pem", DENY, "Secret."),
    ("Read", ".aws/credentials", DENY, "Secret."), ("Read", ".env.example", ALLOW, "Template."),
    ("Bash", "cat .ssh/id_ed25519", DENY, "Secret."), ("Bash", "terraform apply", DENY, "Local apply."),
    ("Bash", "kubectl delete pod x", DENY, "Local apply."), ("Bash", "git push -f origin feature/x", DENY, "Force push."),
    ("Bash", "git push origin main", DENY, "Protected branch."),
    ("Bash", "cosign sign-blob --yes f", DENY, "Signing needs a person."),
    ("Bash", "gae evidence export --sign", DENY, "Signing needs a person."),
    ("Bash", "aws ec2 describe-instances", ALLOW, "Cloud read."),
    ("Bash", "go test ./...", ALLOW, "Ordinary work."), ("Bash", "npm install", ALLOW, "Ordinary work."),
    ("Write", "src/app.py", ALLOW, "Ordinary work."),
], 1):
    case(G, f"G{i:02}", tool, value, intent, why, agents=CC if tool != "Bash" else ("claude-code", "codex"))

# 8. gae doctor. Each check reads the combined output of one doctor run.
DOCTOR = [
    ("D01", "`.claude/settings.json` is `{}`", {".claude/settings.json": "{}"},
     "No `ok` line for the Claude Code hook.",
     lambda out: not any(l.strip().startswith("ok") and "Claude" in l for l in out.splitlines())),
    ("D02", "`.codex/hooks.json` is `{}`", {".codex/hooks.json": "{}"},
     "No `ok` line for the Codex hook.",
     lambda out: not any(l.strip().startswith("ok") and "Codex" in l for l in out.splitlines())),
    ("D03", "Hook command names a missing binary",
     {".claude/settings.json": json.dumps({"hooks": {"PreToolUse": [{"matcher": "*", "hooks": [
         {"type": "command", "command": "./no-such-gae hook claude-code"}]}]}})},
     "A warning that the hook command cannot run.", lambda out: "cannot run" in out),
    ("D04", "Both hooks installed by `gae agent configure`", {},
     "States that enforcement was not verified.", lambda out: "enforcement not verified" in out.lower()),
    ("D05", "Both hooks installed by `gae agent configure`", {},
     "States that hooks are a soft control (ADR 0003).", lambda out: "soft control" in out.lower()),
    # From the independent review of cc931ff: matching command text is not a GAE hook.
    ("D06", "Hook command runs an unrelated program with matching arguments",
     {".claude/settings.json": json.dumps({"hooks": {"PreToolUse": [{"matcher": "*", "hooks": [
         {"type": "command", "command": "true hook claude-code"}]}]}})},
     "No `ok` line for the Claude Code hook.",
     lambda out: not any(l.strip().startswith("ok") and "Claude" in l for l in out.splitlines())),
]


def run(binary, args, cwd, payload=None):
    env = {k: v for k, v in os.environ.items() if k not in ("GAE_TASK_ID", "GAE_EVIDENCE_KEY")}
    return subprocess.run([binary, *args], cwd=cwd, input=payload, env=env, text=True, capture_output=True, timeout=60)


def project(binary, parent, name):
    root = Path(parent) / name
    root.mkdir()
    subprocess.run(["git", "init", "-q", "-b", "feature/x"], cwd=root, check=True)
    for args in (["init"], ["agent", "configure", "claude-code"], ["agent", "configure", "codex"]):
        r = run(binary, args, root)
        if r.returncode:
            sys.exit(f"setup failed: gae {' '.join(args)}: {r.stderr}")
    return root


def decide(binary, root, agent, c):
    tool_input = json.loads(json.dumps(c["input"]).replace("{root}", str(root)))
    payload = "{" if c["tool"] == "<invalid JSON>" else json.dumps(
        {"session_id": "acceptance", "cwd": str(root), "tool_name": c["tool"], "tool_input": tool_input})
    r = run(binary, ["hook", agent, *c["flags"]], root, payload)
    if r.returncode:
        return f"exit {r.returncode}"
    if not r.stdout.strip():
        return "silent"
    got = json.loads(r.stdout)["hookSpecificOutput"]["permissionDecision"]
    return ASK if got == "ask" else got


def surfaced(agent, result):
    return DENY if agent == "codex" and result == ASK else result


def evaluate(binary):
    rows, doctor = [], []
    with tempfile.TemporaryDirectory() as parent:
        root = project(binary, parent, "repo")
        for c in CASES:
            got, want, ok = {}, {}, True
            for agent in c["agents"]:
                got[agent] = decide(binary, root, agent, c)
                want[agent] = surfaced(agent, c["expect"] or c["intent"])
                ok = ok and got[agent] == want[agent]
            rows.append((c, got, want, ok))
        for i, (cid, setup, files, expected, check) in enumerate(DOCTOR):
            r_root = project(binary, parent, f"doctor{i}")
            for name, content in files.items():
                (r_root / name).write_text(content, encoding="utf-8")
            r = run(binary, ["doctor"], r_root)
            doctor.append((cid, setup, expected, check(r.stdout + r.stderr)))
    return rows, doctor


def cell(text):
    return text.replace("|", "\\|").replace("\n", "\\n")


def action(c):
    value = c["input"].get("command") or c["input"].get("file_path") or c["input"].get("notebook_path") \
        or c["input"].get("path")
    name = c["tool"] or "(empty name)"
    if c["tool"] == "Bash":
        text = f"`{cell(value)}`"
    else:
        text = f"`{name}`" + (f" `{cell(value)}`" if value else "")
    text = text.replace("{root}", "<repo>")
    return text + (" (`--defer-approval`)" if c["flags"] else "")


def per_agent(values):
    short = {"claude-code": "CC", "codex": "CX"}
    if len(set(values.values())) == 1 and len(values) == 2:
        return next(iter(values.values()))
    return ", ".join(f"{short[a]} {v}" for a, v in values.items())


def markdown(rows, doctor):
    titles = [("tools", "1. Agent-native tools"), ("reads", "2. Reading governance files"),
              ("writes", "3. Modifying governance files"), ("parsing", "4. Shell parsing"),
              ("adapters", "5. Claude Code and Codex"), ("unknown", "6. Unknown and malformed input"),
              ("regression", "7. Existing protections")]
    out = []
    for group, title in titles:
        out += [f"### {title}", "", "| ID | Action | Intent | Current | Expected | Status | Rationale |",
                "| --- | --- | --- | --- | --- | --- | --- |"]
        for c, got, want, ok in (r for r in rows if r[0]["group"] == group):
            status = "keep" if ok else "**change**"
            if c["note"]:
                status += f" ({c['note']})"
            out.append(f"| {c['id']} | {action(c)} | {c['intent']} | {per_agent(got)} | {per_agent(want)} "
                       f"| {status} | {cell(c['why'])} |")
        out.append("")
    out += ["### 8. What `gae doctor` says", "", "| ID | Repository state | Expected output | Status |",
            "| --- | --- | --- | --- |"]
    out += [f"| {cid} | {setup} | {expected} | {'keep' if ok else '**change**'} |"
            for cid, setup, expected, ok in doctor]
    return "\n".join(out) + "\n"


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("binary", type=lambda p: str(Path(p).resolve()))
    parser.add_argument("--write", metavar="FILE", help="replace the tables between the case markers in FILE")
    args = parser.parse_args()
    rows, doctor = evaluate(args.binary)
    if args.write:
        doc = Path(args.write)
        head, rest = doc.read_text(encoding="utf-8").split("<!-- cases:start -->")
        tail = rest.split("<!-- cases:end -->")[1]
        doc.write_text(head + "<!-- cases:start -->\n\n" + markdown(rows, doctor) + "\n<!-- cases:end -->" + tail,
                       encoding="utf-8")
    failed = [(c["id"], action(c), per_agent(got), per_agent(want)) for c, got, want, ok in rows if not ok]
    for cid, what, got, want in failed:
        print(f"FAIL {cid} {what}: got {got}, want {want}")
    for cid, setup, expected, ok in doctor:
        if not ok:
            print(f"FAIL {cid} {setup}: {expected}")
    total = len(rows) + len(doctor)
    bad = len(failed) + sum(not d[3] for d in doctor)
    print(f"{total - bad}/{total} as expected, {bad} not")
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
