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
- **Only the designated Mac integrator merges into main.** Review both sides,
  test the combined candidate on the actual pair for cross-platform changes,
  and record evidence at each phase. Keep main private.

| Task | Read first |
|---|---|
| Current state, next work and evidence of the first physical pair | [First pair](docs/first-pair.md), [joint task #14](https://github.com/skt-t1-byungi/winrei/issues/14) |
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
from the path above even if skill discovery is unavailable. Its CLI module
is [tools/mygo](tools/mygo/go.mod). From the repository root, run
`go -C tools/mygo tool mygo skills` and read the relevant guide with
`go -C tools/mygo tool mygo skills get maintenance` for UI changes.
See [development](docs/development.md#mygo-tooling) for the other guides.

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
- Keep the repository private until the owner explicitly approves publication.
  Never commit credentials, pairing codes in use, private logs or signing keys.

This file guides agents developing WinRei. The future end-user skill is a
separate, short reference for operating WinRei.
