---
name: Platform task
about: Assign one Mac, Windows or shared task and define its integration check
title: "[Phase N][Mac/Windows/Shared] "
---

## Assignment

- Phase and intended outcome
- Owner (Mac client, Windows Host or Mac integrator)
- Allowed files or directories
- Requirement IDs and AT checks
- Base SHA and agreed contract revision (or pending dependency)
- Sibling task or PR

## Independent work

What can this agent implement or verify now? Name the fixture, fake peer or
native probe. Identify the one shared change needed before dependent work.

## Handoff

- Expected native result and a minimal reproduction
- Joint checkpoint on the real pair, or docs-only checks
- Known limitations or blockers

Link the PR with the tested SHA and sanitized evidence. The Mac integrator
owns the final merge. Leave out real credentials, host addresses and private logs.
