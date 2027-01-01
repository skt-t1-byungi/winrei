# The first physical pair

[Development](development.md) · [Wire v1](wire-v1.md) · [Acceptance](acceptance.md) · [Checks on Windows](../packaging/windows/verification.md)

An Apple Silicon Mac and the owner's Windows 11 Pro x64 PC have been paired since
2026-12-22. Over the owner's Wi-Fi they ran commands, moved byte-identical files
in both directions and captured real windows. This page has the current state,
what nobody has checked yet and a summary of the evidence. The dated reports are
in the [full version at `67812db`](https://github.com/skt-t1-byungi/winrei/blob/67812db/docs/first-pair.md).

## Current state

As of 2027-01-01:

| | |
|---|---|
| Host on the PC | `v0.1.0-alpha.5` (`1db0257`), starts with Windows, TCP 49731 for the code and 49732 for SSH |
| App, CLI and skills on the Mac | `v0.1.0-alpha.5` (`1db0257`), signed with a Developer ID and notarized |
| Contract | wire v1 / D-016 |
| Paired | The original Mac only. The [second one](#two-macs-and-windows-app) was removed on the PC |
| Release | `v0.1.0-alpha.2` was the first public one. This pair runs the published files of `v0.1.0-alpha.5` |

- The owner approves every install, update and removal and starts every pairing.
  Never ask for a code or an address.
- Leave the installation, the pairing, the workspaces and the older pending removal
  on the Mac as they are. Test a new Host as a separate instance.
- Update the Host first, then the Mac app, the CLI and the skills. An older Mac app
  may not find an updated Host after its address changes.
- Keep the original binaries of any ad hoc pairing. A new signature
  [cannot read its key](../packaging/macos/README.md#existing-ad-hoc-pairings).

On 2026-12-31 the installers of `v0.1.0-alpha.3`, then of `v0.1.0-alpha.4` updated both
sides in place. The pairing and the workspaces stayed. With alpha.3 an edit reached the
next run, a failing program returned its exit code, a Go window was opened and captured,
`pull` brought a file back and the next command ran right after `cancel --force`. With
alpha.4 the [example of the README](../README.md) worked on a WPF project without extra
options, also with the display of the PC turned off.

On 2027-01-01 the published `v0.1.0-alpha.5` updated both sides in place. The setup file
was downloaded and opened through WinRei, and the owner approved it on the PC. The
pairing, the service and the firewall rules stayed. Windows now lists WinRei Host under
**Installed apps**. [App control and live sync](#evidence) worked with synthetic apps.

The help with the Windows App sign-in, Japanese and Chinese, and freeing a project
after a restart are installed but have not been checked on this pair.

## Open checks

Nobody has seen these on real devices. The issues that listed them are closed, so
open a new one for the check you take up. Record the commit, builds, contract,
system, session state, commands and each AT result there as pass, fail, blocked or
skipped, without names, addresses, codes, keys or private logs.

**Setup and startup on Windows**

- What Windows shows for the published setup file after a download with a browser.
  The one on this pair was downloaded with `curl`.
- Sign-in with another Windows account. It must not start the worker or the tray
  icon of the selected account, also while access is paused.
- The way back after a failed update, the update lock and the wait for the stopped
  process, on a real installation.
- An update approved by another administrator while a command runs.
- With a second Windows account, a helper that refuses a launch pipe of the other one.
- Removal with protected files and unrelated startup entries.
- Removal from **Installed apps** in the Windows settings on a disposable PC, with the
  approval by Windows, the tray icon running, a restart and a new installation (AT-19).
  This pair has the entry since `v0.1.0-alpha.5`. Nobody has removed the Host with it.
- The remaining steps of the [installation check](../packaging/windows/verification.md#check-on-a-real-installation),
  clean profiles and Windows Home (AT-02, AT-03).

**Connection**

- A lost first acknowledgement of a background command, and an outage across a restart (AT-14).
- A restart of the PC in the middle of a command, with the installed Host.
  The next command must run at once, also after Shut down with fast startup on.
- Pairing with discovery unavailable, with an expired or replayed code, on a locked
  PC and with a changed Host identity (AT-04, AT-05).
- A restart of the original Mac with the signed app and CLI (CON-03).
- Unpairing while the PC is off, then its return (AT-05, AT-06).
- A second PC: target selection, changed addresses, reinstalling
  one of them (AT-06) and an exception for a sensitive file that stays with one PC (AT-10).
- Pause and Disconnect while the installed Host applies many files, and Disconnect
  just before a program starts.
- Pause before a new Mac first signs in with its own key, and the cleanup of its
  lapsed grant.
- Revocation from the Mac with the list open on Windows.

**Windows and desktop**

- `dotnet build`, `run --gui` and `screenshot` one after another on a WPF project,
  after the display of the PC has gone to sleep by itself (AT-15, AT-16). They passed
  with a display that a command had turned off.
- The same on a laptop with a closed lid, whose display may not turn on.
- Opening Windows App from the Mac app. Only the CLI path has been used.
- Text size, mixed display scales, screen readers and VoiceOver, and the name of the
  tray icon while access is paused.
- The other states of the menu bar and tray icons, and a switch between light and
  dark while the apps run.
- The rest of [app control](cli.md#qa-of-a-running-app) on the installed pair (AT-22): mouse
  and keyboard with `--input`, a pause or a person using the PC during control, a lost
  reply, and the saved result after the app is opened again. Only test builds with a
  temporary Host have run them.
- The rest of the [live edit checks](acceptance.md#live-edits) on the installed pair (AT-21):
  a conflict with a file changed on the PC, a lost connection, a pause, a large project
  and a project command such as `dotnet watch`.

**Release**

- Both agent workflows on the release candidate (AT-18) and the other
  [release gates](acceptance.md#release-gates).
- A review of pairing, service and setup by a person. See the
  [review status](wire-v1.md#review-status).

## Evidence

Files, names and windows in these checks were synthetic.

| Area | Seen on the devices |
|---|---|
| Pairing · AT-04, AT-05 | Discovery and direct address. One six-digit code is enough since `e8f62f6` (D-008). A wrong or closed code was refused. A reinstalled PC took the place of its old entry. The pairing survived rebuilds of the signed app and every Host update since |
| Revocation · AT-06 | From the Mac in 0.3 s and from the PC, for one of two Macs. The other Mac kept its access |
| Pause · AT-07 | New commands, transfers and captures were refused, also after a restart. An open window stayed open. Work resumed without a new code |
| Files · AT-08 to AT-12 | Same-size edits with an unchanged time arrived. Fifteen edits in a row were each read by the next run. Conflicts stopped the run, and the replaced version was in the Trash. An interrupted transfer of 512 files left nothing behind. A sensitive file was withheld, sent once with `--allow-once` and removed from the PC with the next run |
| Commands · AT-13 to AT-15 | Exact output and exit codes. After a killed CLI, a Wi-Fi outage or a restart, a lookup by request found the one execution, without a replay. `cancel --force` ended a program with all it started and nothing else. With `v0.1.0-alpha.4` the app ran right after a plain `dotnet build` (SDK 6.0.410), three times |
| Windows · AT-16, AT-17, AT-20 | A Go dialog was built, opened, captured, moved, resized, replaced and closed. After an edit the new capture showed the new Korean text. A locked PC gave no picture and said why, and the same run could be captured after the unlock. With `v0.1.0-alpha.4` a WPF window was captured while the display was off, once as a new window and once again later. Both captures turned the display on and had no black border |
| App control · UI-04, part of AT-22 | With `v0.1.0-alpha.5` on both sides and a synthetic WPF form. A plain `--gui` run refused control, and `--control` alone refused a click. A name was entered, a box checked and Save invoked once. The window, the saved file and the log of the app agreed. With two Save buttons under one ID the request was rejected and nothing was clicked |
| Live sync · WS-07, part of AT-21 | With `v0.1.0-alpha.5` on both sides and a synthetic WPF app that reloads a file. A run without `--live` refused the sync. One single sync, then with `--watch` six saves two seconds apart, a new, a renamed and a deleted file all reached the same process in order. The captures showed the new text. The app stayed open after the watcher stopped |
| Agents · AT-18 | Claude Code 2.1.358 went from the build to the capture with the installed skill. Codex used the same CLI |
| Host · PKG-02, AT-03 | Updates in place from `a16202a` to the published `v0.1.0-alpha.5`, once through an older build, removal and a new installation. On `8042231`, the service started about 20 s after boot, the worker before the first unlock and only the tray icon after it |
| Korean output and icon · D-016 | `ping` and `cmd` errors were readable and `--raw` kept the CP949 bytes. Both icons had the colors of the mark |

The WPF sample was skipped, because the PC had no .NET 10 SDK.

### Two Macs and Windows App

On 2026-12-30 a second Mac (Apple M3, macOS 27.3.1) used an ad hoc CLI from
`c1fae9b` with the Host at `8042231`.

- Windows listed both Macs. The second one kept its access across a restart.
- `winrei desktop` first pointed to the App Store. After the installation of
  Windows App 11.4.6 the owner signed in to the right PC at the second attempt. The
  first one timed out.
- The PC locked after the session ended. `inspect` still said ready, a capture was
  refused, and a fresh one worked after the unlock.
- The owner then removed only this Mac on the PC. Its CLI returned `denied`, and the
  original Mac still passed `inspect`.

### LAN timings

On 2026-12-29 with builds of `e8f62f6`, an M3 Pro Mac and a Ryzen 7 5800X PC over
Wi-Fi. One first request, then ten warm ones, including the start of the CLI. See
the [targets](acceptance.md#performance-targets).

| Operation | First (ms) | Median (ms) | Max (ms) |
|---|---:|---:|---:|
| `inspect` with a command and a file round trip | 596 | 618 | 713 |
| Change a 1 KiB file and run a command | 719 | 639 | 708 |
| Simple command without its time on Windows | 321 | 422 | 441 |
| Receive a fresh window image | 915 | 896 | 980 |

All ten unchanged repeats sent no source files. Setup time and recovery from a
network loss are not measured.
