# First physical Mac and Windows connection

[Ownership and integration](development.md) · [Wire v1](wire-v1.md) · [Acceptance](acceptance.md)

**The first physical connection works.** On 2026-12-22 an Apple Silicon Mac
paired with the owner's Windows 11 x64 PC, ran commands and moved
byte-identical files in both directions. See the
[evidence](#evidence-from-the-physical-pair). On 2026-12-23, builds from
`main` paired the devices under [D-006](changes.md#subsequent-decisions). [#14](https://github.com/skt-t1-byungi/winrei/issues/14)
holds the history up to that point.

## Current state

**Two Macs used the same PC on 2026-12-30.** The [second Mac](#second-mac-on-the-same-pc)
opened Windows App from the CLI and kept its pairing across a restart.
The owner then disconnected only that Mac in WinRei Host. The original
Mac still passed `inspect` and is the only Mac left in the Windows list.

**Code-only pairing and the Go sample loop worked on the first pair.**
On 2026-12-29 the [signed Mac app and CLI](../packaging/macos/README.md)
and Windows Host used [`e8f62f6`](https://github.com/skt-t1-byungi/winrei/commit/e8f62f69125fbdff6677ee17d43deb16455e0f37)
with [D-008](changes.md#subsequent-decisions). The owner paired once.
A rebuild kept access. The [physical checks](#code-only-pairing-and-window-capture)
covered command execution, file transfers, interrupted work and fresh captures of
a Windows app before and after a Mac edit.

The owner then updated the Windows Host to `f30f5a5`. The signed pairing
survived. Pause blocked new work and capture. A running Go window survived
pause and lock. Capture was refused while locked and succeeded with a new
window ID after unlock.

After reboot the service and worker started, and the same Mac passed
`inspect`. The panel failed with step 13 during a
[locked sign-in](../packaging/windows/handoff.md#current-state).
The [later restart](#sign-in-after-the-update) tested the fix on the same PC.
Preserve the working signed pairing and the separate, older pending removal.

Later that day both devices moved to [`99eceba`](https://github.com/skt-t1-byungi/winrei/commit/99eceba)
with the decisions [D-009 to D-015](changes.md#subsequent-decisions). The
owner updated the Host first, then the Mac app, CLI and skills followed.
The pairing survived. See the [checks](#checks-after-the-screen-review).
On 2026-12-30 the same steps brought Korean output (D-016), the icon in the
colors of the mark and the end of stale running jobs. The Host now runs
`8042231` and the Mac [`39f7538`](https://github.com/skt-t1-byungi/winrei/commit/39f7538),
with [these checks](#checks-of-korean-output-and-the-icon). Nothing in the
Host changed between the two.
Update both devices together, because an older Mac app may not find an
updated Host after its address changes.

- Installation, updates, elevation, pairing codes and revocation belong to the
  owner, each time. See the [Windows setup guide](../packaging/windows/README.md).
- Retain original binaries for any ad hoc credentials still in use.
  [Changing the signature](../packaging/macos/README.md#existing-ad-hoc-pairings)
  can leave the original key inaccessible to the new build.

## Resume

Read [AGENTS.md](../AGENTS.md) and the issue of your task. Work in a clean
worktree on a new branch from `origin/main`.

```sh
git fetch origin
git worktree add -b codex/my-task ../winrei-my-task origin/main
```

Each side tests natively. Preserve the Host that serves the active pairing.

## Next work

Run these checks on the merged build. Keep the relevant issue open until
its required checks pass. Report failures there and verify each follow-up PR
on the affected devices after merge. A change to the pairing exchange or
its pins needs a new review.

1. **Windows startup** ([#19](https://github.com/skt-t1-byungi/winrei/issues/19)).
   Verify sign-in with another account, recovery after a failed update,
   the update lock and wait for the stopped process, and removal with
   protected files and unrelated startup entries.
2. **Real devices** ([#21](https://github.com/skt-t1-byungi/winrei/issues/21)).
   Test a lost initial acknowledgement. Repeat the outage across a reboot. See the
   [Wi-Fi checks](#one-wi-fi-interruption) for the cases already covered.
   Restart the original Mac with its signed app and CLI. Test the **Mac app**
   handoff on a Mac allowed to run Windows App. The [second Mac](#second-mac-on-the-same-pc)
   covered the CLI path only. Use a second PC for target selection and
   address changes (AT-06) and Windows Home for the edition comparison (AT-02).
   Verify the replacement notice and saved choices after reinstalling a PC.
   With owner approval, unpair an offline test PC. When it returns, use
   `inspect` from the same build and check removal on Windows (AT-05, AT-06).
   An unconfirmed removal remains pending.
3. **Public alpha readiness** ([#24](https://github.com/skt-t1-byungi/winrei/issues/24)).
   Verify the rest of the setup, installation on clean profiles and VoiceOver.
   Repeat both agent workflows on the release candidate and complete the
   remaining release checks.

## Remaining checks

These results cover parts of the acceptance cases. Follow the linked issues
for individual checks and keep the [release gates](acceptance.md#release-gates)
open until the release candidate passes them.

Record the merged SHA and tree, builds used on each device, contract revision,
OS, architecture, session state, commands and each AT result on the issue.
Use pass, fail, blocked or skipped. Redact account names, addresses, codes,
keys and private logs. Windows hands off by PR. Follow [development
§5](development.md#5-integrate-on-mac) for subsequent coupled changes.

## Evidence before the physical pair

[#5](https://github.com/skt-t1-byungi/winrei/issues/5) archives the checks of
the private merge on 2026-12-22, at the shared tree of
[`0cd8fa3`](https://github.com/skt-t1-byungi/winrei/commit/0cd8fa39aafa6395c7d795c4d6e118ccc5208737):
[Mac #11](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7919876162),
[Windows #12](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7919950369)
and the [enrollment exchange](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7919648263).
They used local peers and simulated service creation, and approved no physical
acceptance or release.

## Evidence from the physical pair

On 2026-12-22 an Apple Silicon Mac on macOS 27.3 paired with a Windows 11
x64 PC over the owner's Wi-Fi. The network kept its Public label. The PC ran
the installed Host from `43e09d4` under the signed-in account. The Mac ran
the CLI from the trial commit `195b211`. Enrollment was active only on the
trial branches then, not on `main`. The owner entered the
code, compared the full fingerprint and approved on the PC.

| Check | Result |
|---|---|
| Pair by direct address, reach SSH with the pinned Host key (AT-04, partial) | Pass |
| `inspect` at normal speed | **Fail**, 12 of 12. The Host kept the workspace for about 0.2 s after its probe command and refused the next acquire as busy |
| `inspect` with the same CLI slowed by pausing its process | Pass once. The device became ready |
| Output, exit 0, exit 7 and a missing program (AT-13, partial) | Pass in two rounds |
| Exact bytes of an empty, a 300 KB binary and a Korean-named file, there and back | Pass in two rounds. Windows hashed the binary |
| Mac edit read on Windows, file made on Windows pulled to the Mac | Pass in two rounds |
| Eight commands in a row without a pause | Pass |
| CLI killed during a command, then lookup by request ID (AT-08, partial) | Pass. The command ended once with its exit 5 and its file came back. No replay |

The two rounds left 0.5 s between CLI calls. A rebuilt ad hoc CLI cannot read
the paired key, so the fixes needed a new pairing.

Later that day the same pair moved to the Host from `a16202a` and the CLI from
trial commit `0c4bd0c`, with the [six-letter check value](wire-v1.md). The
owner entered the code, compared the letters on both screens and allowed the
Mac on the PC.

| Check | Result |
|---|---|
| Old pairing after a PC restart, with the service started by hand | Pass with the slowed old CLI. The normal-speed failure above repeated until then |
| Revoke from the Mac while connected | Pass in 0.3 s. Both lists were empty, no job or connection remained. The execution copies stay on the PC by design |
| Remove `43e09d4`, install `a16202a` | Pass, reported by Windows. The installed file had the expected hash |
| Allowed on the PC, but not confirmed on the Mac within 2 minutes | The Mac refused and stored nothing. The PC dropped the lapsed approval and later listed one Mac only |
| `inspect` at normal speed | Pass, 12 of 12 |
| Commands, exit codes and the file checks above, at normal speed | Pass |
| 15 edits, each followed at once by a run that reads it | Pass, 15 of 15 |
| CLI killed after 3 s, then a new connection | Pass. The command finished and its file came back |
| Discovery | Nothing while the Host was paused. Found with a usable IPv4 address after resume |
| Background job: state, exit 5, logs after it ended | Pass. No logs are available while it runs |
| Pause on the PC for about 30 s, then resume (AT-07, partial) | Pass. Status and a new command were refused as paused, and that command never ran. Both worked after resume without a new pairing |
| Cancel a background console program | **Not stopped.** It has no window to close, and the CLI cannot request an approved forced stop. The job stayed `running`, blocked its workspace as busy and ended by itself |

The third round used the Host from `7be83a5` and the CLI from trial commit
`3a741c7`, with the [forced stop and the Mac name](changes.md#subsequent-decisions).

| Check | Result |
|---|---|
| Update `a16202a` to `7be83a5` in place | Pass at the first try, reported by Windows. Expected hash, same firewall rules, window and worker reopened, no copies left in the program folder. The way back after a failed start was tested only in a temporary folder |
| Old pairing after that update | Pass. Ready 3 of 3, commands and file checks at normal speed |
| Revoke, then a new pairing with the new CLI | Pass. Both lists were empty in between |
| Notice on the PC to confirm on the Mac, after Allow | Seen, gone after the confirmation. Reported by Windows |
| Mac name in the PC list, generated name under it | Seen, one Mac. Reported by Windows |
| `inspect`, commands, exit codes and file checks at normal speed | Pass, ready 6 of 6 |
| `cancel --force` on a console program that a plain cancel left running (AT-15, partial) | Pass. The next command in that workspace ran at once and a run in another workspace stayed alive |
| `cancel --force` after the command returned 6 and left a child | Pass. The workspace was busy before and free after. The recorded exit stayed 6 |
| Foreground run whose CLI was killed | Pass. Reported as `running`, then ended by `cancel --force` |
| CLI killed after 3 s, then a new connection | Pass. The command finished and its file came back |

The fourth round, on 2026-12-23, used the Host and the CLI from `main` at
`0d08bf3`.

| Check | Result |
|---|---|
| Update `7be83a5` to `0d08bf3` in place | Pass at the first try, reported by Windows. Expected hash, same firewall rules, one Mac still listed |
| Old pairing after that update | **Not tested.** The PC listed no Mac any more before the check ran, most likely removed in the PC window |
| CLI from `main` against a PC that the Mac still stores | Refused with `identity-changed`, before the letters |
| Revoke from the Mac after the PC had already dropped the grant | Pass. `revoked`, nothing left pending |
| New pairing with six letters and approval on the PC | Pass. Ready 3 of 3 |
| Commands, exit codes, a missing program, exact bytes both ways, a Mac edit read on Windows, a file made on Windows | Pass, 11 of 11 |
| `cancel --force`: a program that ignores a plain cancel, a child left behind, a killed foreground CLI | Pass, 8 of 8. No process left |
| CLI killed after 3 s, then a new connection | Pass. The command finished and its file came back |

The fifth round, on 2026-12-24, used the Host from `aee471d`, removed and
installed again, and the CLI from `b94a4e0`.

| Check | Result |
|---|---|
| Pair again at the stored address (AT-05, partial) | Pass at the second code. The first was refused as a wrong or closed code. The CLI named the stored PC, and the new installation took its place in the list |
| Commands, exit codes, a missing program, exact bytes both ways, a Mac edit read on Windows, a file made on Windows | Pass, 11 of 11 |
| `cancel --force`: a program that ignores a plain cancel, a child left behind, a killed foreground CLI | Pass, 8 of 8. No process left |
| CLI killed after 3 s, then a new connection | Pass. The command finished and its file came back |
| Owner's impression | Three confirmations on two devices are too many. This led to [D-008](changes.md#subsequent-decisions) |
| Unpair while the PC is off (AT-06) | Not tested |

## Code-only pairing and window capture

On 2026-12-29 both sides ran Go 1.27.5 builds of `e8f62f6`, source tree
`9775b544b2aab8227230ce08ff365d2ceb67292e`. The pair was an Apple Silicon
Mac on macOS 27.3 and a Windows 11 Pro x64 PC with an active desktop.

| Check | Observed result |
|---|---|
| [In-place Host update](https://github.com/skt-t1-byungi/winrei/issues/23) | The original CLI at `b94a4e0` reported offline while the manual service was stopped. After service start, `inspect` passed on both `aee471d` and the updated Host with the same grant. The installed unsigned EXE matched two Windows builds. |
| Online removal and new pairing (AT-04, AT-05) | After revocation from the original CLI, Windows listed zero Macs. After the owner entered the code in the signed app, Windows listed one Mac and showed the new Mac notice. The same PC and Host identity were retained. |
| [Access after rebuild](https://github.com/skt-t1-byungi/winrei/issues/18) | The rebuilt CLI passed `inspect`. The rebuilt app refreshed the same pairing to ready without a second code. The app code hash changed and the CLI code hash stayed the same. |
| [Files and commands](https://github.com/skt-t1-byungi/winrei/issues/21) (AT-08–AT-14) | Console arguments, bytes and exit codes matched. The CLI preserved conflicting edits. Interrupting a 16 MiB transfer left prior content intact. Interrupting the CLI during execution returned unknown, then status and logs confirmed one execution and exit 0. |
| [Actual Go window](https://github.com/skt-t1-byungi/winrei/issues/20) (AT-15–AT-17, AT-20) | An equal-length edit with unchanged modification time produced a different verified input. Fresh captures showed `dialog-A` and `dialog-B` with Korean text. Moving and resizing the second window changed its bounds and image. Both runs exited 0 after targeted cancel requests. |

The CLI reported RDP status as unknown. The WPF sample was skipped
because the PC lacked the .NET 10 SDK and desktop runtime.

### Follow-up checks on the same build

- Replacing a managed GUI run closed the first run with exit 0 and created
  a distinct run and window. Targeted cancellation closed the new one.
  Capture after closure returned `desktop-unavailable` without writing an image.
- A disposable parent returned 0 while its child still held the workspace.
  The next command reported busy. Forced cancellation by run ID freed the
  workspace. The child had started and its delayed write never happened.
  In another trial, a console run stayed active after a normal cancel.
  Forced cancellation stopped its tree. A same-name executable in a second
  managed workspace finished independently with its expected exit 12.
- A Windows name collision between `I.txt` and `ı.txt` blocked preview and
  execution. A synthetic sensitive file was excluded, sent once with
  `--allow-once`, then deleted from the managed copy on the next sync.
  This covered one PC only.
- Claude Code 2.1.358 used the installed skill to build, run, list windows,
  capture, close and verify a Go dialog. The test runner restricted the
  commands and target and hid identifiers. Codex used the same installed CLI.

The [LAN timings](acceptance.md#performance-targets) used an M3 Pro Mac
with 36 GiB of memory and a Ryzen 7 5800X PC over Wi-Fi. Each row shows
one first request, then the median and maximum of ten warm requests.
Caches were not flushed. Measurements include CLI startup.

| Operation | First (ms) | Median (ms) | Max (ms) |
|---|---:|---:|---:|
| Inspect including a command and file round trip | 596 | 618 | 713 |
| Change a 1 KiB file through command completion | 719 | 639 | 708 |
| Simple command less Windows execution time | 321 | 422 | 441 |
| Receive a fresh window image | 915 | 896 | 980 |

Inspect and edit times bound the shorter status and input checks from
above. All ten unchanged repeats sent zero source files. Setup time and
recovery from network loss remain unmeasured.

## Checks after the screen review

On 2026-12-29 both sides ran builds of `99eceba` on the same pair. Files and
windows were synthetic.

| Check | Observed result |
|---|---|
| Update of the Host from `f30f5a5` ([#38](https://github.com/skt-t1-byungi/winrei/issues/38), partial) | The installed file has the hash of the build. Service, startup entry and both firewall rules are in place, no setup process is left, and the Mac connected without a new code. |
| PC name ([#46](https://github.com/skt-t1-byungi/winrei/issues/46)) | On a Public network, discovery shows a neutral name. The paired Mac shows the real one. |
| File changed on both sides ([#45](https://github.com/skt-t1-byungi/winrei/issues/45)) | Nothing was sent or run. After `resolve`, once for each side, the replaced version was in the Trash and the next command ran. |
| Locked PC ([#57](https://github.com/skt-t1-byungi/winrei/issues/57)) | `run --gui` started nothing and said why. With an app open, `windows` and `screenshot` said that it still runs. After the unlock only the capture was repeated. |
| Tray ([#40](https://github.com/skt-t1-byungi/winrei/issues/40), [#42](https://github.com/skt-t1-byungi/winrei/issues/42)) | The icon came back without the window after two locks. A click opens and hides the window. Seen by the owner. |
| Remote Desktop ([#47](https://github.com/skt-t1-byungi/winrei/issues/47), partial) | `inspect` says ready. Windows App was not installed on the Mac. |

## Checks of Korean output and the icon

On 2026-12-30, with the Host at `8042231` and the signed Mac app and CLI at
`39f7538`, on the same pair and without a new code.

| Check | Observed result |
|---|---|
| Update of the Host from `99eceba` | The installed file has the hash of the build. The service runs with automatic start, and `inspect` says ready. |
| Korean output ([#66](https://github.com/skt-t1-byungi/winrei/issues/66)) | `ping` and the error of `cmd /c type` are readable. `--raw` still gives the original CP949 bytes. |
| Icon ([#70](https://github.com/skt-t1-byungi/winrei/pull/70)) | Photographed on both devices in its normal state, in the colors of the mark. On this PC Windows keeps it among the hidden icons. |
| Ended jobs ([#71](https://github.com/skt-t1-byungi/winrei/pull/71)) | Less than two minutes after the first start, all seven receipts that had stayed `running` since the day before had an outcome, and the menu bar icon left the running state. |

Not seen on the devices: the other states of the icon and a switch between
light and dark while the apps run.

## Sign-in after the update

On 2026-12-30 the owner restarted the Windows 11 Pro x64 PC with Host
`8042231`. The Mac used the signed CLI at `39f7538` on macOS 27.3 arm64,
wire v1 / D-016. The installed Host still matched the
[recorded hash](../packaging/windows/handoff.md#current-state).

- **First unlock (PKG-02, AT-03).** The service started about 20 seconds
  after boot. The worker started at 50 seconds while the desktop was
  locked. At 57 seconds one worker and no panel were present. The first
  unlock and tray launch were at 65 seconds. The owner saw no error or
  window. Windows UI Automation found one WinRei Host button among the
  hidden icons. The same Mac reached the PC before and after unlock.
- **Interrupted command (RUN-03, AT-14).** One background command recorded
  its start and waited. After the restart, two status checks on the original
  run returned exit code `1073807364`. The file had one start and no end.
  The command was never resubmitted. A [later Wi-Fi interruption](#one-wi-fi-interruption)
  tested network loss separately.
- **Paused restart (CON-05, AT-07).** The Mac received `paused` before the
  restart and again after the PC returned. The owner saw **Resume access**.
  After the owner resumed access the same Mac passed `inspect` and ran a
  new command. The worker and tray had started at 51 seconds, after unlock
  at 32 seconds. After resume, UI Automation found one visible button
  named WinRei Host again. Its name during the pause was not measured.

These checks cover one Windows account. See
[#19](https://github.com/skt-t1-byungi/winrei/issues/19) for the remaining
account, update and removal checks.

## One Wi-Fi interruption

On 2026-12-30 the same unlocked pair used Host `8042231` and signed Mac CLI
`39f7538` (wire v1 / D-016). Windows disconnected from Wi-Fi once with
owner approval and rejoined the same saved network. The Mac found the
paired PC before and after the interruption.

| Check | Observation |
|---|---|
| Transfer (AT-08, AT-12) | A 512-file, 24 MiB transfer failed. No input files or launch marker appeared in the empty workspace. A fresh submission verified all files. A pulled sample matched byte for byte. |
| Background command (AT-14) | The same run was still running after reconnection. It eventually returned the expected exit 7. The marker file contained one start and one end. |
| Foreground request (AT-14) | The Mac was still waiting after reconnection. Interrupting the local wait returned `unknown` with no exit or run ID. Looking up the original request recovered the run ID and exit 0. A second lookup by run ID agreed. No resubmission. |

In a separate transfer, the Mac changed one of 96 edited files while
preserving its length and modification time. WinRei refused to launch and
preserved the previous tree. A competing command for that workspace was
refused while an independent workspace ran. A fresh submission sent 96 files
and verified all 512. The edited file matched when pulled.

### Process and window checks

- **AT-15.** A console test kept running after a normal cancel. With owner
  approval, forced cancellation by run ID ended that test and freed its
  workspace. Two other `cmd.exe` instances started outside WinRei kept
  their original process IDs and creation times. The delayed child marker
  was absent after its deadline.
- **AT-17.** The Mac moved a directly launched test window and resized it
  from 420×190 to 540×230. Its window ID stayed the same. Fresh captures
  showed the window before and after the change. It closed on a normal
  cancel. RDP was ready. Before Windows App was installed, `winrei desktop`
  returned installation guidance.

After Windows App was installed, macOS rejected the address format sent by
the installed CLI. A separate request with the address value URL-encoded
passed the macOS URL check. Local policy prevented Windows App from
starting even when opened on its own. This Mac never reached sign-in.
The [second Mac](#second-mac-on-the-same-pc) exercised the CLI fix in
[#78](https://github.com/skt-t1-byungi/winrei/pull/78).

[#21](https://github.com/skt-t1-byungi/winrei/issues/21) remains open.
These runs did not isolate loss of the initial background acknowledgement
or combine an outage with a restart.

## Second Mac on the same PC

On 2026-12-30, Mac B (Apple M3, macOS 27.3.1 arm64) used the ad hoc CLI
from [`c1fae9b`](https://github.com/skt-t1-byungi/winrei/commit/c1fae9bf42d9103c30b8688d2fa422fd51ff79b1)
(tree `2eb23b2`, Go 1.27.5, wire v1 / D-016). The installed Host on Windows
11 Pro x64 build 26300 matched the [recorded hash](../packaging/windows/handoff.md#current-state)
for `8042231`. Mac A is the original signed Mac, last recorded at `39f7538`.
The owner reported A's results. Its build was not rechecked.

| Check | Observation on these builds |
|---|---|
| Discovery and direct entry (AT-04) | B had no saved PC. `discover` found one candidate on the shared network. The owner typed the matching address and paired once through the CLI. Windows listed both Macs separately. B passed `inspect`. Discovery remained available. |
| Transfer and result (AT-12, AT-13) | `run` sent two synthetic inputs. Windows verified the file hash and returned the intended exit 7. `status` agreed and `pull` returned all 65,547 bytes unchanged. |
| Window capture (AT-16, AT-17) | Windows built and ran a Go dialog. Only the selected 133 × 140 window was captured. After a normal cancel by run ID, `status` showed exit 0 and capture returned `closed` with no image. |
| B restart (CON-03) | B restarted after the session checks below. The CLI hash and saved target were unchanged. `inspect` passed without another code. A did not restart. |
| Selective revocation (AT-06) | A passed `inspect` before and after the owner removed only B in Windows. B's original CLI returned `denied` (exit 1). Its local entry remained. Windows listed only A. |

### Windows App from the CLI

1. **Before installation (AT-02, UI-03).** With RDP ready, `winrei desktop`
   printed a lock warning and App Store guidance and exited 1. The owner
   installed Windows App 11.4.6 and confirmed that it opened on its own.
2. **Handoff and sign-in (AT-17, UI-03).** Both requests after installation warned about
   locking and returned 0. The owner reported a timeout on the first attempt.
   Before retrying, B showed no RDP connection to the PC and Windows
   reported a console session. On the second attempt the owner confirmed
   sign-in to the intended PC and the session changed to RDP.
3. **Disconnect and unlock (AT-16, UI-01, UI-02).** A new test dialog was
   captured during the session. After disconnect the owner saw the PC lock.
   `inspect` reported `ready` with desktop `unavailable`. The run stayed
   active. Capture returned `desktop-unavailable` and wrote no file. After
   the owner unlocked the PC, a fresh capture of the same run showed the
   test text again. The dialog closed normally by run ID with exit 0.
   The synthetic files and images were removed.

The [ad hoc CLI](install.md#3-connect-them) kept its own key. The WinRei
app path remains unverified. This one-PC check also leaves offline removal,
two-PC routing and the later Host changes in [#80](https://github.com/skt-t1-byungi/winrei/issues/80)
and [#81](https://github.com/skt-t1-byungi/winrei/issues/81) open.
