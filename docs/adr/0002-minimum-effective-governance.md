# 0002. Minimum Effective Governance

Status: Accepted · Date: 2026-12-10

## Context
Governance that costs more than it saves defeats the point of using agents. The costs fall in different places:
computation (cheap), tokens and retries (the agent sees denial reasons and may loop), and human waiting (approvals).

## Decision
Apply the minimum governance needed for the required security, reliability and accountability, in this order of
preference:

- **Deterministic before probabilistic.** GAE decides with rules, never with a model call.
- **Automated before manual.** A person is involved only for `approval`-class actions and reviews.
- **Preventive before corrective.** Deny at the hook and the gate rather than clean up afterwards.
- **Event-driven before continuous.** Check at tool use and at the pull request, not in a loop.
- **Risk-proportional before universal.** Allow routine actions with no friction; spend attention on sensitive ones.
- **Cached before recomputed**, once measurement shows it matters (it does not yet).

The decision rule is the one in `policies/core/core.rego`: a deny wins, then an approval, then an allow, and otherwise
**default deny whenever no allow or approval rule matches**, including for recognized action types.

## Evidence
Measured on one Mac, median of 40 runs (30 for the last row), four small policy packs:

| Hook call | Median |
| --- | --- |
| Starting any process (`gae version`) | 7.7 ms |
| Allowed command | 9.9 ms |
| Denied command | 9.8 ms |
| Record-only (`PostToolUse`) | 10.0 ms |
| Allowed command, session already holding ~5,000 evidence entries (2.4 MB) | 10.9 ms |

An independent run reported 10.24 ms rising to 11.17 ms at 5,000 entries, consistent with this. Decision latency is
about 2 ms above bare process start and is negligible next to model latency.

## Consequences
- No cache, daemon or batching for now. Revisit if larger policy sets or longer sessions change these numbers; note that
  each log append currently reads the whole session file to find the last entry.
- **Not measured:** token cost of denial reasons, retries after a denial, and human approval wait. Hook payloads carry no
  token data, so cost per verified outcome needs the agent's own telemetry.
- The savings hypothesis (clearer boundaries mean less rework) is **unproven**; GAE has no data on it.
- Metrics (a `gae report` command) are deferred until each has a precise definition:
  - *decision latency*: the whole hook call, including policy preparation and evidence I/O, not Rego evaluation alone;
  - *deny and approval rates*: per tool call and per action reported separately, since one call can yield several actions;
  - *retries after denial*: repeated inputs after a denial in one session, which measures repetition, not intent or tokens;
  - *approval wait*: only request-to-tool-completion where correlation succeeds, which includes execution time. Human wait
    needs a recorded reviewer response that no hook provides.
