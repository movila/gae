# Second-repository adoption and value validation

The [first Task Contract pilot](https://github.com/movila/gae/issues/35#issuecomment-8083368361) used GAE's own
quickstart maintenance task. Its planning and review assessments took 1.26 s and 0.54 s, including retrieval of the
GitHub issue. The real candidate stayed in scope. Separate fixtures detected stale and out-of-scope candidates.
This is a functional baseline. The application-repository pilot tests adoption and measures engineering value.

## Onboard one application repository

1. Choose one application repository, one maintainer, and a routine change with a short, deterministic acceptance
   check. Record the driver, starting SHA, dependencies and intended paths in the existing issue or PR. Create a
   separate Git worktree and keep the repository's normal permissions, CI and review process in place.
2. Use a [pinned, verified release](../releases.md#install-a-pinned-release). Record its version and platform digest.
   Run `gae version` and `gae doctor --help`. Choose a release that lists `--task-context` for the Task Contract part
   of the pilot. Ask the maintainer to run setup if the current agent session restricts local configuration writes.
3. From the worktree root, run the following. Review any resulting `gae.yaml` and ignore-file changes in the
   repository's usual process. The lightweight profile is enough for the advisory pilot.

   ```sh
   if [ ! -f gae.yaml ]; then
     gae init --profile lightweight
   fi
   gae doctor
   ```

4. At task start, run the Task Contract with the GitHub issue snapshot. At review, use the PR snapshot and compare
   against the exact checked-out PR head. Fetch `origin/main` before the assessment. The report checks committed
   paths for same-repository GitHub tasks targeting `main`. Record unresolved context as unverified. The example
   assumes the real issue and PR numbers are available as `issue_number` and `pr_number`.

   ```sh
   git fetch origin main
   gh issue view "$issue_number" --json url,number,title,body,assignees |
     gae doctor --task-context -
   gh pr view "$pr_number" --json url,number,title,body,assignees,baseRefName,baseRefOid,headRefOid |
     gae doctor --task-context -
   ```

The first pair can use the Task Contract and doctor diagnostics only. If the maintainer selects local hooks for
the GAE arm, record that choice before timing and smoke-test one benign operation in a live agent session.
The [protected gate](../pr-gate.md) in GAE relies on its own trusted workflow. Keep the application repository's
existing CI and gate configuration during the pilot.

### Optional local hooks

Check for tracked settings and any tracked raw log paths before configuring.

```sh
git ls-files -- .claude/settings.json .codex/hooks.json .gae/
```

If the intended hook file is tracked, have its maintainer review how it is shared before generating a local
version. Git exclusions apply to untracked files. `gae agent configure` replaces the entries for supported hook
events, so preserve any existing local entries and have the maintainer review how they should be combined.

Add local exclusions, choose one agent, and verify that the expected file exists and is ignored.

```sh
printf '%s\n' '' '/.claude/settings.json' '/.codex/hooks.json' '/.gae/' >> "$(git rev-parse --git-path info/exclude)"
agent=claude-code
hook_file=.claude/settings.json
# For Codex use agent=codex and hook_file=.codex/hooks.json.
gae agent configure "$agent"
test -f "$hook_file" && git check-ignore -v -- "$hook_file"
gae doctor
```

In Codex, trust the local hooks through `/hooks`. Generated commands reference the local binary. Keep generated
hook files and raw logs local. Review a sanitized export separately when a task calls for publishing evidence.

## Paired measurement protocol

**One pair is one task run twice.** Use separate clean worktrees at the same application commit and fresh agent
sessions. Give both arms the same objective, write scope, constraints and acceptance commands. Fix the agent and
model versions, settings, effective tool permissions, available project context, and the time limit before
starting. The baseline uses the team's ordinary process. The GAE arm adds the pinned, documented GAE checks.
Keep all existing controls in both arms. Record setup time separately from task time.

1. Register the task, starting revision and acceptance criteria in the existing issue or PR. Choose the GAE
   mechanisms for the entire pair and define what would justify retaining them. Use the same verification commands
   and review rubric in both arms. Keep any implementation from the first session out of the second's context.
2. Alternate the arm order across comparable tasks. Start wall time when the task is handed to the agent. Stop the
   first timer when all acceptance checks pass or the cap is reached. If review is part of the trial, record time to
   acceptance separately. Keep capped, failed and incomplete runs in the results.
3. Record one row per run with the pinned versions, starting and candidate SHAs, arm order, checks and the metrics
   below. Use the same counting rules for both arms. Classify each GAE finding with the reviewer. Compare the
   candidates locally and publish at most the chosen change. Use the issue snapshot for local candidates and
   mark PR-head verification unavailable until a PR exists.
4. Compare paired differences and report the individual outcomes. With several pairs, summarize the median and
   range. Before repeating the pilot, address setup or false warnings that cost more reviewer time than the
   findings save. Retain a check whose verified value justifies its burden across repeated tasks.

| Measure | How to record it |
| --- | --- |
| Elapsed time | Setup time, wall time to passing acceptance checks or cap, and review time if tracked. Record human wait separately. |
| Tokens | Provider-reported input and output tokens, with cache data if available. Record the source and use `unavailable` when the agent exposes no comparable usage. |
| Rework | Count corrective edit-and-check cycles after the first verification attempt, failed acceptance runs, and reviewer-requested revisions. |
| Human intervention | Count prompts requiring a human action, clarifications, approvals, overrides and manual corrections. Record active human time and waiting time where available. |
| Verification | Record exact candidate SHA, commands and results, acceptance status, and any skipped or unavailable checks with reasons. |
| Governance findings | Record confirmed scope or stale-handoff findings, false warnings and assessment time. Say whether a finding changed an action or review decision. |

Use the existing issue or PR for a compact record. Publish aggregate metrics, relative paths and scoped verification
references after a privacy check. Keep raw session logs and private application details local.
