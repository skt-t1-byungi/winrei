# Acceptance and evidence

[Roadmap](roadmap.md) · [Requirements](README.md) · [Change process](../CONTRIBUTING.md)

**Joint acceptance remains open.** See the [first pair](first-pair.md)
for what the real devices have shown and what nobody has checked yet.
Each row describes the required evidence. Record outcomes per candidate
and device in a PR or a linked test report.
Use pass, fail, blocked or skipped. Keep the original run and attach a new
result on retry. Do not publish raw private artifacts.

Record platform-only results separately from the combined candidate. The
[Mac integrator](development.md) links both tested heads and the shared
[contract revision](contracts.md) to the phase checkpoint.

## Release gates

Any observed silent data loss, unauthorized operation, wrong-target execution
or false success blocks release. Missing proof stays unverified. For alpha,
demonstrate the complete real Mac-to-Windows loop including an actual current
window screenshot and safe handling of an unavailable desktop.

| Check | Contract | Exercise | Required evidence |
|---|---|---|---|
| AT-01 | [PRD-01](spec/product.md#prd-01) · [PRD-02](spec/product.md#prd-02) · [PRD-03](spec/product.md#prd-03) | Use a Mac without the Windows SDK to edit a Windows-only app. Run the same project command from a terminal and an agent. | Both use project-owned tooling on Windows. No mandatory IDE, second AI call or project adapter. Review additions against the five product questions. |
| AT-02 | [PRD-04](spec/product.md#prd-04) · [UI-03](spec/desktop.md#ui-03) | Compare Windows 11 x64 Pro with Home and Mac versions with and without a compatible RDP client. | Commands and transfer work on both. RDP status reflects actual capability. Report native CPU, OS and skipped combinations. |
| AT-03 | [PKG-01](spec/distribution.md#pkg-01) · [PKG-02](spec/distribution.md#pkg-02) · [PKG-04](spec/distribution.md#pkg-04) | Install the DMG and EXE on clean profiles without developer runtimes. Switch the language of each system, close both settings windows, lock and unlock Windows, restart. | Flows work in English, Korean, Japanese, Simplified and Traditional Chinese, and any other language shows English. After an unlock and at sign-in only the tray icon appears. CLI resolves in a fresh shell. Services start as approved. No user-managed Homebrew or product runtime setup. |
| AT-04 | [CON-01](spec/connection.md#con-01) · [CON-02](spec/connection.md#con-02) | Discover and pair with the code only. Repeat with discovery unavailable using a direct address. Try an address with no Host. | A real command and byte-verified file round trip succeed on the intended Host. A clean, paused Host connects its first Mac with one button. No manual SSH edits. Direct entry cannot bypass enrollment. |
| AT-05 | [CON-02](spec/connection.md#con-02) · [CON-03](spec/connection.md#con-03) | Try expired or replayed codes, repeated incorrect codes, a code whose window was closed or hidden or whose PC was locked, and a changed host identity. Disconnect the new Mac on the PC. Pair again with a PC that was installed again. | No authority granted without the code. The PC states the authority with the code and names the Mac that connected. Attempts bounded. No silent key replacement. The new installation takes the place of the old one that was shown before the code, with its default and project choices. Evidence contains no live credentials. |
| AT-06 | [CON-03](spec/connection.md#con-03) · [CON-04](spec/connection.md#con-04) | Pair two Macs and two Windows machines. Revoke one Mac. Change a PC address. Unpair a PC that is off, then turn it on. Set the selected device offline. Give two PCs one name. Disconnect the default PC. | Only the intended credential is revoked. An unreachable PC leaves the list at once, is never reported as cleaned up and loses the grant after it returns. Verified rediscovery works. No fallback sends source elsewhere. Equal names and a missing default list the PCs and run nothing. |
| AT-07 | [CON-05](spec/connection.md#con-05) | Start a build, pause from Windows, request more commands, transfers and captures over a reused connection. Restart the Host. | New operations stay blocked until explicit resume. Running work survives the pause. Personal SSH and separate RDP are unaffected. |
| AT-08 | [PRD-05](spec/product.md#prd-05) · [CON-06](spec/connection.md#con-06) | Run on LAN without internet. Interrupt a transfer, rejoin and retry. Block update checks. | No telemetry or account dependency. Recover safely or report the specific blocker. No partial build or duplicate command. |
| AT-09 | [WS-01](spec/workspace.md#ws-01) · [WS-02](spec/workspace.md#ws-02) | Use a non-Git folder and a Git tree with unstaged, new and ignored files. Include spaces, Unicode and colliding names. | Eligible edits arrive with no Git mutation. Ambiguities fail safely. No escaped paths. Reading a repository cannot choose a new destination or start work. |
| AT-10 | [WS-03](spec/workspace.md#ws-03) | Place dummy secrets in tracked and untracked files. Grant a scoped exception. Change target. | Secrets withheld by default and never shown to the agent. Grant does not carry to another target. |
| AT-11 | [WS-04](spec/workspace.md#ws-04) · [WS-05](spec/workspace.md#ws-05) | Change equal-length content twice within a second. Delete a source. Add Windows-only output and modify another managed file remotely. | Detect the latest bytes and conflict. Name every conflict and let the user keep either side of each. Replaced versions are in the Trash of the Mac, and a failure there replaces nothing. No loss of manual changes or remote caches. Remove only retired owned sources. |
| AT-12 | [WS-04](spec/workspace.md#ws-04) · [WS-06](spec/workspace.md#ws-06) | Interrupt a multi-file transfer and submit competing jobs from two agents. Edit during transfer. | Never launch with incomplete input. Serialize conflicting changes. Independent workspaces stay isolated. |
| AT-13 | [RUN-01](spec/execution.md#run-01) · [RUN-05](spec/execution.md#run-05) | Run an ordinary failed build with output beyond every limit and a command whose stdout is the result. Exercise raw and structured views. | One call handles transfer, execution and result. Preserve arguments, exit, the end of long output, useful stdout and detail references. No hidden retries or invented diagnostics. |
| AT-14 | [RUN-02](spec/execution.md#run-02) · [RUN-03](spec/execution.md#run-03) | Drop the network before acknowledging a job, then during execution. Resume with the same run identity. Repeat across a Windows reboot. | No duplicate side effect. Recover real results where possible. An interrupted or unknown run never appears successful. |
| AT-15 | [RUN-02](spec/execution.md#run-02) · [RUN-04](spec/execution.md#run-04) | Launch two same-name apps in different workspaces and another outside WinRei. Replace one and explicitly cancel a separate job. Force a console program that ignores cancel, with and without remaining children. Build a .NET project with its default settings and run its result at once. | Only the verified owned instance changes. The workspace accepts the next command. No build is implicitly scheduled. Ambiguous matches fail safely. Disconnect alone does not cancel. |
| AT-16 | [UI-01](spec/desktop.md#ui-01) · [UI-02](spec/desktop.md#ui-02) | Run while locked, sign in, capture a dialog, then disconnect RDP and request a fresh capture. Let the display go to sleep, then capture a new window and one that has changed since. Close the app and request another. | Build outcome remains intact. A closed app and a locked PC get different answers. Evidence belongs to the right run and window. Blocked checks are explicit. No whole-desktop fallback. |
| AT-17 | [UI-02](spec/desktop.md#ui-02) · [UI-03](spec/desktop.md#ui-03) | Launch, list, resize and move a test app. Open Windows App for review when available. | Correct window is controlled. Handoff depends on actual RDP availability. Login stays separate from SSH. |
| AT-18 | [PKG-01](spec/distribution.md#pkg-01) · [PKG-03](spec/distribution.md#pkg-03) · [RUN-05](spec/execution.md#run-05) | In Claude Code and Codex separately, start with the [setup request](../README.md#install), a clean profile and a clean project. Verify that setup stops after the connection check. Then ask for a Windows test and window evidence in the same chat. Repeat with an existing pairing, missing PATH, blocked links and denied writes. | One shared skill. Record installed links, automatic discovery and direct reading separately. Preserve conflicts, shell profiles, existing pairings and project instructions. Report partial setup accurately. The user enters the code privately. No routine full-log or screen dumps. |
| AT-19 | [PKG-02](spec/distribution.md#pkg-02) · [PKG-05](spec/distribution.md#pkg-05) | Delete the download. Cancel and then uninstall from Installed apps with the tray running and pre-existing SSH settings. Reinstall before restarting. Audit the Mac package and Windows release notices. | Restore only owned settings and protect user files. Verify Apple signing and notarization. Explain actual Windows trust status and bundled licenses. |
| AT-20 | [PRD-01](spec/product.md#prd-01) · [RUN-01](spec/execution.md#run-01) · [UI-02](spec/desktop.md#ui-02) | Use WinRei to build a disposable candidate of its own Host. Build a separate native Windows sample. | The serving Host stays available. Retrieve real build and window evidence. Cross-stack success comes from the same general interface. |

## Windows app QA

| Check | Contract | Exercise | Required evidence |
|---|---|---|---|
| AT-22 | [UI-04](spec/desktop.md#ui-04) · [CON-05](spec/connection.md#con-05) | Exercise [semantic interaction](../testdata/uia/README.md), a false success, duplicate and stale selectors, a lost reply, human input and pause during control. Exercise [physical input](../testdata/uia/Canvas.md) in an isolated session. Compare original PNG pixels, received events, same-title decoy, file and reopened point. | Stop on conflict or pause. Respect scope and secure prompts. Keep private windows out of context. |

Since [v0.1.0-alpha.5](roadmap.md#v010-alpha5), test the
packaged CLI and Host together. Check that ordinary GUI runs reject control,
that control alone rejects physical input and that a peer missing a capability
refuses the request. Verify a saved result after reopening the app. Record
which window received input and, separately, whether a person could identify
that window during the test.

**Open evidence.** In a development build at `5123b63`, the observer could not
identify the target among two windows. The taskbar flash was unconfirmed. Track this
as a visibility improvement. Wrong-target delivery remains a
[release blocker](#release-gates). The installed pair has passed
[part of this check](first-pair.md#evidence). The [rest](first-pair.md#open-checks) is open.

## Later feature gates

| Check | Contract | Exercise | Required evidence |
|---|---|---|---|
| AT-21 | [WS-07](spec/workspace.md#ws-07) · [CON-06](spec/connection.md#con-06) · [CON-07](spec/connection.md#con-07) | Exercise live edits, a Windows original, wake support and two parallel targets. | Preserve remote originals. Report unsupported wake clearly. Keep concurrent evidence distinct. |
| AT-23 | [PKG-06](spec/distribution.md#pkg-06) | Offer an incompatible update, a tampered package and a recoverable installation failure during active work. | Reject untrusted updates, protect jobs and demonstrate rollback before enabling an updater. |

### Live edits

Exercise the Mac-original portion of AT-21 independently of wake, parallel
targets and Windows originals. Use the packaged CLI and Host of one
revision. Record OS, revision and the direct PID.

- Change equal-length content with the original timestamp, rename, delete,
  add a new file and burst-save during transfer. Compare independent hashes,
  empty files and file sets, ignored inputs, Windows-only outputs and caches.
- Check a second writer, an ordinary job without the grant, stale and other
  targets, direct exit with a surviving child, pause and changed approval.
  Interrupt upload and lose a commit reply. Prove convergence or an explicit
  stop, with zero additional launches. Preserve both versions on conflict.
- After the first upload, create a nested Git repository that excludes
  the next file. Test both ignore files and both Git and non-Git parents
  on launch and update. Verify no payload for that file reaches staging.
- Change a just-installed Windows file between batches of a 33-file update.
  Verify the app's edit, the displaced original, rollback of the other
  paths, conflict review and explicit resolution. Interrupt rollback and
  check that a retry never replaces an existing recovery copy.
- On a 10,000-file input record ten single-file saves after attachment.
  Report time to the scoped receipt, p50, p95, maximum and count within
  one second. Separate cold setup, full checkpoints and UI latency.
  Verify that an edit to another managed Windows path survives and a
  fresh inspection detects it. Check notification loss and older peers.
- Keep writing under an already excluded build directory while saving
  an existing source file. Check that excluded output neither enters the
  input nor repeatedly triggers full reconciliation. Check that a newly
  eligible Git file still reaches inspection. Repeat with 300 excluded
  outputs, a Git status refresh, a tracked spelling differing in case on
  disk and 128 unmanaged Windows outputs. Count uploads as well as commits.
  After a managed rename or
  deletion, verify the next ordinary save can use the scoped path.
- Separately save while the scheduled 30-second verification is running.
  Record start and finish on one monotonic clock and prove that the Host
  began before the save. Report only overlapping saves in that group.
  Check a second save just after completion, interruption of a large
  file read, canceled checks, concurrent Windows edits and a stale scan
  returning after a newer commit. Confirm that the scan still completes,
  the latest input survives and no old result can authorize a write.
- Stop the watcher and check that the program survives and later edits stay
  local. Collect separate proof of a verified input, an application reading
  the new value in the same process and the before and after window state.
- Report sample counts, save-to-confirmation and save-to-application delays,
  payload, CPU and peak memory at several sizes including an idle rescan.
  Separate [native Host tests](../internal/host/sync_windows_test.go), a Mac
  filesystem peer and a paired LAN run. Only the pair closes this gate.

## Performance targets

Q102 defines initial goals on a healthy local network. These are proposed
measurement boundaries for the first benchmark, not measured results.

| Scenario | Initial goal | Measurement |
|---|---|---|
| Onboard after installation | ≤ 3 minutes | First setup to verified command and file round trip, including normal approvals |
| Check a known device | ≤ 2 seconds | Request to authenticated capability status |
| Simple command overhead | ≤ 500 ms | End-to-end elapsed less measured Windows execution time, warm path |
| Small source edit | ≤ 1 second | Sync start to verified remote input, before command execution |
| Window screenshot | ≤ 2 seconds | Request to receipt of a new local image |
| Ordinary agent build | 1 CLI call | Count agent-to-CLI invocations with known target and tool |
| Unchanged repeat | 0 source file payloads | Distinguish metadata probes from content retransmission |
| Unconfirmed jobs marked successful | 0 | Include disconnect, lost acknowledgement and crash cases |

Capture operating systems, architecture, hardware, network, fixture size, edit
bytes and cache state. Separate cold and warm trials. Keep timing samples and
report median and tail behavior. Investigate misses before revising any goal.

## Fixture coverage

Start with Go console, Go Windows GUI and a Windows-only C# WPF sample. Expand
to Python scripts, Electron and C++ builds. Exercise the same CLI on each. Use
clean test profiles and synthetic files. A cross-compile alone cannot count as
a native execution or desktop check.

## Evidence record

```text
Candidate / commit
Mac head / Windows head / shared revision (when paired)
Check IDs and requirement IDs
Mac and Windows versions / architecture / session state
Fixture, input revision and test conditions
Action and expected outcome
Observed outcome and sanitized evidence reference
Pass / fail / blocked / skipped, reason and follow-up
```
