# Proposal for solo maintainer authorization

Status **Proposed**

## Problem

Agent-created PRs use the maintainer's GitHub account. GitHub records that account as the PR author. The
[protected PR gate](../pr-gate.md) currently requires a review from another account for any approval-class finding.
The GitHub ruleset already allows zero approving reviews and requires a PR, an up-to-date branch, and both
`test` and `gae/protected-pr`.

## Approval modes

Load the mode from `gae.yaml` on protected `main`. Keep `non-author-review` as the default. In opt-in
`owner-authorization` mode, pin a dedicated repository owner's public signing key in the same trusted configuration.
Fail closed on invalid mode or key settings.

- Ordinary changes still need to pass CI and evidence validation.
- Owner authorization covers **approval-class file changes and evidence entries**. Sensitive paths include GAE
  configuration, policy packs, hook configuration, gate and release workflows, and the approval trust settings.
  Classify these paths explicitly in trusted policy, including both paths of a rename. Show the paths and the
  evidence approval reasons in the gate report so the owner can review the actual scope.
- Denied changes, missing required evidence, broken chains, and failed required attestations still fail. Do not
  accept an approval to skip a check or suppress a finding. Optional Claude or Codex reviews are labeled **AI review**
  and have no approval authority.

## Authorize a PR

1. The owner creates a placeholder comment on the PR and supplies its ID to the protected workflow. The workflow
   shows the repository ID, PR number, candidate SHA, policy SHA, comment ID, and what needs approval.
2. Outside agent sessions, the owner reviews the change and signs a versioned statement binding those identifiers,
   an approve decision, and an expiry within 24 hours. Use an OpenSSH detached signature under a namespace specific
   to GAE PR approvals. Put the statement and signature in that comment.
3. The protected workflow fetches the designated comment, verifies the signature with the pinned key, and checks
   every field and the expiry. Recheck the base SHA, head SHA, and comment just before publishing. The dedicated
   App keeps publishing `gae/protected-pr`. Record the approval method, signer fingerprint, comment ID, revisions,
   and result in the run summary. A change to the candidate or policy needs fresh authorization. A change to the
   trusted key or approval policy is evaluated using the settings already on protected `main`.

Treat comment contents as untrusted data and bound their size. An account-level click or comment uses the same
GitHub identity as the agents. GitHub also exposes deployment approvals to authorized API tokens. The signature
adds a separate credential and relies on the private key staying outside agent control.
See [GitHub's deployment approval API](https://docs.github.com/en/rest/actions/workflow-runs#review-pending-deployments-for-a-workflow-run)
and [ADR 0003](../adr/0003-hooks-are-soft-controls.md).

## Withdrawal and status updates

To revoke, delete the designated approval comment. Because its ID is signed, reposting the old statement in
another comment cannot restore authorization. Edits that alter the signed record invalidate it. A replacement
approval needs a new signed statement. The protected default-branch workflow watches approval comment edits
and deletions. For an affected PR, the App replaces any success that depended on the withdrawn record with
`pending`, then reevaluates and publishes `failure` if authorization is missing. Serialize status writes per
candidate SHA, and re-fetch the record before any success so an older run cannot reinstate withdrawn approval.
Keep a manual invalidation dispatch for missed events. Confirm the blocking status before treating withdrawal as
effective. [GitHub comment events](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#issue_comment)
and [commit statuses](https://docs.github.com/en/rest/commits/statuses#get-the-combined-status-for-a-specific-reference)
describe the event and status behavior.

GitHub statuses are commit-scoped and do not expire automatically. The signature expiry limits acceptance on
evaluation. A scheduled reconciliation checks for expired approvals and replaces their statuses. Event handling
and scheduled runs have a delay, so this is not an immediate merge-time revocation or expiry guarantee. The
pilot must measure that window, exercise missed-event recovery, and confirm how the same head SHA on another PR
affects enforcement. Settle those limits before enabling required owner authorization for sensitive changes.

## Initial rollout

1. Test the verifier and status handling without publishing to the production gate. Exercise routine PRs, sensitive
   paths, evidence approval, denied changes, invalid evidence, wrong or stale signatures, comment replay, expiry,
   and revocation racing publication. Verify the owner's separate signing credential.
2. Prepare one reviewed bootstrap PR for the verifier and pinned key. The current gate still governs this PR. A
   non-author review can authorize it under the existing rules if a reviewer is available. For a solo rollout,
   separately authorize an exact bootstrap PR, base SHA, and head SHA. Use a temporary required check from a
   trusted publisher that evaluates the same deny and evidence checks and permits only that tuple with the
   verified owner authorization. Require and verify that check before replacing the current GAE context for the
   migration. The branch must remain protected, and `test`, the PR requirement, and the up-to-date requirement
   stay in force. Other PRs cannot pass the temporary check.
3. After the bootstrap merge, exercise the signed and revoked paths from protected `main`. Restore and verify the
   existing App-backed `gae/protected-pr` requirement before removing the temporary check. If migration stalls,
   restore the original rule and leave merges blocked. Record the bootstrap commit, signer, and ruleset changes.

Get explicit approval for the bootstrap procedure before changing repository settings. The migration check permits
one reviewed PR. PR #19 will still need its own owner authorization after rollout.
