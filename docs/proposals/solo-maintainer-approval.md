# Proposal for solo maintainer approval

Status **Proposed**

## Problem

Agent-created PRs use the maintainer's GitHub account. GitHub records that account as the PR author, and the
[protected PR gate](../pr-gate.md) requires a review from another account for approval-class findings. A second
agent can review the code. Its access to the same GitHub account provides the same authority as the first agent.

## First pilot

Keep the existing review policy by default. For an opted-in repository with one maintainer, let a verifiable
maintainer signature satisfy approval-class **evidence** findings. A deny, invalid or missing required evidence,
or an approval-class file change still follows the current gate rules.

1. The protected workflow displays the repository ID, PR number, candidate commit, policy commit, and the reason
   the approval is needed. The maintainer verifies the diff and these values.
2. The maintainer signs a versioned approval statement with a dedicated signing key outside agent sessions.
   The statement binds the decision to this repository, PR, candidate commit and policy commit. It expires within
   24 hours. Submit the statement and detached signature in a comment on the PR.
3. The protected workflow verifies the signature against the public key pinned in protected configuration,
   checks the exact scope and expiration, and rechecks the PR revisions before publishing. Record the method,
   signer fingerprint, comment ID, and evaluated revisions in the Actions summary.

Use OpenSSH detached signatures with a namespace specific to GAE PR approvals. Treat comments as untrusted input.
Parse only the defined statement format, bound input sizes, validate the expiry, and require an exact match for
each field. Evaluate the candidate normally. Accept the signature only when the gate's sole remaining requirement
is evidence approval. A new candidate or policy revision requires a new signature. Dispatch the gate again when
an approval is withdrawn from an open PR. Expiration or deletion affects subsequent evaluations. A GitHub commit
status persists until it is replaced, so revocation of a published status needs its own handling before this is
enabled as a required-check approval path.

## Checks and rollout

- Exercise valid approval and rejection for unsigned, malformed, expired, changed-head, changed-base, wrong-PR,
  wrong-repository, and untrusted-signer cases. A valid signature still leaves deny, invalid evidence, and
  protected-file review results in effect.
- Run a synthetic fixture through the protected workflow before enabling approval publication. Verify the
  maintainer's real key separately without placing the private key in an agent workspace.
- The first workflow and trusted-key configuration changes still need to clear the current protections. Decide
  how to authorize that initial rollout separately. The pilot cannot approve its own introduction.

An account-level approval button or a comment by the owner proves control of the shared GitHub identity. GitHub's
deployment approval API also accepts authorized tokens. The signing key provides a separate credential for the
maintainer's decision. This design depends on the key staying outside agent control.

See [ADR 0003](../adr/0003-hooks-are-soft-controls.md) for the local hook trust model.
