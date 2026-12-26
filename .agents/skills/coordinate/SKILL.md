---
name: coordinate
description: Use when starting a task in this repository, before editing outside your declared paths, after a related PR merges, and before handing work off. Not for individual file operations.
---

# Coordinate with other agents

The rules are in `AGENTS.md` (Git workflow). This says when to look and what to run.

**Starting a task**

1. `python3 scripts/task_overlap.py <paths you intend to change>`
2. On overlap, stop and agree a handoff on the PR or issue, or ask the maintainer. On exit 2, say the check did not
   run; do not treat it as clear.
3. Read the decision records that cover those paths. `docs/adr/README.md` is the index.
4. In the PR or issue, record the driver, starting `main` SHA, paths and dependencies.

**Widening scope:** run the check again with the new paths before editing them.

**A related PR merged:** sync with `main` and rerun the affected checks.

**Handing off or asking for review:** give the exact head SHA, checks run and their results, what was not checked,
and the next step. Run `python3 scripts/privacy_check.py` before posting.
