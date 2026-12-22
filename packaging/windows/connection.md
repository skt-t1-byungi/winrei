# Windows v1 integration handoff

This report predates the first physical pair. See the [current state](handoff.md#current-state).

[Issue #5](https://github.com/skt-t1-byungi/winrei/issues/5) · [Shared contract](../../docs/wire-v1.md) · [Consent and expiry before/after](review.md) · [Native reproduction](handoff.md#reproduction)

Windows 11 Pro 26300 x64, Go 1.27.3. Base `08668d06d34ea8ec4ea2da30f0cf5be4201c7eec` includes #8, #9 and #10. Agreed wire revision `7a9e832233e1ed9b9fd0131a55be77b452186094`. The following screenshots and tests use synthetic identities, temporary stores and isolated loopback connections. No real device was enrolled. The installer remains a local preview.

## 1. Real windows over SSH

[TestV1DesktopLoopback](../../internal/host/control_desktop_windows_test.go) at Windows `a1c124a1ae876f8bbbb3731b30cf5a6d3a473f13` used the Windows test client and a real MyGo preview. Each image came through a restricted SFTP read slot after a new pinned SSH connection, relist and placement. The test decoded each PNG and verified the slot digest, exact selection and physical dimensions. The English process was gracefully replaced with the Korean process. The old selection failed and the second process exited with code 0 after a graceful request. No installer button was activated.

| English · before replacement | Korean · after replacement |
|---|---|
| ![First selected Host window from a verified PNG object](evidence/connection/v1-en.png) | ![New Host window in Korean from a different verified PNG object](evidence/connection/v1-ko.png) |
| 624 × 504 px · 28,546 bytes | 624 × 504 px · 27,919 bytes |

- UI-01–03, AT-16/17/20. IDs are scoped to the grant, full job key, confirmed run, desktop and native window lifetime. Relisting preserves a live selection. Closing a window, losing continuity or replacing a job invalidates it. The worker checks the original process and session before placement or capture.
- CON-02/03/05, AT-04/05/07. [Minimum size, long names, two-minute expiry and notification area](review.md) are the earlier native comparisons for #8. The final language-write guards in #8 were independently retested. On this branch 28 MyGo Tester tests passed at the independent design checkpoint. English and Korean self-build screenshots at 850b1f7 matched the corresponding 609fd99 images byte for byte. No new claim about individual right-click commands, physical mixed DPI or assistive technologies.

## 2. Joint client check

[Windows loopback results on #5](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7918138079). In an isolated combined worktree, the actual portable Mac client at [7ff938b11332792d81ec87c045d0925fa7821dea](https://github.com/skt-t1-byungi/winrei/tree/7ff938b11332792d81ec87c045d0925fa7821dea/internal/transport/sshwire) called Dial, Call, Upload and Download. Only the test harness had access to the ephemeral signer and host pin. No Mac code was added to this branch.

| Observation | Evidence |
|---|---|
| Exact transfer | 262,154 bytes in four files including a Korean path, NUL and non-UTF-8 bytes, an empty file and a 262,148-byte object spanning packets. Reinspected and compared every downloaded byte. Hash the ordered manifest, match inventories by exact path, size and SHA-256. |
| Success, failure and uncertainty | Exit 0 with exact binary stdout. Exit 7 with UTF-8 stderr `실패`. An absent executable reported launch-failed without an exit or public RunID. Reconnect matched each original receipt, duplicate start returned unknown without replay, empty-manifest retirement left no owned paths. |
| Identity and policy | Rejected a changed pin and wrong account. Paused status and self-revocation succeeded while acquisition was refused. The revoked key could not authenticate again. |
| Process separation | Windows a1c124a plus Mac 7ff938b passed five shuffled race repetitions. The four-file case used a separate Windows worker process on each connection with inherited anonymous pipes. Both processes used the same test account. The other cases used separate stores and in-memory IPC. |

The first local four-file assertion expected inventory order to equal manifest order. The temporary test was corrected to compare exact entries by path while retaining the ordered InputID. Neither product adapter changed for that assertion. This test covers the portable SSH client on Windows. A Mac GUI or physical Mac-to-PC run is still required.

### High-level Mac client

The [second handoff](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7918271485) paired Windows a1c124a with [Mac d46f7cfb2d088d8c1eadcf9a38e4ff908bd97df7](https://github.com/skt-t1-byungi/winrei/tree/d46f7cfb2d088d8c1eadcf9a38e4ff908bd97df7/internal/client). The test used the actual Go client on Windows, ephemeral keys, a synthetic ready registry and local loopback. These combined tests are additional to the 217 Windows checks.

- Five shuffled race runs covered the portable client, pin and policy checks and the Mac readiness probe. The test-only entry point called the actual probe with workspace and foreground negotiated. It executed cmd, uploaded, verified and retired a temporary object.
- Five race runs of client.New → Run → Status → Logs → Pull verified a binary sample with Korean text, NUL and 0xff. A generated file contained exactly one launch record. Both managed and generated files reached new destinations.
- Three race runs of the GUI client selected a real window, relisted before place and capture, replaced English with Korean, rejected the stale selection and confirmed exit 0 after cancellation. The two successful captures from the initial high-level pass match the images above byte for byte. SHA-256 prefixes are `bc2c1b1c919b6de2` (EN) and `20c63a6990f21371` (KO).
- The activity store uses Unix file locking. A temporary Go overlay used LockFileEx in disposable APPDATA. For binary transfer the original unlink of an open snapshot failed with a Windows sharing violation, so the overlay removed the synthetic file after close in isolated TMP. For GUI replacement the Windows directory mode failed the Mac allowance check on second launch. The overlay put activity receipts in a sibling folder so no allowance directory existed. No permission checks were removed. These shims and the probe hook are excluded from the PR. Mac filesystem semantics, Keychain and enrollment remain untested here.

### Disconnect review

With [Mac a04ce30](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7918397349) the updated Cancel result and independent Status both confirmed the same run and exit 0. A temporary test discarded the actual successful probe start response. The client connected twice, submitted once and looked up the original key once.

A separate worker intermittently reported a closed handle after the last completed request. [The Windows checkpoint](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7918450602) records this finding. Losing the grant channel can close a local read before peer EOF arrives. The worker now identifies that cancellation and counts frame bytes. A disconnect between messages is clean. Losing part of the length, the whole body after its length, or part of the body reports unexpected EOF. The new regression reproduced all four cases before the fix. It then passed with the independent-process and worker-slot checks for 20 race repetitions. The final change does not alter any execution receipt or authorize retries.

## 3. Host checks and limitations

| IDs | Windows evidence | Open validation |
|---|---|---|
| CON-01–06, PKG-02, AT-03–07 | Only verified Ed25519 keys on the configured account. Same-connection control and scoped object streams. Service-specific DPAPI, SID and ACL checks. Local IPC pins both process handles. Session changes invalidate helper bindings. Private-route listener tests use ephemeral loopback. | Reviewed enrollment provider, password profile and bootstrap vectors. Actual virtual service account, standard user, process launch, handle delivery, token rights and real enrollment. |
| WS-01–06, AT-09–12 | One writer from inspect through admission. Immutable snapshot, changed-only uploads, full commit verification and explicit zero-byte objects. A partial conflict selection refuses the entire commit and preserves both edits. Force-exit tests cover upload, copy, ownership, commit, fence and observer close. Protect unexpected identities and alternate streams during cleanup. | Real network cuts, large and slow projects, data loss or disk exhaustion during installation and transfer, physical power loss. |
| RUN-01–05, AT-13–15 | Existing Windows runner and process family retain the lock after observer loss. An independent worker now releases the disconnected foreground observer immediately, so one connection slot suffices for lookup. No blind retry, forced cancellation or leaked output after revocation. A background job needs direct process evidence for running. | Real reboot, session loss, before-login state and long-running workloads. Unknown fences remain when old-process termination cannot be proved. |
| PKG-02/04/05, AT-19 | Packaged local self-check uses a v1 lease, readback, child exit, duplicate refusal, cleanup, pause and revocation. Per-user install, repair and removal use temporary registration. Disabled service staging checks a pinned machine image and refuses drift. | Disabled staging used an injected SCM manager, temporary NTFS files and synthetic ACLs. No machine install, service start, privileged repair, firewall rule, signing or publication. |

The service components are internal building blocks. [Run](../../internal/host/runtime_windows.go) owns the one service ledger and needs an approved account, image digest and route. [Launch](../../internal/platform/windows/service/endpoint_windows.go) lets the approved sign-in attach a worker the service has verified. [OpenWorker](../../internal/host/broker_windows.go) requires the actual standard account. Service and worker exchange only the agreed network streams plus a separate local grant channel. No default route, account or trust is inferred. Integrating a trusted launcher, durable machine setup and route policy with the installed application still requires a controlled Windows environment. Discovery tests exercised record creation and withdrawal logic with injected registration. Real mDNS advertisement, LAN/VPN routing and Mac discovery remain open.

## 4. Reproduce and measure

Use a clean, private checkout. Follow the [sample preparation](samples.md) instructions with LF-preserved source bytes and the opt-in desktop flags. Give each run a fresh evidence directory. No test should use personal SSH paths. The [native test client](../../internal/host/control_windows_test.go) uses a disposable test account label, keys in memory and an ephemeral 127.0.0.1 address. Its desktop and self-build cases require an unlocked test session. The Draft PR records the final tested SHA, counts and package checksum.

```powershell
go mod verify
go vet -mod=readonly ./...
go -C tools/mygo tool mygo vet ../../internal/host/hostui
go test -mod=readonly -p 1 -count=1 -v ./internal/contract/... ./cmd/winrei-host ./internal/host/... ./internal/platform/windows/...
go test -mod=readonly -run '^$' -bench '^(BenchmarkReceive|BenchmarkJournalReadback)$' -benchmem -count=3 ./internal/host/tree
```

- At a1c124a the Windows test client sent and read back 89 tracked Host inputs, built an independent candidate and reconnected to run its local self-check. The installed app was never replaced.
- At 2d9de48, three 1 s benchmark samples on Ryzen 7 5800X gave median 2.56 ms per repeated read with a 1,024-entry journal reload and 0.305 ms with the journal pinned, 2,145 versus 28 allocations. The file itself was still rehashed. For a 32 MiB file, the local tree benchmark sent 33,554,432 bytes when changed and zero unchanged. These are local component measurements before the final interruption hardening. Measure end-to-end latency on the real pair.
- [Full repository failure breakdown](review.md#whole-repository-on-windows) covers the same 37 Mac-side test names on Windows. Keep those checks visible. No shared test or dependency was changed.

[#5](https://github.com/skt-t1-byungi/winrei/issues/5) archives the isolated checks.
Continue [real-pair validation](../../docs/first-pair.md) in #14.
Only the Mac integrator merges into main.
