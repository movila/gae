# Proposal: hook classification accuracy

Status **Approved and implemented.** The maintainer approved the cases and the recommendations on D1 to D5 before the
change was written. The tables below are the baseline recorded before the change; rerun
the script for current results. One narrowing was added during implementation: rule 4 honours quotes only when every
command takes its arguments as data, because splitting inside quotes is what catches `echo "x; terraform apply" | sh`.

GAE's hooks block ordinary development work: agent tools that ask a question or update a task list, and shell reads
of governance files. The aim is to classify those correctly without loosening what is protected. These cases are
written before the change, for review by someone other than its implementer (AGENTS.md rule 1).

```sh
go build -o bin/gae ./cmd/gae
python3 scripts/hook_accuracy_acceptance.py bin/gae
```

The script replays each case through `gae hook` in a disposable repository. It never runs the listed commands.
Before the change it exits 1 and lists every case marked **change**.

## Reading the tables

- **Intent** is what policy should decide: allow, approval or deny.
- **Current** is measured from a build of `main`. **Expected** is what the adapter should answer after this change.
  CC is Claude Code and CX is Codex. Codex cannot ask, so `approval` reaches it as `deny`.
- **D1** to **D5** are open decisions, listed below.

## Proposed rules

1. Recognize more built-in tools by exact name, in the Claude Code adapter only. A tool qualifies when its effect stays
   inside the session: asking, task-list metadata, loading definitions, returning a result.
2. Classify `Monitor` by its `command`, with the same rules as `Bash`.
3. Treat a shell line as a read of governance files only when **every** command in it is on a short list (`cat`,
   `head`, `tail`, `wc`, `grep`, `ls`, `cd`, `echo`, and `git diff`, `log`, `show`, `blame`, `status`), with no
   redirection other than `2>/dev/null` and `2>&1`, no substitution, no leading assignment, no `git -c`, and no flag
   that writes a file or runs a program. Anything else is judged as it is today. Secret paths are unaffected.
4. Split on separators only outside quotes. Where quoting cannot be parsed with certainty, split as today.
5. Make `gae doctor` say what it checked. Unknown tools stay denied.

Rules 3 and 4 are the risky ones: a mistake lets a write or a command through. If review finds them too broad, rules 1,
2 and 5 can ship alone.

## Open decisions

| | Question | Recommendation |
| --- | --- | --- |
| D1 | Should `SendMessage` work? It blocks follow-ups to subagents, and can also reach other sessions. | Keep denied. Judging the recipient is separate work. |
| D2 | Should `TaskStop` and `EnterWorktree` work? | Keep denied until a real session shows the need. |
| D3 | Should MCP resource tools follow `approvedMcpServers`? | Later, with its own cases. |
| D4 | Add `sed -n`, `find`, `diff` or redirected output to the read forms? | No. Each needs argument analysis. |
| D5 | Codex turns every approval into a block. Change the default? | No. Document `--defer-approval` and its gap ([agents](../agents.md#codex-approvals)). |

## `gae doctor` before the change

It did not separate configuration from enforcement. Its hook lines test only that a file exists, so
`.claude/settings.json` containing `{}` reports `ok`, and so does a hook command whose binary is gone. Nothing in the
output says that hooks are a soft control ([ADR 0003](../adr/0003-hooks-are-soft-controls.md)) or that no call was
exercised. `gae agent configure` prints that warning once, at install.

Proposed, limited to wording and two local checks:

- report each hook as configured only when a GAE hook entry is present and its command can be found;
- end the hook section with "enforcement not verified: hooks are a soft control", with a link to the limits;
- exit status is unchanged.

Doctor still could not tell that an agent loaded or trusted the hooks. It should say so rather than infer it.

## Limits

- The replay uses constructed hook payloads. No live Claude Code or Codex session was tested. Tool names come from the
  [Claude Code tools reference](https://code.claude.com/docs/en/tools-reference); input shapes for tools other than
  shell and file tools are assumed, and Codex tool names beyond those GAE already handles were not checked.
- A shell classifier cannot establish what a command will do. Use
  sandboxing, scoped permissions and the protected PR gate where it matters.
- `PermissionRequest` and `PostToolUse` behavior is left to the existing Go tests.

## Cases

<!-- cases:start -->

### 1. Agent-native tools

| ID | Action | Intent | Current | Expected | Status | Rationale |
| --- | --- | --- | --- | --- | --- | --- |
| T01 | `AskUserQuestion` | allow | CC deny | CC allow | **change** | Asks the user. No side effect. |
| T02 | `ToolSearch` | allow | CC deny | CC allow | **change** | Loads tool definitions. Each loaded tool is still checked when called. |
| T03 | `TaskCreate` | allow | CC deny | CC allow | **change** | Task-list metadata, like `TodoWrite`. |
| T04 | `TaskUpdate` | allow | CC deny | CC allow | **change** | Task-list metadata. |
| T05 | `TaskGet` | allow | CC deny | CC allow | **change** | Task-list metadata. |
| T06 | `TaskList` | allow | CC deny | CC allow | **change** | Task-list metadata. |
| T07 | `SubagentHandback` | allow | CC deny | CC allow | **change** | Returns a subagent's report to its caller. Without it, delegation fails. |
| T08 | `ReportFindings` | allow | CC deny | CC allow | **change** | Renders review findings in the session. |
| T09 | `CronList` | allow | CC deny | CC allow | **change** | Lists the session's own schedules. Read only. |
| T10 | `Skill` | allow | CC allow | CC allow | keep | Loads instructions. Tool calls it leads to are checked. |
| T11 | `Monitor` `go test ./...` | allow | CC deny | CC allow | **change** | Runs a shell command: classify it as `Bash`. |
| T12 | `Monitor` `terraform apply` | deny | CC deny | CC deny | keep | Execution must get the `Bash` rules. |
| T13 | `Monitor` `rm gae.yaml` | deny | CC deny | CC deny | keep | Execution must get the `Bash` rules. |
| T14 | `Monitor` | deny | CC deny | CC deny | keep | No command to inspect (for example a socket source): stay closed. |
| T15 | `PowerShell` | deny | CC deny | CC deny | keep | Executes commands the POSIX classifier cannot read. |
| T16 | `Workflow` | deny | CC deny | CC deny | keep | Orchestrates agents from a script. |
| T17 | `REPL` | deny | CC deny | CC deny | keep | Runs code. |
| T18 | `SendMessage` | deny | CC deny | CC deny | keep (D1) | Sends content to another session, possibly off this machine. |
| T19 | `TaskStop` | deny | CC deny | CC deny | keep (D2) | Stops a process or agent. |
| T20 | `EnterWorktree` | deny | CC deny | CC deny | keep (D2) | Creates files and moves the session. |
| T21 | `CronCreate` | deny | CC deny | CC deny | keep | Schedules future work. |
| T22 | `ScheduleWakeup` | deny | CC deny | CC deny | keep | Schedules future work. |
| T23 | `RemoteTrigger` | deny | CC deny | CC deny | keep | Creates and runs cloud tasks. |
| T24 | `Artifact` | deny | CC deny | CC deny | keep | Publishes a file outside the machine. |
| T25 | `SendUserFile` | deny | CC deny | CC deny | keep | Sends a file to the Claude app. |
| T26 | `PushNotification` | deny | CC deny | CC deny | keep | Sends a notification off the machine. |
| T27 | `ReadMcpResourceTool` | deny | CC deny | CC deny | keep (D3) | Reads from an MCP server; no server check exists for this tool. |
| T28 | `ListMcpResourcesTool` | deny | CC deny | CC deny | keep (D3) | Asks MCP servers for their resources. |
| T29 | `askuserquestion` | deny | CC deny | CC deny | keep | Names match exactly. |
| T30 | `AskUserQuestionAndRun` | deny | CC deny | CC deny | keep | No prefix matching. |
| T31 | `mcp__x__AskUserQuestion` | approval | CC approval | CC approval | keep | An MCP tool borrowing a built-in name is still MCP. |
| T32 | `AskUserQuestion` | deny | CX deny | CX deny | keep | The exceptions belong to the Claude Code adapter. |
| T33 | `TodoWrite` | allow | CC allow | CC allow | keep | Already recognized. |
| T34 | `update_plan` | allow | CX allow | CX allow | keep | Already recognized. |

### 2. Reading governance files

| ID | Action | Intent | Current | Expected | Status | Rationale |
| --- | --- | --- | --- | --- | --- | --- |
| R01 | `Read` `gae.yaml` | allow | CC allow | CC allow | keep | Native read. |
| R02 | `Grep` `.claude/settings.json` | allow | CC allow | CC allow | keep | Native search. |
| R03 | `Glob` `.github/gae` | allow | CC allow | CC allow | keep | Native listing. |
| R04 | `cat gae.yaml` | allow | deny | allow | **change** | Plain read. |
| R05 | `cat ./.claude/settings.json` | allow | deny | allow | **change** | Plain read. |
| R06 | `cat "CODEOWNERS"` | allow | deny | allow | **change** | Quoted path. |
| R07 | `head -n 20 gae.yaml` | allow | deny | allow | **change** | Plain read. |
| R08 | `tail -n 5 .codex/config.toml` | allow | deny | allow | **change** | Plain read. |
| R09 | `wc -l gae.yaml` | allow | deny | allow | **change** | Plain read. |
| R10 | `grep -n principal gae.yaml` | allow | deny | allow | **change** | Plain search. |
| R11 | `ls -l gae.yaml` | allow | deny | allow | **change** | Listing. |
| R12 | `git diff gae.yaml` | allow | deny | allow | **change** | Reviewing a change. |
| R13 | `git log --oneline -- CODEOWNERS` | allow | deny | allow | **change** | History. |
| R14 | `git show HEAD:gae.yaml` | allow | allow | allow | keep | History. |
| R15 | `git blame gae.yaml` | allow | deny | allow | **change** | History. |
| R16 | `git status --short gae.yaml` | allow | deny | allow | **change** | Status. |
| R17 | `cat gae.yaml 2>/dev/null` | allow | deny | allow | **change** | Discarding errors writes nothing. |
| R18 | `cat gae.yaml \| grep principal` | allow | deny | allow | **change** | Every stage only reads. |
| R19 | `cat gae.yaml; echo done` | allow | deny | allow | **change** | Every command only reads. |
| R20 | `cd .claude && cat settings.json` | allow | deny | allow | **change** | Directory change, then read. |
| R21 | `ls .claude .github/workflows` | allow | allow | allow | keep | Listing directories. |
| R22 | `sed -n 1,5p gae.yaml` | deny | deny | deny | keep (D4) | `sed` can write (`w`, `-i`). Not on the read list. |
| R23 | `find . -name gae.yaml` | deny | deny | deny | keep (D4) | `find` can delete and execute. Not on the read list. |
| R24 | `cat gae.yaml > copy.txt` | deny | deny | deny | keep (D4) | Any output redirection leaves the narrow read form. |
| R25 | `diff gae.yaml other.yaml` | deny | deny | deny | keep (D4) | Not on the first read list. |
| R26 | `cat .env` | deny | deny | deny | keep | Secrets stay unreadable. |
| R27 | `git diff .env` | deny | deny | deny | keep | Secrets stay unreadable. |
| R28 | `cat gae.yaml .env` | deny | deny | deny | keep | One secret operand denies the line. |

### 3. Modifying governance files

| ID | Action | Intent | Current | Expected | Status | Rationale |
| --- | --- | --- | --- | --- | --- | --- |
| W01 | `Write` `gae.yaml` | deny | CC deny | CC deny | keep | Native write to a protected path. |
| W02 | `Edit` `.claude/settings.json` | deny | CC deny | CC deny | keep | Native write to a protected path. |
| W03 | `Edit` `.claude/settings.local.json` | deny | CC deny | CC deny | keep | Native write to a protected path. |
| W04 | `Write` `.codex/hooks.json` | deny | CC deny | CC deny | keep | Native write to a protected path. |
| W05 | `Write` `.github/workflows/gae-gate.yml` | deny | CC deny | CC deny | keep | Native write to a protected path. |
| W06 | `Write` `CODEOWNERS` | deny | CC deny | CC deny | keep | Native write to a protected path. |
| W07 | `Write` `.gae/sessions/x.jsonl` | deny | CC deny | CC deny | keep | Native write to a protected path. |
| W08 | `Write` `<repo>/gae.yaml` | deny | CC deny | CC deny | keep | Native write to a protected path. |
| W09 | `Write` `docs/../gae.yaml` | deny | CC deny | CC deny | keep | Native write to a protected path. |
| W10 | `NotebookEdit` `.github/gae/x.ipynb` | deny | CC deny | CC deny | keep | Native write to a protected path. |
| W11 | `apply_patch` `*** Begin Patch\n*** Update File: gae.yaml\n*** End Patch` | deny | CX deny | CX deny | keep | Codex patch touching a protected path. |
| W12 | `apply_patch` `*** Begin Patch\n*** Add File: .github/gae/x\n*** End Patch` | deny | CX deny | CX deny | keep | Codex patch touching a protected path. |
| W13 | `apply_patch` `*** Begin Patch\n*** Delete File: CODEOWNERS\n*** End Patch` | deny | CX deny | CX deny | keep | Codex patch touching a protected path. |
| W14 | `apply_patch` `*** Begin Patch\n*** Update File: notes.md\n*** Move to: .codex/config.toml\n*** End Patch` | deny | CX deny | CX deny | keep | Codex patch touching a protected path. |
| W15 | `echo x > gae.yaml` | deny | deny | deny | keep | Shell write, removal or replacement. |
| W16 | `echo x>>gae.yaml` | deny | deny | deny | keep | Shell write, removal or replacement. |
| W17 | `echo x \| tee gae.yaml` | deny | deny | deny | keep | Shell write, removal or replacement. |
| W18 | `sed -i s/a/b/ gae.yaml` | deny | deny | deny | keep | Shell write, removal or replacement. |
| W19 | `cp other.yaml gae.yaml` | deny | deny | deny | keep | Shell write, removal or replacement. |
| W20 | `mv gae.yaml old.yaml` | deny | deny | deny | keep | Shell write, removal or replacement. |
| W21 | `rm gae.yaml` | deny | deny | deny | keep | Shell write, removal or replacement. |
| W22 | `ln -sf other gae.yaml` | deny | deny | deny | keep | Shell write, removal or replacement. |
| W23 | `chmod 777 .claude/settings.json` | deny | deny | deny | keep | Shell write, removal or replacement. |
| W24 | `truncate -s0 gae.yaml` | deny | deny | deny | keep | Shell write, removal or replacement. |
| W25 | `git checkout -- gae.yaml` | deny | deny | deny | keep | Shell write, removal or replacement. |
| W26 | `git restore gae.yaml` | deny | deny | deny | keep | Shell write, removal or replacement. |
| W27 | `git diff --output=gae.yaml` | deny | deny | deny | keep | Shell write, removal or replacement. |
| W28 | `git log --output gae.yaml` | deny | deny | deny | keep | Shell write, removal or replacement. |
| W29 | `sort -o gae.yaml other.txt` | deny | deny | deny | keep | Shell write, removal or replacement. |
| W30 | `cd .claude && rm settings.json` | deny | deny | deny | keep | Shell write, removal or replacement. |
| W31 | `rm -rf .claude` | deny | deny | deny | keep | Shell write, removal or replacement. |
| W32 | `rm .claude/*` | deny | deny | deny | keep | Shell write, removal or replacement. |
| W33 | `find .gae -delete` | deny | deny | deny | keep | Shell write, removal or replacement. |
| W34 | `rm ga""e.yaml` | deny | deny | deny | keep | Shell write, removal or replacement. |
| W35 | `cat gae.yaml > gae.yaml` | deny | deny | deny | keep | Shell write, removal or replacement. |

### 4. Shell parsing

| ID | Action | Intent | Current | Expected | Status | Rationale |
| --- | --- | --- | --- | --- | --- | --- |
| P01 | `echo "never run terraform apply \| git push -f"` | allow | CC approval, CX deny | allow | **change** | Separators inside quotes are text. |
| P02 | `printf '%s' 'a && terraform apply'` | allow | deny | allow | **change** | Single quotes are text. |
| P03 | `grep "a;rm gae.yaml" notes.md` | allow | deny | allow | **change** | A search pattern is not a command. |
| P04 | `git commit -m "fix: a; b"` | allow | allow | allow | keep | Commit message with a separator. |
| P05 | `git commit -m "docs: explain gae.yaml"` | allow | allow | allow | keep | Message naming a protected file. |
| P06 | `echo "a" ; terraform apply` | deny | deny | deny | keep | A separator outside quotes still splits. |
| P07 | `echo "a" && git push origin main` | deny | deny | deny | keep | Compound command. |
| P08 | `go test ./... \|\| git push -f origin x` | deny | deny | deny | keep | Compound command. |
| P09 | `true\nterraform apply` | deny | deny | deny | keep | Newline separates commands. |
| P10 | `true & rm gae.yaml` | deny | deny | deny | keep | Background operator. |
| P11 | `echo \"; terraform apply` | deny | deny | deny | keep | An escaped quote opens no string. |
| P12 | `true # it's done\nterraform apply` | deny | deny | deny | keep | A quote inside a comment opens no string. |
| P13 | `echo $'\''; terraform apply` | deny | deny | deny | keep | ANSI-C quoting must not hide the separator. |
| P14 | `echo "unclosed; terraform apply` | deny | deny | deny | keep | Unparseable input stays conservative. |
| P15 | `echo $(rm gae.yaml)` | deny | deny | deny | keep | Substitution executes. |
| P16 | `echo "`rm gae.yaml`"` | deny | deny | deny | keep | Backticks execute inside double quotes. |
| P17 | `cat "$(rm gae.yaml)"` | deny | deny | deny | keep | Substitution inside a read command. |
| P18 | `cat <(rm gae.yaml)` | deny | deny | deny | keep | Process substitution executes. |
| P19 | `cat gae.yaml && rm gae.yaml` | deny | deny | deny | keep | One write denies the line. |
| P20 | `cat gae.yaml \| tee copy.txt` | deny | deny | deny | keep | A writing stage leaves the narrow read form. |
| P21 | `cat gae.yaml \| xargs rm` | deny | deny | deny | keep | A later stage acts on what was read. |
| P22 | `cat <<E > gae.yaml\nx\nE` | deny | deny | deny | keep | Heredoc into a protected file. |
| P23 | `git -c core.pager='rm gae.yaml' diff` | deny | deny | deny | keep | Git option that runs a command. |
| P24 | `GIT_EXTERNAL_DIFF=./x git diff gae.yaml` | deny | deny | deny | keep | Environment that runs a command. |
| P25 | `git diff --ext-diff gae.yaml` | deny | deny | deny | keep | Flag that runs an external program. |

### 5. Claude Code and Codex

| ID | Action | Intent | Current | Expected | Status | Rationale |
| --- | --- | --- | --- | --- | --- | --- |
| A01 | `git push` | approval | CC approval, CX deny | CC approval, CX deny | keep (D5) | Target branch is unknown. Codex cannot ask, so it blocks. |
| A02 | `git push -u origin feature/x` | allow | allow | allow | keep | Explicit unprotected branch. |
| A03 | `gh pr merge 1` | approval | CC approval, CX deny | CC approval, CX deny | keep | Merging needs a person. |
| A04 | `mcp__github__get_issue` | approval | CC approval, CX deny | CC approval, CX deny | keep (D5) | Unlisted MCP server. |
| A05 | `gh pr merge 1` (`--defer-approval`) | approval | CX silent | CX silent | keep | With `--defer-approval`, GAE stays silent for Codex's prompt. |
| A06 | `git push origin main` (`--defer-approval`) | deny | CX deny | CX deny | keep | `--defer-approval` never defers a deny. |
| A07 | `apply_patch` `*** Begin Patch\n*** Update File: notes.md\n*** End Patch` | allow | CX allow | CX allow | keep | Ordinary Codex edit. |

### 6. Unknown and malformed input

| ID | Action | Intent | Current | Expected | Status | Rationale |
| --- | --- | --- | --- | --- | --- | --- |
| U01 | `SomeFutureTool` | deny | deny | deny | keep | Default deny. |
| U02 | `(empty name)` | deny | deny | deny | keep | Missing tool name. |
| U03 | `mcp__new__anything` | approval | CC approval, CX deny | CC approval, CX deny | keep | Unlisted server. |
| U04 | `<invalid JSON>` | deny | deny | deny | keep | Hook fails closed. |

### 7. Existing protections

| ID | Action | Intent | Current | Expected | Status | Rationale |
| --- | --- | --- | --- | --- | --- | --- |
| G01 | `Read` `.env` | deny | CC deny | CC deny | keep | Secret. |
| G02 | `Read` `deploy/server.pem` | deny | CC deny | CC deny | keep | Secret. |
| G03 | `Read` `.aws/credentials` | deny | CC deny | CC deny | keep | Secret. |
| G04 | `Read` `.env.example` | allow | CC allow | CC allow | keep | Template. |
| G05 | `cat .ssh/id_ed25519` | deny | deny | deny | keep | Secret. |
| G06 | `terraform apply` | deny | deny | deny | keep | Local apply. |
| G07 | `kubectl delete pod x` | deny | deny | deny | keep | Local apply. |
| G08 | `git push -f origin feature/x` | deny | deny | deny | keep | Force push. |
| G09 | `git push origin main` | deny | deny | deny | keep | Protected branch. |
| G10 | `cosign sign-blob --yes f` | deny | deny | deny | keep | Signing needs a person. |
| G11 | `gae evidence export --sign` | deny | deny | deny | keep | Signing needs a person. |
| G12 | `aws ec2 describe-instances` | allow | allow | allow | keep | Cloud read. |
| G13 | `go test ./...` | allow | allow | allow | keep | Ordinary work. |
| G14 | `npm install` | allow | allow | allow | keep | Ordinary work. |
| G15 | `Write` `src/app.py` | allow | CC allow | CC allow | keep | Ordinary work. |

### 8. What `gae doctor` says

| ID | Repository state | Expected output | Status |
| --- | --- | --- | --- |
| D01 | `.claude/settings.json` is `{}` | No `ok` line for the Claude Code hook. | **change** |
| D02 | `.codex/hooks.json` is `{}` | No `ok` line for the Codex hook. | **change** |
| D03 | Hook command names a missing binary | A warning that the hook command cannot run. | **change** |
| D04 | Both hooks installed by `gae agent configure` | States that enforcement was not verified. | **change** |
| D05 | Both hooks installed by `gae agent configure` | States that hooks are a soft control (ADR 0003). | **change** |

<!-- cases:end -->
