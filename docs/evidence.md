# Evidence, attestations and execution records

Part of the [GAE documentation](../README.md#documentation).

## Evidence: proving what the agent did

Every hook decision is appended to a per-session, hash-chained log at `.gae/sessions/<session>.jsonl` in
the worktree root. `gae init` adds the log directory to `.gitignore`. Each entry holds the full canonical
action, the decision and the hash of the previous entry.

```bash
gae evidence export     # verify, then copy session logs to gae-evidence/ (commit them with the PR)
gae evidence verify gae-evidence/*.jsonl
```

Export uses the worktree's configuration and normally reads and writes relative to its root. For logs
recorded by an older version in a subdirectory, run `gae evidence export` from that directory to select
those logs and resolve the relative destination there. Export from the worktree root to select current
root logs, even when a legacy subdirectory contains a log with the same session ID.

`gae ci check` then, for evidence files **added or changed in the PR**:

1. **Verifies each chain.** Edited, removed or reordered entries fail. An entry removed from the middle is caught;
   truncating the *end* of a log is not.
2. **Re-evaluates every logged action with CI's policy.** An action the agent's machine logged as `allow` that CI would
   not allow fails the gate. This catches local policy or config that was weakened or bypassed.
3. **Requires evidence when commits look agent-authored** (message matches `spec.ci.agentCommitPatterns`: `Co-Authored-By`
   trailers for Claude/Codex/Copilot/Cursor, a `GAE-Agent:` trailer, or "Generated with Claude Code").
4. **Reports approval-class actions** (e.g. a PR merge was requested). The gate requires non-author approval by
   default. Repositories can explicitly make these findings advisory for merge eligibility in the
   [trusted gate configuration](pr-gate.md#gae-repository-exception).

**Trust model.** Without a key the log is plain SHA-256: anyone who can write the file can rebuild the chain, so it only
guards against accidents. `GAE_EVIDENCE_KEY` (HMAC) raises the bar but is only as secret as the key: an agent running as
the same user can read an env var or file the hook can. For real assurance use attestations.

## Personal information in evidence

Raw logs in `.gae/` are private and stay local; publishing one is a separate, deliberate export. A log holds each
action as recorded, including command text and file paths. `gae evidence export` copies it unchanged, so it can carry
home or temporary directory paths, user names, email addresses or anything else typed into a command. Keyless signing
also records the signer's identity, often an email address, in the public Sigstore transparency log.

In a public repository, check each exported file before committing it, and read what it records:

```bash
python3 scripts/privacy_check.py gae-evidence/<session>.jsonl
```

The script ships with this repository, not with the `gae` binary. It matches known shapes only. Editing a log breaks its
hash chain, so leave a file that holds such data uncommitted.

**Future Control Catalog capability (Protect, not implemented): privacy-safe evidence export.** A repository would
choose what to detect (paths, email addresses, machine identifiers, credential shapes) and whether to warn, block or
replace. It must keep today's guarantees: the published file verifies as a hash chain, CI can re-evaluate every action,
and an attestation covers the exact published bytes. So replacement has to happen before an entry is hashed, or produce
a separately verifiable file that says it was derived; it never rewrites an exported or signed log.

## Attestations (Sigstore)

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

## Execution records (Claude Code and Codex)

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
the gate reports approval-class evidence according to the repository's trusted review setting.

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
