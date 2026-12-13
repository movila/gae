# Protected PR gate

Part of the [GAE documentation](../README.md#documentation). Moved from the README unchanged except for heading levels and link paths.

The [manual workflow](../.github/workflows/gae-gate.yml) runs from a protected `main` commit. It builds GAE and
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

The gate checks changed paths, verifies submitted evidence and requires non-author review for approval-class
findings by default. A repository can set `spec.ci.allowApprovalWithoutReview: true` in the trusted `gae.yaml`
to keep those findings visible without requiring an approving reviewer. Hard policy denials, evidence validation
and required attestations still block the gate on failure. The gate reads this setting from protected `main`.

### GAE repository exception

GAE enables this setting because the non-author requirement blocked approval-class changes for the solo
maintainer. The maintainer explicitly accepted reduced authorization assurance. A successful status in this
configuration records evaluation of the changes and evidence. It does not attest to an independent review
or human-only authorization. Agents sharing the maintainer's credentials can act under that same identity.

For this bootstrap only, the maintainer authorized temporarily removing `gae/protected-pr` from the required
checks while retaining the PR requirement, `test`, strict up-to-date checks, and the other branch protections.
Restore the original App-backed check immediately after the bootstrap merge, or on failure. Record the before
and after ruleset and verification in the bootstrap PR. Review decisions and any later withdrawal are separate
from the published commit status.

When running `gae ci check` directly, run it from the trusted policy checkout, with both Git revisions
available. The [legacy Actions example](../examples/github-actions/gae-gate.yml) demonstrates a review-triggered
advisory check and runs in the PR checkout.
