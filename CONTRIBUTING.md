# Maintaining the WinRei contract

[Start with the map](docs/README.md). English requirements define observable
behavior, the release plan assigns timing, and test records demonstrate what
actually worked. Git history and the [decision log](docs/changes.md) preserve
why the contract changed.

## Choose a workflow

- For planned work, use a [platform task](.github/ISSUE_TEMPLATE/platform-task.md)
  and follow the [Mac and Windows workflow](docs/development.md). Each side
  tests its own short-lived branch. Only the Mac integrator merges to main.
- For a shared interface change, agree on [contract examples](docs/contracts.md)
  before splitting the work. For a new product decision, use the existing
  [spec change template](.github/ISSUE_TEMPLATE/spec-change.md).
- Use the [PR template](.github/pull_request_template.md) to transfer context
  between agents. Avoid copying the full conversation or raw logs.

## Make one reviewable change

1. Find the relevant requirement and AT check in the map. Open a spec proposal
   for a new user decision. For a typo or broken link, edit directly in a PR.
2. Describe what the user sees today and what should change. Separate observed
   limitations from product decisions. Explain UX, permissions, data loss risk,
   agent calls and maintenance cost. Do not infer new requirements from examples.
3. After agreement, update the canonical section in `docs/spec/`. Keep its
   existing heading and ID. New behavior gets the next unused ID in the domain.
   Leave a retired ID pointing to its replacement. Never renumber other IDs.
4. Update the [map](docs/README.md) and [checks](docs/acceptance.md) in the
   same PR. Update [timing](docs/roadmap.md), both READMEs, examples and agent
   routing if affected. Keep the original Korean questions as historical records.
   Link a superseded entry to the new decision rather than rewriting history.
5. Record an accepted change in [changes.md](docs/changes.md) with its date,
   rationale and approval reference. Only change a release claim when there is
   real evidence. No automatic publication after merge.

## Review a proposal

- Does the change solve a common, frequent problem across technology stacks?
- Does it reduce agent context or repeated calls? Is the product more reliable
  doing it than the agent? Is a project tool already responsible?
- Which paths are affected by disconnect, conflict, cancellation, locked desktop
  or revoked access? Can personal files or unrelated processes be touched?
- Is the change necessary for alpha? What measurable observation would reject it?

## Documentation checks

- Follow relative paths and anchors from both READMEs, the map and agent entry.
- Confirm each active ID maps to a real requirement and at least one test.
- Compare scope with the roadmap. Mark proposed examples and unrun checks.
- Remove personal identities, network addresses, working codes, credentials and
  private logs. Use fixtures for screenshots and diagnostics.

## Example

A proposal to stop an app by name would affect [RUN-04](docs/spec/execution.md#run-04)
and AT-15. A reviewer should ask for proof using a second unrelated app of the
same name. The existing decision requires positive instance identity. Changing
that behavior requires an explicit decision before implementation.
