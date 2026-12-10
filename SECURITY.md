# Security policy

GAE is a governance tool for coding agents, so a bypass of one of its controls matters. Thank you for reporting one
responsibly.

## Reporting a vulnerability

**Please do not open a public issue.** Use GitHub's private reporting:

**[Report a vulnerability](https://github.com/movila/gae/security/advisories/new)**

Include what you did, what you expected GAE to do, what it did instead, and the version (`gae version`) or commit.
A failing test case, a hook payload, or an evidence file is the most useful thing you can attach.

This is a small project. I will read reports and reply as soon as I can, but I cannot promise a response time or a fix
schedule. Please give me a reasonable chance to fix something before disclosing it publicly.

## Supported versions

GAE is a pre-1.0 prototype with no release yet. Only the `main` branch is supported. Once releases exist, the latest one
will be listed here.

## What counts as a vulnerability

Reports of this kind are in scope:

- **A control does what its documentation says it does not.** For example: an action the policies deny that an agent
  can still get through the *documented* hook path, a `deny` that is reported as `allow`, or a hook that fails open on
  input it should reject.
- **The CI gate passes something it claims to stop.** For example: a denied file change, an approval-class change with no
  non-author approval, or tampered, unsigned or unattested evidence that is accepted.
- **Integrity of evidence or releases.** For example: a hash chain, HMAC or Sigstore attestation that verifies after the
  file was modified, or an installer that makes a binary executable without passing its digest and provenance checks.
- **Injection or path handling** in the CLI, the installer (`scripts/install.sh`) or the build script.

## What does not count

The README documents these limits deliberately, so reports of them alone are not vulnerabilities (though suggestions for
better mitigations are welcome as ordinary issues):

- **Hooks are a soft control, not a security boundary.** The shell classifier is best effort. A script, an interpreter or
  an alias can do what a blocked command does. Hard controls (sandboxing, scoped IAM, protected branches, required CI
  checks) must back every policy that matters.
- **Unsigned evidence only protects against accidents.** Without `GAE_EVIDENCE_KEY` or an attestation, anyone who can write
  the log can rebuild its SHA-256 chain, and an agent running as the same user can read a key held in its environment.
- **Tools the agent runtime never routes through a hook**, or events a tool does not document (for example, whether Codex
  or Claude Code fire `PostToolUse` for declined calls).
- **Approval outcomes cannot be observed.** No hook event records whether a person approved or declined a prompt, so
  "never ran" is an inference.
- **A repository that does not enable the required settings** (a required status check, CODEOWNERS on governance files,
  pinned installs, tag protection) is not protected by GAE.

If you are unsure which side of the line a finding falls on, report it anyway.
