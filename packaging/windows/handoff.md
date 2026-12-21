# Windows Host · local integration report

[Draft #8](https://github.com/skt-t1-byungi/winrei/pull/8) · [Open decisions in #5](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7914906889) · [Setup and Mac comparison](ux.md) · [Run the samples](samples.md)

All 94 top-level Windows tests passed with no skips. The source under test is `4abb323e65c47410daa30e7fec988371b76b558a`. The PR records the final clean package revision. Windows 11 Pro x64 build 26300, unlocked interactive session, Go 1.27.3 and a private .NET 10.0.405 SDK for WPF. All grants, files and labels used in the exercises were synthetic. No machine-wide changes or actual enrollment.

## Native results

| Scope | Observed on this PC | Outstanding |
|---|---|---|
| Phase 0 · RUN-01/03/05, WS-02/04 · AT-09/12–14 | Ten foreground examples agreed at `a7ade1964bfd719bd6c050433c95f9d319b80300`. Checked literal arguments, exit codes, raw output and interruption boundaries. | The other examples below do not extend the shared contract. |
| Phase 1 · PRD-01–03, WS-01–06 · AT-04/09/11–13 | Fixed EXE self-check uses its own temporary policy, verifies both files and reads them back, runs its own help, checks the receipt, prevents replay and rejects paused and revoked access. The input ID matched [Mac #9](https://github.com/skt-t1-byungi/winrei/blob/b6ca2f3f5a975dcbbc1ae8c6b514277e4e336954/docs/contracts.md#phase-1-interoperability-proposal). Short, long and altered streams failed before launch. | Mac file selection, secret exceptions, actual SSH and SFTP, network cuts and cross-filesystem behavior. |
| Phase 2 · CON-01–06, PRD-04/05 · AT-02–08 | Read-only binary, service, account category, session and RDP configuration checks. Disposable enrollment tests covered a two-minute deadline, five attempts, rejection, stale tickets, revoked identities, pause and late responses. | Discovery, authenticated code exchange, pinned Host identity, real service ownership, pre-login execution and a second device. |
| Phase 3 · RUN-01–05 · AT-11–15 | Worker crash, lost observer, lookup by original key, concurrent transfers, receipt retention and explicit cancellation. A direct exit can return while descendants keep the lease. An unknown run and an observed exit both survived synthetic previous-boot reconciliation. | Real reboot and reconnect. Local recovery needs positive evidence of a later boot and lower uptime. Missing evidence keeps the workspace blocked. A crash before journaling can leave private staging files. |
| Phase 4 · UI-01–03 · AT-15–17/20 | Self-build and inspection, replacement of the separate QA app, console exits 0 and 7, Go and WPF edits, move and resize, six sample images and stale target refusal. | Real locked, secure and disconnected sessions, session bridging, physical mixed DPI, RDP handoff and Mac agent runs. |
| Phase 5 · PKG-02/04/05 · AT-03/19 | Real EXE copied and verified under temporary paths with an isolated registry key. Missing entry and file repair, conflicting entries, modified files, locked removal, notices, bilingual guide and checksums. | Clean standard profile, actual startup and tray clicks, upgrade between builds, Windows Home, ARM64, signing and distribution. |

AT-01, AT-10 and AT-18 need the Mac tools and agent workflow. No paired acceptance is claimed for any AT. No automatic updater or input injection is included.

## Captured windows

The first two rows below show real sample windows built from pinned source blobs at `b6ca2f3`. The Host reused the same Windows runner for each stack. The console test checked source round trips, equal-length edits, argv and both output streams.

| Original | After edit |
|---|---|
| ![Go dialog A](evidence/handoff/dialog-A.png) | ![Go dialog B](evidence/handoff/dialog-B.png) |
| ![WPF A](evidence/handoff/wpf-A.png) | ![WPF B moved and resized](evidence/handoff/wpf-B-resized.png) |

The following MyGo windows used the isolated QA backend. The approval, long-name and registration examples require a synthetic exchange unavailable in the packaged app. The repair screenshot uses simulated missing registration. The installer and settings layout retain the Mac reference insets and hierarchy.

| Decision | Layout and recovery |
|---|---|
| ![Review access in Korean](evidence/handoff/review.png) | ![English review with a long name](evidence/handoff/narrow.png) |
| ![Synthetic approval](evidence/handoff/approved.png) | ![Repair missing installation data](evidence/handoff/repair.png) |

Six consecutive settled review frames had identical SHA-256 values. Manual review covered visible fingerprints, wrapped names, access scope, control hierarchy and footer clearance. The timer advanced and cancel cleared the pending prompt. Real assistive technology and other display languages remain untested.

## Reproduction

Use the [build instructions](README.md) and set the sample variables as in [samples.md](samples.md) in a fresh PowerShell session. Set the evidence directory to a new private folder. Keep verbose logs outside Git.

```powershell
$env:WINREI_TEST_INSTALLER = $exe
$env:WINREI_TEST_DESKTOP = '1'
$env:WINREI_TEST_SELF = '1'
go test -mod=readonly -p 1 -count=1 -v ./internal/contract ./cmd/winrei-host ./internal/host/... ./internal/platform/windows/...
go vet -mod=readonly ./...
go -C tools/mygo tool mygo vet ../../internal/host/hostui
```

The tests use a real interactive desktop only for their own sample windows. To measure staging in isolation, run `go test -run '^$' -bench BenchmarkReceive -benchmem -benchtime=5x ./internal/host/tree`. The local staging experiment at `3da599b` took 207 ms for a changed 32 MiB file and 47 ms with no payload for reuse. These measurements exclude a network transfer.

## Review and handoff

Independent reviewers examined setup and consent separately from storage and execution. Regressions cover queued tray pause, preservation of earlier errors, repair only with matching ownership, consent expiry, protected NTFS inputs before graceful replacement, direct exit before descendant release and recovery without replay. Replacement checks inline or reused inputs. A combined replacement refuses one-shot streams. An external file change or a launch error after graceful close can still leave the old app closed.

Keep the shared interfaces and wire decisions with Mac. The first joint run should verify identity, a truncated second file with no execution, complete readback, success and failure exits, a lost response followed only by lookup, isolation between two Macs, pause and revocation on a reused channel, then live window evidence. No merge or release from Windows.
