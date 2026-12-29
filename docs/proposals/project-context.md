# Proposal: project context and task alignment

Status **Direction approved** · write the context section now; the `doctor` check waits for #39 to merge and for pilot
evidence of a delivery problem · nothing here is implemented in code · assessed against `main` at `48b04b5`

## Recommendation

Do not build context discovery, retrieval, injection or alignment checks in GAE. Claude Code and Codex already load
project instructions, and a model judges relevance better than rules can.

1. **Now, no code:** put a short product-context section where both agents read it.
2. **Then, one small change:** make `gae doctor` report which instruction files each agent would load, and warn when
   shared context does not reach one of them.

Do step 2 only after the false-block work (#39) merges, and only if the pilot diagnosis below shows a delivery problem
or a second repository shows one.

## The problem, separated

"I had to re-explain the product" has four possible causes. They need different fixes.

| Cause | Fix | Can GAE help deterministically? |
| --- | --- | --- |
| Never written down | Write it | No. It can only note that nothing was found, without knowing what is needed. |
| Written, but the agent never loaded it | Fix delivery | **Yes** |
| Loaded, but stale or contradictory | Edit the docs | Barely. Claude Code's `/doctor prompt-audit` already looks for this. |
| Loaded, but not followed | Sharper wording, review | No |

Which of these happened in the warehouse application is **not yet known**. I have not inspected that repository.

## What exists today

| Need | Native agents | GAE | Gap |
| --- | --- | --- | --- |
| Shared instructions | Both load `AGENTS.md`; Claude Code also loads `CLAUDE.md` and path-scoped rules | `doctor` checks that a file exists | Delivery is not checked |
| First draft of context | `/init` reads the code and existing rule files | none | none worth filling |
| Task objective and limits | Issue text, plan mode | Task Contract: objective, constraints, scope, acceptance ([architecture](../architecture.md#task-contract-pilot)) | Constraints are shown as text, not compared |
| Phase and architecture conflicts | Model judgment, if the context is loaded | Committed paths against declared scope | Semantic conflicts need judgment |
| Stale or conflicting docs | `/doctor prompt-audit` (Claude Code) | none | Codex side only |

### A concrete gap, observed

By default Claude Code reads `AGENTS.md` only when there is **no** `CLAUDE.md` or `CLAUDE.local.md` in the working
directory or above ([docs](https://code.claude.com/docs/en/memory)). A repository with both, where `CLAUDE.md` does not
import `AGENTS.md`, gives Codex the shared rules and Claude Code none of them. Running `/init` or adding personal notes
can cause this.

In a scratch repository built that way, `gae doctor` built at `fdb01b2` (#39) printed `ok agent instructions present`.
The loading behavior itself is taken from the documentation; I did not run a live agent session to confirm it.

Two related cases, also from documentation only:

- Codex stops adding instruction files at 32 KiB by default ([docs](https://learn.chatgpt.com/docs/agent-configuration/agents-md)).
- A `CLAUDE.md` that pulls in `@docs/product.md` delivers it to Claude Code. Codex's documentation describes no such
  import, so Codex should be assumed to see only the line.

## Step 1: use what exists (no code)

A short section in the application's `AGENTS.md`. An agent drafts it from the repository; the owner corrects it. The
owner answers questions instead of writing a document.

### 1. Record what went wrong first

Before drafting, list each thing you had to re-explain. Do this first so the new section does not colour your memory.

| Correction you gave | Never written · not loaded · stale or conflicting · ignored | Where it was written, if anywhere |
| --- | --- | --- |

Keep this list private. It is also the test for the section: each "never written" or "stale" row needs a line or a
pointer.

### 2. Ask one agent to draft

Run this in the application repository:

```text
Draft a "Product context" section for AGENTS.md. Do not edit any file yet.

Read the README, existing instruction files, docs, decision records and recent commit messages.
Use this shape, at most 25 lines:

## Product context
- Product and users:
- Core user journey:
- Current phase, and what "done" means for it:
- Not now:
- Constraints that hold for every task:
- Read before changing <area>: <path>

Rules:
- State only what a file in this repository says, and give me the source path for each line.
- Point to existing documents instead of copying them.
- Do not infer the product vision, phase or priorities from the code. Where no document says, write
  UNKNOWN and ask me.
- If two sources disagree, show both and ask me which one holds.
- Ask at most five questions, most consequential first.
- Include no secrets, personal data or local paths.
```

The sources are for your review; they need not stay in the section.

### 3. Review and keep it small

- Every line should change what an agent would do. Delete the rest.
- No `UNKNOWN` remains: answer it or remove the line.
- "Not now" names concrete things, such as accounts, a backend or sync, only if you decided they wait.
- Build commands, code style and task status belong elsewhere.

### 4. Make sure both agents get it

- If the repository has a `CLAUDE.md`, `.claude/CLAUDE.md` or `CLAUDE.local.md`, have it import `AGENTS.md`. The path
  is relative to the importing file: `@AGENTS.md` at the root, `@../AGENTS.md` inside `.claude/`.
- Start a fresh session in each agent and ask: "Without reading files, what is this product, what phase is it in, and
  what is out of scope?" Claude Code also lists loaded files under `/context`. One correct answer shows the text
  arrived in that session, not that it will be followed.

### Per task and upkeep

- Write `## Objective` and `## Acceptance criteria` in the issue, and `Constraints:` under `## Handoff`.
  `gae doctor --task-context` already reports them. A `Constraints:` line under `## Objective` is **not** picked up.
- Change the section when the phase changes, or when you give the same correction twice.

## Step 2: instruction reach in `gae doctor`

Report only. No new command, catalog entry, `gae.yaml` field, hook, network or model call. The exit status does not
change. A catalog entry is avoided because changing the catalog breaks existing digest pins.

Proposed output (illustrative):

```
Instruction files (predicted from documented defaults at this directory)
  Claude Code  CLAUDE.md
  Codex        AGENTS.md (5.6 KiB of 32 KiB)
  warn  AGENTS.md is not loaded by Claude Code: CLAUDE.md exists and does not import it.
        Add "@AGENTS.md" to CLAUDE.md.
```

Three warnings, nothing else:

1. `AGENTS.md` is shadowed for Claude Code.
2. One agent has no project instructions while the other does.
3. Codex's instruction chain exceeds its default limit.

It replaces the current `agent instructions present` line. It reports what the documented defaults predict, not what a
session loaded: user settings (Claude Code's "Project instructions", Codex fallback names and size limit) can change
the result and are not read. Vendor behavior can change between versions.

The existing `architecture context present` check expects `docs/adr` or `docs/architecture.md`. That assumes one
documentation layout; consider making it a `note`, in the same change or not at all.

**Acceptance cases**, to be written or reviewed independently before coding: only `AGENTS.md`; both without an import
(warn); both with `@AGENTS.md`; an import inside a code span (warn, it is not an import); symlinked `CLAUDE.md`; only
`CLAUDE.md` (warn for Codex); `CLAUDE.local.md` alone beside `AGENTS.md` (warn); invoked from a subdirectory;
`AGENTS.override.md`; chain over 32 KiB; neither file; exit status unchanged throughout.

## Rejected

| Idea | Why not |
| --- | --- |
| Inject context with `SessionStart` hooks | Duplicates what both agents load, adds tokens, and needs hook trust. |
| Retrieve task-relevant documents | Agents already search; path-scoped rules and nested files cover the rest. |
| Score "context readiness" | Missing product context cannot be judged without a model or a required layout. |
| Detect phase or architecture conflicts | Subjective. Leave it to the agent with the "Not now" list, and to the reviewer. |

## The six questions

1. **Added value:** one thing native tools do not report, as far as I found: whether the two agents receive the same
   shared instructions. Everything else is writing the context down.
2. **Reuse:** `gae doctor`, the Task Contract, `AGENTS.md`, the adoption pilot's measurement protocol.
3. **Smallest enhancement:** the three warnings above.
4. **First use:** run `gae doctor`; see that one agent is missing the shared rules, with a one-line fix. If nothing is
   wrong, the value is nil and the output says so in two lines.
5. **Overhead:** file reads only, no model tokens, no setup. The context section costs tokens in every session: a
   rough estimate is 300 to 600 for up to 25 lines.
6. **Validation:** below.

## Pilot in the warehouse application

1. **Diagnose first (about 30 minutes).** List each thing you had to reintroduce and put it in one of the four causes.
   Check whether the repository has both `CLAUDE.md` and `AGENTS.md`.
2. **Apply step 1.**
3. **Paired runs** using the [adoption pilot protocol](../pilots/second-repository.md#paired-measurement-protocol): the
   same task from the same commit, with and without the context section, once per agent. Record how often you had to
   correct product, phase or architecture assumptions, rework cycles, and tokens where the agent reports them.

This measures the value of **written context**, not of GAE. Keep the two apart: GAE earns step 2 only if its check
finds a delivery problem you had not noticed.

**Stop rules:** if the diagnosis is mostly "never written" or "not followed", and neither repository has a delivery
problem, do not build step 2. If the paired runs show no fewer corrections, shorten or drop the context section.
