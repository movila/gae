# GAE-ARC-001: post-adoption baseline

Measured at `7d39c18` (#30), the commit that adopted the control in `warn` mode. Companion to the
[pre-adoption results](../proposals/controls.md#context-bounded-modularity-pilot).

## Baseline

| Measure | `a9c011b` (before) | `7d39c18` (adopted) |
| --- | ---: | ---: |
| Files over 300 lines | 2 | 2 |
| `cmd/gae/main.go` | 500 | 505 |
| `internal/normalize/normalize.go` | 379 | 416 |
| `go test ./cmd/gae`, median of 5 | 0.80 s | 0.80 s |
| `go test ./internal/normalize ./internal/parity`, median of 5 | 0.82 s | 0.88 s |

The next largest Go file at `7d39c18` has 202 lines. Both flagged files grew in #24, before adoption. Agent time and
tokens are not available for past changes.

## Have the warnings improved anything?

**No evidence that they have.**

- No change to a flagged file has been made since adoption.
- The one paired trial (#25) kept its edit in one file with and without the warning.
- #31 (merged after this measurement) adds small new files and leaves both flagged files intact. Its new files are under the threshold, so it
  does not show that the warning changed a design.
- The extraction in #16 happened before the control existed.

**The warning is rarely seen.** It appears when someone runs `gae doctor`. CI runs the control's acceptance cases in a
disposable repository, not an assessment of this one, and `AGENTS.md` does not ask agents to run it.

## Recommendation

Keep `warn`, keep the threshold, and split nothing for its size.

1. For each change that touches a flagged file, run `gae doctor` and note in the PR what the warning changed (design,
   scope or nothing) and whether the reviewer agreed. Note files read and retries where available.
2. Review after five such changes, or at the next milestone review if sooner.
3. Keep the control only if at least one warning led to a change a reviewer judged better. Otherwise remove the
   adoption. Do not tune the threshold to silence or provoke warnings.

`cmdEvidence` (90 lines) is the largest function in `cmd/gae/main.go` and a plausible seam. Move it only when a task
on the evidence commands needs that.
