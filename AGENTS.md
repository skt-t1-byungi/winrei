# Working on WinRei

This is the product's development repository. Read only the relevant rows
below plus the requested task. The baseline describes intended behavior.
No runtime, installer or passing test is implied by a document.

| Task | Read first |
|---|---|
| Scope, client support, release boundary | [Product](docs/spec/product.md), [roadmap](docs/roadmap.md) |
| Pairing, identities, pause, target selection | [Connection](docs/spec/connection.md) |
| Transfer, ownership, configuration | [Workspace](docs/spec/workspace.md) |
| CLI, processes, reconnection, logs | [Execution](docs/spec/execution.md), [examples](docs/cli.md) |
| Windows sessions, capture, input | [Desktop](docs/spec/desktop.md) |
| Setup, agent discovery, signing, updates | [Distribution](docs/spec/distribution.md) |
| Technical trade-offs | [Architecture](docs/architecture.md) |
| Spec changes or acceptance evidence | [Contributing](CONTRIBUTING.md), [checks](docs/acceptance.md) |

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
  a framework. Treat later features as out of the alpha implementation.
- Report affected IDs, actual checks run and untested environments. A design
  target is not a measurement. Use synthetic identities and redact evidence.
- Keep the repository private until the owner explicitly approves publication.
  Never commit credentials, pairing codes in use, private logs or signing keys.

This file guides agents developing WinRei. The future end-user skill is a
separate, short reference for operating WinRei.
