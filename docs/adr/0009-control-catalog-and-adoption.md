# 0009. Control catalog and repository adoption

Status **Proposed** · Date 2026-12-12

## Context

GAE already evaluates actions at agent hooks and evaluates proposed changes in protected CI. Engineering guidance
needs the same way to describe its purpose, adoption, and verification without coupling it to an authorization engine.

## Decision

- Give each control a stable ID per outcome. Group definitions by engineering concern and allow several purposes from
  Protect, Guide, and Optimize. Define the mechanism separately from the outcome.
- Embed the initial catalog and pin its digest in the tracked `gae.yaml` adoption declaration. Require explicit modes
  and reject unsupported declarations. An absent controls section preserves existing configuration behavior.
- Extend `gae doctor` to report declared, configured, and verified separately. Verification needs evidence at the
  configured point and scope. Unavailable evidence produces an explicit unverified result.
- Pilot Context-Bounded Modularity with an opt-in warning. Use a representative task and measured baselines before
  making claims about efficiency or productivity.

## Considered options

Directories for each purpose would make cross-cutting controls harder to place. A catalog keyed to Rego rules would
tie outcomes to one implementation. Living in `gae.yaml` gives adoption the existing review path. An embedded
catalog and `gae doctor` provide a small starting point for testing whether a richer system earns its cost.

## Consequences

The catalog describes existing mechanisms and introduces one advisory pilot. Existing enforcement stays with its
current mechanism. Remote verification is opt-in. The [controls proposal](../proposals/controls.md) describes the
initial entries, verification criteria, and pilot. Catalog behavior and efficiency outcomes still need validation.
