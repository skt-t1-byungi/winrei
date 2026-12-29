# Windows Host · handoff

[Shared state and next work](../../docs/first-pair.md) · [Setup commands](README.md#machine-setup-for-the-first-trial) · [Evidence](verification.md)

## Current state

| On the first PC | Observed on 2026-12-29 |
|---|---|
| Installed Host | `e8f62f6` from private main, updated from `aee471d` |
| SHA-256 of the setup EXE and installed image | `C222EF6C2E53544DD8C693B7414C165BE2D5ED389B468E3C053EF285300D56AD` |
| Service | Automatic start. The service and worker ran after reboot. The panel was absent when checked. |
| Ports | TCP 49731 for pairing, TCP 49732 for SSH |
| Paired | One signed Mac after online removal and new code-only pairing (D-008). |

Leave the installation, the pairing and the workspaces as they are. The owner
approves every install, update and removal and starts every pairing. Never ask
for a code or an address.

The owner saw an error just after Windows sign-in. Verify the panel and the
worker separately after the next approved update and restart. Check the
[paired Mac](../../docs/first-pair.md#code-only-pairing-and-window-capture)
with `winrei inspect`. If the error returns, record only the displayed step
and numeric code.

**To update**, [build](README.md#build) from `main`, show the owner
both SHA-256 values and, after approval, run this from the new folder. The
pairing stays.

```powershell
.\WinRei-Setup.exe --machine-update
```

Start every change from `origin/main`. Follow
[D-008](../../docs/changes.md#subsequent-decisions) for pairing.

### Open on Windows

1. Verify automatic service start and the selected account's worker and
   tray at sign-in on an approved installation. Check a paused restart too.
2. The way back after a failed update on a real installation.
3. Exercise the bounded wait for process ID 0 and the update lock on the
   real installer. Check an interrupted run after a reboot.
4. Signing, and a review of the service and setup code by a person.
5. `--pair-check` still names enrollment as unsupported and under review.
6. A helper that refuses a launch pipe of a second account. The check and its
   use are tested, but only with a replaced answer about the owner.
7. Verify first sign-in while paused, including access after resume and
   expired grant cleanup. The Host removes unused expired grants on read.
8. A notice about a new Mac needs the window. A lock ends it, and nothing opens
   it again after the unlock, although that Mac keeps its access. Decide this
   together with item 1. Whether it reaches you on another virtual desktop is
   not checked.
9. An older Host reads the ledger of a newer one, but drops dates and notices
   with its next change. Look at the list before going back to an older version.
10. Too many registered Macs would not fit into one message to the window, by
   estimate from about 70 with the longest names. Each needs a code from this PC.
11. An operation of a Mac holds the ledger until it ends, without a time limit.
   Pause and Disconnect wait for it, see the [known gaps](README.md#known-gaps).
   A fix has to decide what happens to the operation and to running commands.
12. Check revocation from a real Mac with the list visible. The window now
    polls each second while it shows Macs. A blocked read can still delay it.
13. Check the stable tray name with UI Automation after pausing and resuming.
    The current state is in the icon, flyout and right-click menu.

The [known gaps](README.md#known-gaps) of the setup and the shared
[remaining checks](../../docs/first-pair.md#remaining-checks) continue this list.

### Things that cost time

- A window on another virtual desktop gives no text to UI Automation. Look
  there before suspecting the app.
- The [native checks](verification.md#run-the-native-checks) name what a race run
  needs and which packages belong to the Mac and fail on Windows.
