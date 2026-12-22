# Windows Host · native evidence

[Current state](handoff.md#current-state) · [What the Mac saw](../../docs/first-pair.md#evidence-from-the-physical-pair)

## On the real PC

On 2026-12-22, Windows 11 Pro 26300 x64, signed in and unlocked. The Host came
from the trial branch, with enrollment on. These checks belong to parts of
PKG-02, PKG-05, CON-02, CON-03, CON-05 and RUN-05.

| Check | Result on Windows |
|---|---|
| Update in place from `a16202a` to `7be83a5` | Pass at the first try, exit 0. The installed file has the approved SHA-256 |
| Service after the update | Running, both ports listening, not paused, as before |
| Window and worker | New processes, opened without a further step |
| Leftovers | None in the program folder. The folder that only the service may read was not checked |
| Firewall rules and worker files | Same as before the update |
| Service registration | Equal to the one setup creates, compared before the update with the service running |
| Pairing after the update | One Mac listed before the update and after it |
| Removal from the Mac | The list became empty. The open window followed a few seconds later |
| New pairing | One request ended without a grant and stored nothing. The next one worked. The notice to confirm on the Mac appeared and went away |
| Mac name | The Mac's own name is in the list with the generated one under it |
| During the Mac's tests | Same service, worker and window processes throughout. No error or warning about WinRei in the Windows logs |

Two samples of `ping.exe` during the forced stops belonged to the worker, and
none was left at the end. No foreign `ping.exe` ran, so this doesn't show that
one would survive.

**Not tested here:** the way back after a failed update on a real
installation, a start with Windows, a second Mac, and a removal while a
command runs.

Two builds of `7be83a5` from separate clean checkouts on this PC and one on
the Mac were identical with CRLF files. With LF files the Mac saw a difference
only in the Go build ID.

## Initial baseline

See the [updated Host screens and test results](ux.md)
and [Mac confirmation of the ten foreground examples](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7908014000).

**Private candidate for [#5](https://github.com/skt-t1-byungi/winrei/issues/5).** Local checks passed. Mac acceptance remains open.
The proposed Phase 0 revision is `a7ade1964bfd719bd6c050433c95f9d319b80300`.
[Joint decisions](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7907459682) are pending.

| Evidence | Environment |
|---|---|
| Base | `78b778d3c2ff9c970f2c523a7c73a376ee9150a9` |
| Application and screenshots | `8c388c98eb2ee28db3e8578fe369e7425f119250` · clean build |
| Machine | Windows 11 Pro build 26300, native amd64, session 1 signed in and unlocked |
| Tools | Go 1.27.3, MyGo 1.0.0-beta.14, GCC 16.2.0 for race tests only |
| Unsigned WinRei-Setup.exe | 12,047,872 bytes · SHA-256 `35EDEE0EA9C2FBAFD5DEAEFE5DE7B2B43FDE0DA33169D44C17556D8F88627C5B` |

The PR records the final tested head. Images are actual running windows.
Only synthetic device identities appear here. No desktop image was used.

## What the EXE showed

The packaged app detected PowerShell, Git and the interactive desktop. It
found neither server binary. RDP was enabled in configuration and remained
unverified. Setup closed before installation on the developer profile.
Tests exercised the built EXE in a temporary destination with an isolated
registry key.

![Actual unsigned Korean installer before approval](evidence/setup.png)

## Building and replacing a disposable instance

The local Host copied selected tracked inputs into a separate execution
tree. The native runner built the Host and ran its inspection command, both
with exit 0. A second build produced the isolated MyGo QA app. It uses the
same views and in-memory state. The harness selected the window by process,
moved it, rejected capture during pause and captured it after resume.
Replacement closed the English instance and opened the Korean one.
The stale capture request failed. Both direct exits were observed as 0.

| First run · 600 × 720 | Replacement · 584 × 700 |
|---|---|
| ![English app after placement](evidence/self-en.png) | ![Korean replacement](evidence/self-ko.png) |

## Native view QA

Two synthetic Macs were supplied to the isolated QA app. Its tool and
device rows are fixtures. The packaged app omits this adapter.

| Settings | Pause applied |
|---|---|
| ![Korean settings](evidence/settings.png) | ![New access blocked](evidence/paused.png) |
| **Switch to English** | **Confirm the selected Mac** |
| ![English pause](evidence/paused-en.png) | ![Separate revoke and cancel actions](evidence/confirm.png) |
| **Only the second Mac remains** | **Long device name and unavailable desktop** |
| ![One remaining grant](evidence/remaining.png) | ![Ellipsis and unlock guidance](evidence/long.png) |

Six native captures completed 72–275 ms after the pause action settled.
All six PNG hashes matched. The footer stayed at y=628 in 568 × 691 content
frames. The second press was guarded for 500 ms. The revocation button
appeared left of the original action. Repeated clicks did not revoke access.
A clipped final check row found during development was fixed and covered by
a bilingual fit test. Tests also exercised a 500 × 420 viewport, stale polls,
delayed progress, refused actions and scrolling. [Unreadable settings](evidence/error.png)
used the OS language and hid mutation controls. These samples do not cover
every startup frame, accessibility tool or refresh rate.

## Separate native sample

A second same-name process remained unchanged. The sample changed its own
content between two fresh captures. A related dialog was selected separately.
Tests rejected wrong-process, dismissed, protected and minimized windows and
refused an ambiguous close. The sample text is synthetic.

| Initial | Updated | Dialog |
|---|---|---|
| ![Native sample](evidence/sample.png) | ![Fresh content](evidence/updated.png) | ![Related window](evidence/dialog.png) |

## Check matrix

| Requirements and checks | Local result | Still open |
|---|---|---|
| RUN-01,03,05 · WS-02,04 · AT-09,12–14 | Pass · ten examples, Unicode directory, raw streams, single exit 7, failed launch, partial second file, inherited-pipe timeout | Preflight failures, lost acknowledgement and locked conditions use local simulation in Phase 0 |
| CON-01–06 · AT-04–08 | Pass for local policy · consent, refusal, expiry, attempts, identity, revocation, persisted pause, ongoing work | Authenticated pairing, discovery, real SSH/SFTP readiness and recovery |
| WS-01–06 · AT-09–12 | Pass for local scope · byte round trip, reused input, conflict review, same-size edits, rollback, cache protection, aliases, junctions, alternate streams and hard links | Mac selection and grants, real transfer, network cuts, other filesystems and power loss |
| RUN-01–05 · AT-13–15 | Pass for local jobs · verified launch, durable lookup, deduplication, scoped logs, no-retain, cancellation, descendant lease and GUI replacement | Reboot and reconnect on the pair. A failed final write can leave unknown status and a blocked workspace |
| UI-01–03 · AT-16,17,20 | Pass on unlocked desktop · fresh selected window, placement, dialog, refusal paths and self-build | Lock, disconnected RDP, pre-login service, cross-session launch, elevated and GPU-only surfaces, Windows App |
| PKG-02,04,05 · AT-03,19 | Pass for isolated setup · install, language, repair, conflicting startup entry, locked EXE, selective removal and paused reinstall. License notices included | Clean profile, actual sign-in and physical tray interaction, IME, high DPI, screen reader, release and trust audit |
| PRD-01–05 · AT-01,02,18,20 | Partial · Windows Pro x64 and local fixtures | Apple Silicon, real agents, Windows Home, ARM64 and end-to-end performance |

### Independent review

Separate read-only checkouts reproduced five Host regressions. A stale
existing-input operation could remove newer files, reused lengths were not
checked, concurrent edits could reach launch, a descendant outlived its
lease, and concurrent lookup could block result replacement. All five
reproductions passed after fixes, including 50 jobs with two pollers and a
402-file concurrent-edit probe. Additional tests cover surviving-family
cancellation. The setup review found missing startup verification and partial
removal with a running executable. Both cases now have regression coverage.
An external tool denying write access can still prevent receipt replacement.

### Reproduce

Use an unlocked Windows test session with the module cache populated.
Run from the repository root after [building](README.md). Set a fresh
evidence folder each time. The two interactive tests run serially.

```powershell
go mod verify
go vet -mod=readonly ./...
go -C tools/mygo tool mygo vet ../../internal/host/hostui
$env:WINREI_TEST_INSTALLER = $exe
$env:WINREI_TEST_EVIDENCE = (New-Item -ItemType Directory -Path "$out/evidence").FullName
$env:WINREI_TEST_DESKTOP = '1'
$env:WINREI_TEST_SELF = '1'
go test -mod=readonly -p 1 -count=1 -v ./internal/contract ./cmd/winrei-host ./internal/host/... ./internal/platform/windows/...
```

In a separate shell with MinGW-w64 GCC on PATH, set `CGO_ENABLED=1` and
`GORACE=atexit_sleep_ms=0`. Run `go test -race -mod=readonly -shuffle=on -count=1 ./internal/host/... ./internal/platform/windows/... ./internal/contract`.
Interactive flags are off for this run. The EXE is built with CGO disabled.

All 48 targeted top-level tests passed including probe entry points.
Module verification, Go vet, MyGo vet and the shuffled race run passed.
The repository-wide `go test -mod=readonly -count=1 ./...` failed on Windows
with the same 28 top-level test names as a separate checkout of the base.
The affected packages are `cmd/winrei`, `internal/activity`, `internal/client`,
`internal/macui` and `internal/setup`. No shared or Mac-owned files changed.
