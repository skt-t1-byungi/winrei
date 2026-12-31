# Working on WinRei

This is the product's development repository. Read only the relevant rows
below plus the requested task. The baseline describes intended behavior.
No runtime, installer or passing test is implied by a document.

## Working in parallel

- Use the assigned issue, phase and role, regardless of the agent in use.
  Start from the latest `origin/main` in a clean, independent
  checkout. Use one short-lived branch per task. Never share a live checkout.
- **Mac** owns the client, CLI, Mac GUI, end-user skill and shared interfaces,
  fixtures and module files. **Windows** owns the Host, native processes,
  desktop helper and Windows packaging. Each side tests on its own OS.
- Agree on the shared contract revision before implementing dependent code.
  If a contract or module change is needed, flag the dependency for Mac.
  Continue independent work rather than inventing a second format.
- **Windows hands off via PR and never updates or merges into main.** Include
  the tested commit, contract revision, requirement and AT IDs, native results
  and outstanding checks. Do not enable auto-merge.
- **Only the designated Mac integrator merges into main.** Merge
  completed changes after review and relevant automated checks pass.
  [Verify on real devices after merge](docs/development.md#5-integrate-on-mac).
  Keep the issue open for pending device checks. Record results there and
  address failures in follow-up PRs. Publishing a release requires the owner's approval.

| Task | Read first |
|---|---|
| Current state, open checks and evidence from real devices | [First pair](docs/first-pair.md) |
| Pick a task, resolve ownership or hand off | [Development](docs/development.md), [phase plan](docs/roadmap.md) |
| Change a shared interface or test double | [Contracts](docs/contracts.md) |
| Scope, client support, release boundary | [Product](docs/spec/product.md), [roadmap](docs/roadmap.md) |
| Pairing, identities, pause, target selection | [Connection](docs/spec/connection.md) |
| Transfer, ownership, configuration | [Workspace](docs/spec/workspace.md) |
| CLI, processes, reconnection, logs | [Execution](docs/spec/execution.md), [examples](docs/cli.md) |
| Mac app or Windows Host UI, MyGo upgrades | [MyGo Native UI](docs/architecture.md#mygo-native-ui), [design](docs/design/README.md), [mygo-skills](.claude/skills/mygo-skills/SKILL.md) |
| Windows sessions, capture, input | [Desktop](docs/spec/desktop.md) |
| Setup, agent discovery, signing, updates | [Distribution](docs/spec/distribution.md) |
| Technical trade-offs | [Architecture](docs/architecture.md) |
| Spec changes or acceptance evidence | [Contributing](CONTRIBUTING.md), [checks](docs/acceptance.md) |

## MyGo development

Use MyGo Native UI for both WinRei apps. For UI work, load `mygo-skills`
from the path above even if skill discovery is unavailable and read the
guide that [development](docs/development.md#mygo-tooling) names for the task.

## Feature and interface design

When designing or reviewing a feature or interface, start with the user's
task and [PRD-03](docs/spec/product.md#prd-03). Scale the research to the decision.

- Study how competing products and related tools solve the same problem.
  Check primary documentation and, where available, source code or actual
  behavior. Cite the evidence, note limitations and explain what fits WinRei.
- Compare composing or extending existing operations with adding a new one.
  Give each operation one responsibility. Keep independent choices separate
  so people and agents can combine them across workflows.
- Follow existing names, defaults and interaction patterns. For the CLI,
  preserve argument order, ID scope, output formats, exit codes and recovery
  guidance. Explain any necessary departure and its compatibility impact.
- Test alternatives against the same everyday task, a more demanding
  multi-step workflow and a failure or recovery case. Show concrete examples
  and summarize the trade-offs, recommendation and unverified assumptions.

## Rules for decisions

- Use stable requirement IDs. The English specs define behavior. The roadmap
  defines timing. The [Korean index](docs/decisions.md) preserves rationale.
  Surface material conflicts before changing a contract.
- Prefer Go everywhere equivalent UX is possible. Keep the CLI and Mac GUI on
  a shared core. Keep the project’s build strategy in the project and agent.
- Preserve the one-call edit-to-result loop, small default output and explicit
  evidence for failures. Never infer GUI success from a passing build.
- Protect originals, credentials and personal SSH. No silent device fallback,
  blind command retries or termination by executable name.
- Keep work scoped to the request. Do not turn examples into supported
  features, add an MCP server, edit customer instruction files or prescribe
  a framework for customer projects. Keep later features out of alpha.
- Report affected IDs, actual checks run and untested environments. A design
  target is not a measurement. Use synthetic identities and redact evidence.
- The repository is public, with its history, issues and workflow logs. Look at
  what you stage, build outside the checkout and never commit credentials, pairing codes in use, private logs or signing keys.

This file guides agents developing WinRei. The [end-user skill](skills/winrei/SKILL.md)
is a separate, short reference for operating WinRei.
