## Outcome

What changes for a developer? Link the issue, requirement IDs and relevant decision.

## Handoff

- Phase, owner and branch
- Base SHA, tested head SHA and contract revision
- Related PRs, dependencies and merge order
- Reproduction steps and remaining work for the Mac integrator
- Link the issue for any device checks to run after merge. Use a plain
  issue reference without closing keywords so it stays open until they pass.

| Environment | Check or command | Result and sanitized evidence |
|---|---|---|
| Mac | | |
| Windows | | |
| Combined candidate (record both heads) | | |

Use pass, fail, blocked or skipped. Explain missing checks. For docs only,
replace the table with documentation checks. Update evidence if heads change.

## Scope and verification

- [ ] Checked alpha versus later scope and updated affected specs and the map.
- [ ] Linked affected AT checks and reported actual results or untested cases.
- [ ] Reviewed privacy, safety, agent context and cross-platform behavior.
- [ ] Recorded any newly agreed behavior in the decision log.

List any inapplicable checks and why. Do not attach unredacted logs or credentials.
Only the Mac integrator merges into main. Leave auto-merge off.
