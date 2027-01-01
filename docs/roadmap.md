# Release plan

[Specification map](README.md) · [Acceptance checks](acceptance.md) · [Decision history](decisions.md)

The first public alpha is `v0.1.0-alpha.2`. Both apps work together on
[real devices](first-pair.md). The owner released it with the
[open checks](first-pair.md#open-checks) and without a security review by a person
([D-020](changes.md#subsequent-decisions)). Those checks remain open.

## Next release after v0.1.0-alpha.4

The next release adds [Windows app QA](spec/desktop.md#ui-04) and
[live sync](spec/workspace.md#ws-07) to the existing edit, run and capture loop.
The agent chooses the scenario and checks the result in the app or its saved
output. Browser automation is out of scope.

| Launch options | What the agent can do |
|---|---|
| `--gui` | Launch and inspect the app. No grant to operate its controls or send input. |
| `--gui --control` | Read UI Automation elements, set text or a checkbox, invoke a control and observe a change ([#107](https://github.com/skt-t1-byungi/winrei/pull/107)). |
| `--gui --control --input` | Also use the mouse and keyboard in the foreground test window. Target a fresh element or a point in a window or region capture ([#109](https://github.com/skt-t1-byungi/winrei/pull/109)). |
| `--live` with `--gui` or `--background` | Send later edits to the running program with [`winrei sync`](cli.md#live-sync) ([#112](https://github.com/skt-t1-byungi/winrei/pull/112)). Mac originals only. |

Both installers contain these features from the same revision
([D-023 and D-024](changes.md#subsequent-decisions)). The grants are separate and
off by default. Verify the installed pair against [AT-22](acceptance.md#windows-app-qa)
and the [live edit checks](acceptance.md#live-edits) before describing coverage.

The release also lists WinRei Host under **Installed apps** in the Windows settings
([#113](https://github.com/skt-t1-byungi/winrei/pull/113)). Windows-original projects
remain deferred.

## The first public alpha

A person installs both applications, pairs their PC, then asks an agent to
build a Windows app from local edits and return a screenshot of its actual
window. The developer should not need to learn SSH or handle a Git push for
this loop. Q96–Q99 define the cut.

| First public alpha scope | Deferred at that release |
|---|---|
| DMG, EXE, UI and website in five languages (PKG-04), one user skill for both agents | Coordinated cross-device updater |
| Automatic discovery, manual address, pairing code, device list, reconnect | Wake-on-LAN and parallel runs on multiple PCs |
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
The **Mac integrator** merges reviewed changes into `main` throughout
each phase after the relevant automated checks pass. Track the physical
checkpoints below in issues and [run them after merge](development.md#5-integrate-on-mac).

| Phase | Mac work | Windows work | Joint checkpoint led from Mac |
|---|---|---|---|
| 0 · Design | Prepare shared Go layout, command/result contract and synthetic fixtures. | Probe native process arguments, permissions and file handling. Report constraints. | Agree on versioned examples, risks and the first two issues. Both agents can work from the same revision. |
| 1 · Foundation | Build a thin CLI and transport client against a fake Host. Verify returned bytes and command outcomes. | Implement a Host command and scoped file round trip. Exercise with a local request harness. | Run on a real pair in a controlled setup. Demonstrate matching bytes and distinct success and failure results. Parts of AT-04 and AT-13. |
| 2 · Onboarding | Discover, select and remember devices. Implement code entry, manual address and readiness checks. | Configure prerequisites, advertise, grant by code, authenticate, revoke and pause access. | Pair clean installs without manual SSH edits. Verify rejection, discovery recovery and independent RDP state. AT-03 through AT-07. |
| 3 · Reliability | Sync eligible edits, resolve conflicts, reconnect to a run and retrieve bounded logs. | Enforce workspace ownership, persist results, manage processes and handle cancellation. | Simulate interrupted transfer and lost acknowledgement. Prove no duplicated execution or lost edits. AT-08 through AT-15. |
| 4 · Agent loop | Provide the skill, CLI window operations, artifact retrieval and Windows App handoff. | Launch into the interactive session, identify windows, adjust placement and capture current evidence. | Test Claude Code and Codex separately. Check both unlocked and unavailable desktops. AT-16 through AT-18 and AT-20. |
| 5 · Public alpha readiness | Sign and notarize DMG, verify onboarding, performance, notices and the docs in five languages. | Validate EXE installation, upgrade preparation, permissions and removal on clean Windows profiles. | Review AT-01 through AT-20 against the release candidate, document gaps and request a publication decision. |
| 6 · Expansion | Add approved client controls for later work, one feature at a time. | Supply corresponding Host capabilities and native evidence. | Promote each feature separately after its applicable checks in AT-21 through AT-23. |

## Integration checkpoint

Phases 1 to 4 have run on the real pair in part. The [evidence](first-pair.md#evidence)
names the acceptance cases. No joint milestone is closed yet.

Use WinRei to build a **separate test instance** of its own Windows Host as soon
as the loop works. Do not replace the active connection while testing a candidate.
Record any manual workaround in the test report.

## Release policy

Passing the checks does not authorize a release. The owner publishes each one.
Do not publish an installer, screenshots, diagnostics, credentials or private project material
as a side effect of running tests. See [release trust](spec/distribution.md#pkg-05).
