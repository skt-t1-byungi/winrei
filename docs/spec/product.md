# Product contract

[Specification map](../README.md) · [Release plan](../roadmap.md) · [Checks](../acceptance.md)

WinRei makes a personal Windows PC available to developers working on a Mac. It owns the mechanics of remote work. The project and its agent own development decisions.

## PRD-01

**Audience and jobs** · Alpha

Serve an individual with a Mac and one or more physical Windows PCs. Cover
Windows-only development, Windows compatibility checks and cross-platform apps.
The Mac can hold the only editable checkout even when nothing in the project
runs on macOS. Allow independent local Mac builds using existing tools.

Windows is the first remote target. VM provisioning, other remote operating
systems and enterprise fleet administration are outside the baseline.

## PRD-02

**Product boundaries** · Alpha

Provide connection, environment inspection, transfer, execution and evidence
collection. Expose the same capabilities to humans, Claude Code and Codex.
The CLI works without an AI subscription, a running Mac GUI or a specific IDE.

Agents choose the SDK, compatible versions, commands, test strategy and code
changes. WinRei supplies observations and can run approved setup commands using
existing tools. It owns no SDK catalog, build system, CI server, framework
adapters, LLM summarizer, terminal emulator or MCP server.

## PRD-03

**Priorities and feature review** · Alpha

Put a low-friction experience first while preserving safety, reliability and
user data. Then optimize agent calls and context, independent responsibilities
and maintenance. Absorb necessary complexity inside the product.

For each addition ask whether it recurs across projects, happens often, works
across stacks, saves model calls or context, and improves safety or accuracy
over an agent doing it ad hoc. Record the trade-off when evidence is weak.

## PRD-04

**Platform matrix** · Alpha

| Platform | Intended support |
|---|---|
| Apple Silicon, macOS 14+ | Core client. Validate full experience on macOS 15+ where supported by Windows App. |
| Windows 11 x64 Pro and Enterprise | First native Windows targets. |
| Windows 11 x64 Home | Core functions without an inbound RDP requirement. |
| Windows 11 ARM64 | Design for it now. Advertise support after native validation. |
| Intel Mac, Windows 10, Windows Server | Outside initial official support. |

Report the real host architecture separately from the requested build target.
An emulated x64 run on Arm cannot stand in for a native x64 validation.

## PRD-05

**Local operation and privacy** · Alpha

The installed pair works on the same LAN without a WinRei account, relay,
internet dependency or telemetry. External access can use existing private
network routes such as Tailscale. No bundled VPN. Optional update checks must
never block development. OS features, project dependencies and chosen AI services
can independently require downloads or connectivity.

Keep logs on the user's devices. Send no project data, usage history, command
records or crash logs to a WinRei service. Diagnostics leave the device only
through an explicit user export. Redact sensitive material first.
