# Release plan

[Specification map](README.md) · [Acceptance checks](acceptance.md) · [Decision history](decisions.md)

**Current state** — private Phase 0. The [Go examples](contracts.md#phase-0-go-draft)
await Windows review. Paired validation and release evidence are outstanding.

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

## Parallel milestones

Mac and Windows agents work concurrently in independent checkouts. Mac first
publishes the smallest [shared contract](contracts.md) for the next behavior.
Windows can investigate native constraints while that contract is taking shape.
Integrate small changes throughout each phase. The **Mac integrator** owns
review, combined verification and every merge to `main`.

| Phase | Mac work | Windows work | Joint checkpoint led from Mac |
|---|---|---|---|
| 0 · Design | Prepare shared Go layout, command/result contract and synthetic fixtures. | Probe native process arguments, permissions and file handling. Report constraints. | Agree on versioned examples, risks and the first two issues. Both agents can work from the same revision. |
| 1 · Foundation | Build a thin CLI and transport client against a fake Host. Verify returned bytes and command outcomes. | Implement a Host command and scoped file round trip. Exercise with a local request harness. | Run on a real pair in a controlled setup. Demonstrate matching bytes and distinct success and failure results. Parts of AT-04 and AT-13. |
| 2 · Onboarding | Discover, select and remember devices. Implement code entry, manual address and readiness checks. | Configure prerequisites, advertise, approve, authenticate, revoke and pause access. | Pair clean installs without manual SSH edits. Verify rejection, discovery recovery and independent RDP state. AT-03 through AT-07. |
| 3 · Reliability | Sync eligible edits, resolve conflicts, reconnect to a run and retrieve bounded logs. | Enforce workspace ownership, persist results, manage processes and handle cancellation. | Simulate interrupted transfer and lost acknowledgement. Prove no duplicated execution or lost edits. AT-08 through AT-15. |
| 4 · Agent loop | Provide the skill, CLI window operations, artifact retrieval and Windows App handoff. | Launch into the interactive session, identify windows, adjust placement and capture current evidence. | Test Claude Code and Codex separately. Check both unlocked and unavailable desktops. AT-16 through AT-18 and AT-20. |
| 5 · Public alpha readiness | Sign and notarize DMG, verify onboarding, performance, notices and dual-language docs. | Validate EXE installation, upgrade preparation, permissions and removal on clean Windows profiles. | Review AT-01 through AT-20 against the release candidate, document gaps and request a publication decision. |
| 6 · Expansion | Add approved client controls for later work, one feature at a time. | Supply corresponding Host capabilities and native evidence. | Promote each feature separately after its applicable checks in AT-21 through AT-23. |

## First two assignments

[Mac #4](https://github.com/skt-t1-byungi/winrei/issues/4) and
[Windows #5](https://github.com/skt-t1-byungi/winrei/issues/5) can proceed
together using the [platform issue template](../.github/ISSUE_TEMPLATE/platform-task.md).

- **Mac · Phase 0** — Draft the first execution and transfer examples for
  RUN-01, RUN-05 and WS-04. Include a nonzero exit, ambiguous transport failure
  and incomplete input. Review Windows findings before freezing the examples.
- **Windows · Phase 0** — Check argument boundaries, Unicode paths, separate
  output streams and exit status in a disposable local test directory. Report
  actual behavior for AT-09 and AT-13 without editing shared files.

Phase 1 starts from the accepted shared revision. A local probe or fixture
does not pass an end-to-end check. Follow the [handoff procedure](development.md)
and [evidence format](acceptance.md) before closing each phase.

Use WinRei to build a **separate test instance** of its own Windows Host as soon
as the loop works. Do not replace the active connection while testing a candidate.
Record any manual workaround in the test report.

## Release policy

Private development precedes public alpha. Passing the checks does not change
repository visibility or authorize a release. Do not publish a privileged
installer, screenshots, diagnostics, credentials or private project material
as a side effect of running tests. See [release trust](spec/distribution.md#pkg-05).
