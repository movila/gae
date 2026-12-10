# Governed Agentic Engineering (GAE)

**One governance framework. Any coding agent.**

GAE separates engineering governance from the agents doing the work, the way OPA separates policy from applications.
Tool calls from a coding agent are normalized into a **canonical action**, evaluated by **OPA/Rego** policy packs, and
answered with `allow`, `deny` or `approval`. Policies are written once and shared across agents.

> Status: Phase 1 prototype. Two adapters (Claude Code, Codex), four reference policy packs, no enterprise control plane yet.

```
agent tool call ──► adapter ──► canonical action ──► OPA (Rego packs) ──► allow | deny | approval
 (Claude Code,    (normalize)   spec/action.schema.json                       │
  Codex)
                                                                   evidence log (.gae/sessions/)
```

## Quick start

Requires Go ≥ 1.23 and, for policy tests, the `opa` CLI.

```bash
go build -o bin/gae ./cmd/gae
./bin/gae init                          # writes gae.yaml
./bin/gae agent configure claude-code   # PreToolUse hook in .claude/settings.json
./bin/gae agent configure codex         # PreToolUse hook in .codex/hooks.json (then run /hooks in Codex to trust it)
./bin/gae doctor                        # readiness checks
./bin/gae eval -f examples/action-terraform-apply.json
```

## What the reference policies do

| Pack | Rules |
| --- | --- |
| `core` | Decision precedence (deny > approval > allow > default deny); baseline allowed actions; MCP servers need to be approved |
| `security` | Deny secret/`.env`/key/SSH paths; agents cannot edit `gae.yaml`, `.gae/`, `.claude/settings*.json` |
| `infrastructure` | Deny local `terraform apply`-style changes; deny production cloud access; approval for non-prod cloud changes |
| `delivery` | Deny force pushes and pushes to protected branches; approval for PR merges; optional task-id requirement |

Run the policy tests with `opa test policies -v`, and the Go tests with `go test ./...`.

## Design rules

- **Trusted attributes.** Environment, principal and task id come from `gae.yaml` / the runtime, never from the agent.
- **Fail closed.** If the hook cannot parse input or compile policy it returns `deny`. Unknown tools are denied by default.
- **Policy is agent-independent.** Only `internal/normalize` knows about a vendor's tool names.

## Agent adapters

| | Claude Code | Codex |
| --- | --- | --- |
| Hook config | `.claude/settings.json` | `.codex/hooks.json` (must be trusted via `/hooks`) |
| Shell / MCP | `Bash`, `mcp__*` | `Bash`, `mcp__*` |
| File edits | `Edit`, `Write`, ... with `file_path` | `apply_patch`; paths parsed from the patch text |
| `allow` / `deny` | supported | supported |
| `approval` | `ask` (prompts you) | **blocked** by default (Codex `PreToolUse` cannot `ask`); with `--defer-approval`, handed to Codex's own prompt (see below) |

`internal/parity` asserts that the same actions get the same policy decision from both adapters.
The only intended difference is how `approval` is surfaced.

### Codex approvals

`gae agent configure codex` installs three hooks: `PreToolUse` (every call), `PermissionRequest` (only when Codex is
about to prompt you) and `PostToolUse` (after a tool ran; it only records, it never answers). `PermissionRequest` can only **deny** in GAE; it never auto-approves, because that would skip the
review an `approval` decision exists to guarantee.

- Default: `approval` is blocked in `PreToolUse`. Safe, but you cannot approve anything.
- `gae agent configure codex --defer-approval`: `PreToolUse` stays silent on `approval`, and Codex shows its normal
  prompt. **Gap:** `PermissionRequest` "doesn't run for commands that don't need approval". If Codex's approval policy or
  sandbox decides a call needs no prompt, an `approval`-class action (e.g. `gh pr merge`) runs unreviewed. The docs do
  not say how `never`/`on-request` policies interact, so test this against your own Codex settings before relying on it.

Codex-specific gaps (from its hook docs): hosted tools such as web search are not intercepted, `write_stdin`
does not re-run the hook, and some tool paths can skip hooks. Hooks are not an enforcement boundary there either.

## Protected PR gate

The [manual workflow](.github/workflows/gae-gate.yml) runs from a protected `main` commit. It builds GAE and
loads `gae.yaml` from that commit, resolves the candidate SHA through GitHub, and reads the candidate's diff
and evidence from Git objects. The workflow leaves the candidate tree unchecked out. Its public summary
records both revisions and aggregate results.

Start with the **GAE protected PR gate** workflow on `main`. Enter a PR number and leave
`publish_status` disabled for the pilot. The PR must target `main` and include the current `main` commit.
Verify an allowed change, a denied change and a proposed edit to `gae.yaml` under the active policy.

To enable the required check after the pilot:

1. Create a GitHub App with **Commit statuses** write permission and install it only on this repository.
2. Create the `gae-status` environment with a deployment branch rule for `main` and no tag rule. Set its
   `GAE_APP_CLIENT_ID` variable and `GAE_APP_PRIVATE_KEY` secret. The publisher runs in a separate job.
3. Run the workflow with `publish_status` enabled. Confirm that the app published `gae/protected-pr` on the
   evaluated commit. Require that context from the dedicated app in the `main` ruleset and require the PR
   branch to be up to date with `main`.
4. Dispatch the workflow again after a PR update. The merge ruleset requires a result on the latest commit.
   If the gate needs to be taken out of service, remove its required context while leaving the baseline
   branch protections active.

The gate checks changed paths, verifies submitted evidence and uses the existing non-author review rule
for approval-class findings. Review decisions are evaluated at run time. Review revocation and governing
the exact deployment action are separate from this commit status.

When running `gae ci check` directly, run it from the trusted policy checkout, with both Git revisions
available. The [legacy Actions example](examples/github-actions/gae-gate.yml) demonstrates a review-triggered
advisory check and runs in the PR checkout.

## Evidence: proving what the agent did

Every hook decision is appended to a per-session, hash-chained log at `.gae/sessions/<session>.jsonl` (git-ignored by
`gae init`). Each entry holds the full canonical action, the decision and the hash of the previous entry.

```bash
gae evidence export     # verify, then copy session logs to gae-evidence/ (commit them with the PR)
gae evidence verify gae-evidence/*.jsonl
```

`gae ci check` then, for evidence files **added or changed in the PR**:

1. **Verifies each chain.** Edited, removed or reordered entries fail. An entry removed from the middle is caught;
   truncating the *end* of a log is not.
2. **Re-evaluates every logged action with CI's policy.** An action the agent's machine logged as `allow` that CI would
   not allow fails the gate. This catches local policy or config that was weakened or bypassed.
3. **Requires evidence when commits look agent-authored** (message matches `spec.ci.agentCommitPatterns`: `Co-Authored-By`
   trailers for Claude/Codex/Copilot/Cursor, a `GAE-Agent:` trailer, or "Generated with Claude Code").
4. **Requires a non-author approval** if the evidence contains approval-class actions (e.g. a PR merge was requested).

**Trust model.** Without a key the log is plain SHA-256: anyone who can write the file can rebuild the chain, so it only
guards against accidents. `GAE_EVIDENCE_KEY` (HMAC) raises the bar but is only as secret as the key: an agent running as
the same user can read an env var or file the hook can. For real assurance use attestations.

### Attestations (Sigstore)

A person signs the exported evidence; CI verifies **who** signed it. The signed object is the file's exact bytes, so editing
it or truncating its tail after signing invalidates the signature (the hash chain alone cannot detect truncation).

```yaml
# gae.yaml
spec:
  ci:
    attestation:
      required: true
      mode: keyless                    # default
      identities:                      # exact issuer + subject, no patterns
        - issuer: https://accounts.google.com
          subject: you@example.com
```

```bash
gae evidence export --sign    # you, in your own terminal: browser OIDC login, writes <file>.bundle (cosign)
```

- **Keyless (recommended).** The signature is bound to your OIDC identity through a Fulcio certificate and a Rekor
  transparency-log entry. An agent cannot produce it without completing your login. CI runs
  `cosign verify-blob --certificate-identity … --certificate-oidc-issuer …` for each allowed identity; none match → fail.
- **Key mode** (`mode: key`, `gae evidence export --sign --key cosign.key`) is for air-gapped setups. The public key is
  pinned *inline* in `gae.yaml`, so swapping it needs the human approval governance changes already require. It is
  weaker: there is no transparency log (`--insecure-ignore-tlog`), and a private key file the agent can read defeats it.
- **Fails closed.** `required: true` with no identities, a missing bundle, a missing `cosign` binary, or an unknown mode
  all fail the gate; nothing is skipped.
- **Agents cannot sign.** `cosign sign*`/`attest*` and `gae evidence export --sign` are classified `evidence.sign` and
  denied for a local agent. That is a soft control (a script can still call cosign); the real protection is that keyless
  signing needs your interactive login, so do not run it with ambient cloud/OIDC credentials an agent session can reach.
- Needs the `cosign` CLI (v3 tested) on the signer's machine and in CI.
- **Tested here:** key-mode sign/verify, tamper and wrong-key rejection, and the exact `cosign verify-blob` arguments used
  for keyless (via a stand-in binary). **Not tested here:** a real keyless login and Rekor/Fulcio verification, which need
  an interactive OIDC sign-in and network access to Sigstore.

### Execution records (Claude Code and Codex)

The `PostToolUse` hook adds an entry whenever a tool actually ran. For Claude Code, `gae agent configure claude-code`
installs it for both `PostToolUse` (success) and `PostToolUseFailure` (the tool started and failed, e.g. a non-zero Bash
exit); both count as "executed", otherwise a failing command would look as if it never ran. `gae ci check` then compares what hooks decided with
what executed, per session (this only applies when a session has `PostToolUse` entries; otherwise nothing is inferred):

| Finding | Meaning |
| --- | --- |
| ran although `PreToolUse` denied it | the hook failed open (error, timeout) or was bypassed |
| ran although the `PermissionRequest` hook denied it | same, for the approval path |
| ran with no `PreToolUse` decision recorded | hook missing, disabled or untrusted, or a gap in the log |
| executed but CI policy denies it | the agent's machine ran weaker policy than CI |

It also reports `N approval-class call(s) never ran`. **Read that carefully:** no hook event in Claude Code or Codex
records whether a person approved or declined a prompt (Codex `PermissionRequest` fires *before* the answer; neither tool
puts an approval field in `PostToolUse`). "Approval-class, then never ran" is an *inference*: it may have been declined,
blocked by the adapter (Codex cannot `ask` from `PreToolUse`), or abandoned. "Approval-class, then ran" cannot distinguish a
human approval from an auto-approval. Do not treat either as proof of human review;
the review that counts is still the non-author approving PR review that CI requires.

Calls are matched through `tool_use_id` (`PreToolUse` ↔ `PostToolUse`). **Unverified:** neither Codex's nor Claude Code's
docs state that the id is identical across the two events (their examples show the same placeholder). If it is not, every
executed call would be reported as "ran with no `PreToolUse` decision", which makes the problem obvious rather than silent.
Check it on your own install with `scripts/capture-hook-payloads.sh`. `PermissionRequest` has no id, so it is matched by turn id, tool name and a digest of the command. Limits:
Neither tool documents whether `PostToolUse` fires for denied or declined calls (Claude Code's docs say it fires after a tool
"completes successfully" and that `PostToolUseFailure` does not fire for permission denials), and not every tool path is
guaranteed to fire hooks. A cancelled running tool does not fire `PostToolUseFailure` in Claude Code, so an interrupted call
can look like it never ran.

Still not covered: an agent commit with no trailer needs no evidence (attestation, when required, applies only to evidence files in the PR); a log proves what hooks *decided*, not what
actually ran (a shell call the classifier missed, or a tool the agent runtime never routed through a hook); and CI cannot
see actions that never touched the PR.

## Releases: installing gae pinned and verified

The gate judges pull requests, so a PR must not be able to weaken the gate that judges it. That means installing a
released binary, never building from the PR's source or fetching "latest".

**Publishing** (`.github/workflows/release.yml`, on a `vX.Y.Z` tag): runs the tests, builds with `scripts/release-build.sh`
(five platforms, `CGO_ENABLED=0 -trimpath`), writes `SHA256SUMS`, and attaches a GitHub **build-provenance attestation**
(Sigstore-backed) to every binary and the checksum file. Builds are reproducible for a given source and Go toolchain
(two builds, and a build from a copy in another directory, produced identical checksums).

**Installing** (`scripts/install.sh`, vendored into your repo at `.github/gae/install.sh` and protected by CODEOWNERS):

```bash
.github/gae/install.sh --repo movila/gae --version v0.1.0 --sha256 <digest from the release's SHA256SUMS>
```

Nothing becomes executable until **both** checks pass, in this order:

1. the downloaded file's SHA-256 equals the digest you pinned, so you get exactly the bytes you reviewed;
2. `gh attestation verify` confirms it was built by `movila/gae`'s `release.yml`, from `refs/tags/<version>`, on a
   GitHub-hosted runner (`--deny-self-hosted-runners`), so you know where those bytes came from.

It then checks that the binary reports the version you asked for. The version must be an exact `vX.Y.Z`, the repo must be
a valid `OWNER/REPO` (path tricks such as `../x` are rejected), and the digest pin is mandatory. A missing `gh`, digest
mismatch or provenance failure leaves nothing installed. `scripts/install_test.sh` covers all of these.

**Tested here:** the build script, reproducibility, and every branch of the installer, with a stand-in `gh` so the
arguments it receives are asserted. **Not tested here:** the release workflow on GitHub, `attest-build-provenance`, and a real
`gh attestation verify`, because they need a published repository, tag and release. Treat the first real release as the test
of that path, and run `gh attestation verify` by hand once before relying on it.

Before the first release:
- Fill in the pinned digest: `GAE_SHA256` in the gate workflow comes from the first release's `SHA256SUMS`.
- Pin every `uses:` in the workflows to a full commit SHA. Tags can be moved; I did not look SHAs up offline.
  `attest-build-provenance` v4 is documented as a wrapper over `actions/attest`; confirm the current recommendation.
- Protect `.github/workflows/release.yml` and require reviews for tag creation (a tag ruleset), since whoever can push a
  matching tag can publish a release that passes provenance checks for this repository.

Provenance proves *which workflow built the bytes*, not that the source was reviewed or free of defects.

## Soft controls vs hard controls

A hook is **not a security boundary**. GAE's shell classifier is best-effort: `python -c "..."`, scripts, or aliases can
do what a blocked command does. Treat GAE decisions as *soft controls* (guidance and interception) and back every policy
that matters with *hard controls*: sandboxing, scoped/temporary IAM credentials, protected branches and mandatory CI
gates. GAE should tell you where those are missing (`gae doctor` is the start of that).

## Layout

```
spec/            JSON schemas: canonical action, decision
policies/        Rego packs + tests (embedded in the binary)
internal/        engine (embedded OPA), normalize (vendor → canonical), config (gae.yaml),
                 ci (PR gate), evidence (hash-chained logs), attest (Sigstore), parity (cross-agent tests)
cmd/gae/         CLI: init, eval, hook, agent configure, ci check, evidence, doctor, version
scripts/         release-build.sh, install.sh (+ tests), capture-hook-payloads.sh
.github/         release and CI workflows for this repo
examples/        sample actions
```

## Roadmap

1. **Phase 1 (this repo):** canonical action, OPA integration, Claude Code adapter, reference policies, decision logs.
2. ~~Codex adapter~~ and ~~`PermissionRequest` approvals~~ (done, with the gap above). ~~CI approval gate~~ (done, file-level). ~~Decision-log evidence~~, ~~Sigstore attestations~~, ~~pinned verified releases~~ (scripted, untested on GitHub) and ~~execution records for Codex and Claude Code~~ (done). Next: publish a first real release and verify the provenance path end to end on GitHub.
3. Task contracts, shared context resolution, CI gates, readiness scoring.
4. Central policy distribution (OPA bundles), identity, telemetry, dashboards.

## License and security

Licensed under the [Apache License 2.0](LICENSE). To report a vulnerability, see [SECURITY.md](SECURITY.md); please do not
open a public issue.
