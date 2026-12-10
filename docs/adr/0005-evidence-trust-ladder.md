# 0005. Evidence: per-session hash chain, then HMAC, then a person's Sigstore attestation

Status: Accepted · Date: 2026-12-10

## Context
CI needs to know what an agent's hooks decided. The log lives on the machine the agent runs on, so a log alone proves
little to someone who can write it.

## Decision
- One log per session (`.gae/sessions/<session>.jsonl`). Each entry holds the full canonical action, the decision and the
  hash of the previous entry. A per-session file can be exported and committed on its own, merges cleanly and verifies
  independently.
- Optional HMAC (`GAE_EVIDENCE_KEY`): CI rejects unsigned entries once it holds a key, so there is no downgrade.
- Attestation: a **person** signs the exported file with Sigstore (`gae evidence export --sign`); CI verifies the signer's
  exact issuer and subject. The signature covers the file's bytes, so truncating the tail also invalidates it.
- CI re-evaluates every logged action with its own policy and does not trust the verdict recorded locally.

## Considered options
- **One global log.** A PR would carry unrelated sessions, and the file would conflict on every merge.
- **Sign every entry.** Keyless signing needs an interactive login, impossible per tool call.
- **Rely on the chain alone.** Anyone who can write the file can recompute SHA-256.

## Consequences
- Without a key or attestation the log only protects against accidents. An agent running as the same user can read a key
  held in the environment or a file the hook can read.
- The chain alone cannot detect truncating the end of a log; the attestation can.
- Only evidence files in the PR are checked, and an agent commit without a recognizable trailer needs no evidence.
- Tested: key-mode signing, tamper and wrong-key rejection, and the exact `cosign verify-blob` arguments for keyless.
  **Not tested:** a real keyless login and Rekor/Fulcio verification.
