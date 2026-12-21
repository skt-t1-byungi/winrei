# Windows review · #8

[Mac decisions](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7917064300) · [Original evidence](handoff.md) · [Run the samples](samples.md)

Windows 11 Pro 26300 x64, interactive session, Go 1.27.3. Review baseline `3620d75`. Windows code under review `b7abe50`, including the merged Mac #9 tree from `172cba2`. The PR records the final clean build and test counts. All approvals and names here are synthetic. No remote endpoint, service installation or system configuration change.

## Consent at minimum size · CON-02/03/05, AT-04/05/07

Native MyGo previews at 500 × 420 outer size and 484 × 411 content, 96 DPI. The earlier build used the same synthetic long names in a test-only preview. The footer begins at y = 342. Select an image for its native dimensions.

| Before | After |
|---|---|
| ![256 W characters hide the fingerprint and all permissions](evidence/review/before-en.png) | ![One-line name, complete fingerprint and all three scopes in English](evidence/review/after-en.png) |
| ![180 UTF-8 bytes of Korean push the scope below the body](evidence/review/before-ko.png) | ![Korean scope visible with initial focus on Decline](evidence/review/after-ko.png) |
| ![A late click after expiry unintentionally paused access](evidence/review/before-expired.png) | ![Same click after expiry leaves the Host unpaused](evidence/review/after-expired.png) |

- English fingerprint, command and capture positions moved from y = 366/457/566 to 163/230/309. In Korean, command and capture moved from 346/455 to 231/309. The full device label is available on hover. The fingerprint wraps. The compact layout keeps the common title, divider, inset and footer.
- Tab and Page Down could not reveal the scopes before. Page Up/Down now scroll the content. Approval requires every scope and the complete fingerprint to have been visible for the current ticket. Decline is the safe default. Six settled native frames per language were pixel-identical within each set.
- Repeated clicks at (420,377) could change global access after the two-minute timeout. Expiry feedback appears in the header. A 500 ms guard starts when the action changes, including on poll, recovery and ticket replacement. A new approval also has its own 600 ms delay. The guard is time-limited. The RDP label now specifies the host role.
- MyGo Tester covered 100%, 150% and 200% layout, a 256-character fingerprint, keyboard activation, external state, failed reads and repeated transitions. Physical mixed DPI, screen readers and real pairing remain open. See `TestReviewAtMinimumSize`, `TestReviewKeyboardOverflow`, `TestConsentTransitions` and `TestReplacementTicketResetsConsent`.

## Windows notification area

With the native QA instance hidden, Windows Shell automation located its own notification icon in the overflow area. A left mouse click opened the real MyGo panel. Pressing Pause in the panel changed the isolated backend and settings. A right click opened a native popup belonging to the QA process. The popup did not expose its menu items to inspection, so individual right-click actions remain unverified.

| Tray click | Pause from panel |
|---|---|
| ![Notification panel opened by the actual tray icon](evidence/review/tray-shell.png) | ![Synthetic paused state reflected in settings](evidence/review/tray-action.png) |

## Reliability and ownership

| Finding | Reproduction and change | Regression |
|---|---|---|
| RUN-03, WS-06 · AT-14 | Three of eight injected Host exits exposed an unrecoverable fence. The first protected receipt and active fence now share a private reservation. A launch failure never publishes a run. Recovery checks the exact lease, original key, input and identity, and preserves an unknown or observed exit. | `TestJournalCrashWindows` exits the Host subprocess after manifest, intent, fence, launch, run receipt, logs, exit or failure. `TestRecoveryReservations` covers old records and contradictions. Real process exits, simulated prior boot. |
| CON-05, RUN-03 · AT-07/14 | Post-dispatch denial lost both confirmed IDs. Now the observer returns unknown with the original key, verified input, RunID and an access error. No output, log reference or exit leaks. Pre-dispatch denial remains distinct. | `TestPauseAfterDispatch`, `TestObserverDisconnectAndRevocation` |
| WS-04/06 · AT-11/12 | A child scheduled before the next receipt write could not edit its own source. Release the verified input handles after process creation and job assignment, immediately before resuming the suspended child. The workspace lease continues through descendants. | `TestChildCanEditImmediately` changed from probe exit 93 to 0 and refuses the next conflicting transfer. |
| PKG-02, RUN-05 · AT-19/13 | Uninstall deleted alternate streams and log eviction counted unrelated files. Verify the pinned image and sole data stream before deletion. Validate path-bound protected records before counting or evicting logs. Refuse overwrite. | `TestRemovalPreservesImageStream`, `TestLogRotationOwnership`, `TestLogRotationIgnoresModifiedRecords` |
| UI-02 · AT-16/17 | Mac selects a window and lists again before acting. The preview expires the selected ID on relist. `TestSelfHost` demonstrates the mismatch, denies stale actions and verifies the fresh selection. | [Agreed direction](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7917064300) for the adapter branch is helper-owned references across connections with live window and desktop lifetime checks. |

Recovery requires both a later boot and a lower uptime. Missing evidence or a late check can leave a fence intact. No reboot or logoff was performed. No automated resubmission, mutable SSH settings or machine-wide service is involved.

## Whole repository on Windows

`go test -mod=readonly -count=1 ./...` with isolated APPDATA still fails the same 37 top-level tests as #9 alone. These findings are for Mac review. No test or shared package was changed to suppress them.

| Package | Count | Windows observations |
|---|---:|---|
| cmd/winrei | 14 | 13 settings errors from Unix permission checks on Windows directory modes. TestRestartAfterLostAck then indexes an empty start list in its own failing setup. Use a disposable APPDATA for Windows reproduction. |
| internal/activity | 3 | The non-Unix lock implementation returns os.ErrInvalid. |
| internal/client | 5 | The workspace snapshot is removed while still open, resulting in a sharing violation. |
| internal/macui | 1 | TestMenuScrollClearance measures rows below 44 and insufficient bottom clearance on Windows. Recheck with Mac fonts. |
| internal/setup | 14 | Symlink privilege failures, non-Unix ownership checks and extensionless command lookup on Windows. |

Run the [native suite](handoff.md#reproduction) with all opt-in flags. For the noninteractive race run use an isolated LLVM-MinGW toolchain on PATH with CC=clang, CGO_ENABLED=1 and GORACE=atexit_sleep_ms=0. Keep private logs and toolchains outside the repository.
