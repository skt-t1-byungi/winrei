# Release plan

[Specification map](README.md) · [Acceptance checks](acceptance.md) · [Decision history](decisions.md)

**Current state** — private design baseline. No implementation or release evidence
has been recorded. The phase names indicate planned checkpoints, not progress.

## The first public alpha

A person installs both applications, pairs their PC, then asks an agent to
build a Windows app from local edits and return a screenshot of its actual
window. The developer should not need to learn SSH or handle a Git push for
this loop. Q96–Q99 define the cut.

| Include for v0.1 | Keep for later |
|---|---|
| DMG, EXE, English and Korean UI, one user skill for both agents | Coordinated cross-device updater |
| Automatic discovery, manual address, approval, device list, reconnect | Wake-on-LAN and parallel runs on multiple PCs |
| Mac original, verified on-demand transfer, conflict handling | Live watch and Windows-original projects |
| Commands, durable jobs, cancellation, logs and artifact retrieval | Additional remote operating systems are outside the current plan |
| GUI launch, replacement, listing, geometry, window capture, Windows App handoff | Mouse and keyboard injection, semantic UI Automation and automated interaction |

Multiple PCs can be paired in alpha. A request has one target in alpha.
Build readiness does not depend on RDP. ARM64 support needs native proof.
The initial verification target is a real Windows 11 x64 PC and Apple Silicon Mac.

## Milestones

| Phase | Outcome required for review |
|---|---|
| 0 · Design | Traceable requirements, risk list, test plan and scoped initial backlog. |
| 1 · Foundation | Demonstrate a real command and file round trip through the shared core and Host in a controlled environment. |
| 2 · Onboarding | Fresh installs pair without manually editing keys, ports or shell files. Show recovery after failed discovery. |
| 3 · Reliability | Demonstrate repeatable input, cancellation, process identity, interrupted-link recovery and useful logs. |
| 4 · Agent loop | Both agents independently build, launch and retrieve proof. Verify GUI-unavailable behavior. |
| 5 · Public alpha readiness | Run the release checks, audit packaging and redaction, provide install and removal instructions, then request the owner's publication decision. |
| 6 · Expansion | Evaluate later features against the product priorities and add acceptance coverage before promotion. |

Use WinRei to build a **separate test instance** of its own Windows Host as soon
as the loop works. Do not replace the active connection while testing a candidate.
Record any manual workaround in the test report.

## Release policy

Private development precedes public alpha. Passing the checks does not change
repository visibility or authorize a release. Do not publish a privileged
installer, screenshots, diagnostics, credentials or private project material
as a side effect of running tests. See [release trust](spec/distribution.md#pkg-05).
