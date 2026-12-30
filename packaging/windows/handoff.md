# Windows Host · handoff

[Shared state and next work](../../docs/first-pair.md) · [Setup commands](README.md#machine-setup-for-the-first-trial) · [Evidence](verification.md)

## Current state

| On the first PC | Observed on 2026-12-30 |
|---|---|
| Installed Host | `8042231` from private main, updated from `99eceba` |
| SHA-256 of the setup EXE and installed image | `F6DA42298CE3AF0335EADFC1F5441DFC1F5E2797C7FB88184A1CFF942F9BE9EC` |
| Service | Automatic start verified on two restarts. |
| Ports | TCP 49731 for the connection code, TCP 49732 for SSH |
| Paired | Only the original signed Mac remains. The owner [removed the second Mac](../../docs/first-pair.md#second-mac-on-the-same-pc) in Windows. The original still passed `inspect`. |

Leave the installation, the pairing and the workspaces as they are. The owner
approves every install, update and removal and starts every pairing. Never ask
for a code or an address.

On `f30f5a5` the owner saw `step 13 (sign-in), Windows code 0`. The session
locked about 20 seconds after boot. The sign-in entry ran at 50 seconds and
the worker started at 51 seconds. Unlock came at 117 seconds. The same
Winlogon event types matched a separate observed lock and unlock on this PC.
The panel checked for an available desktop while the session was locked.
Code 0 here means the failed check supplied no Windows error number.

On `8042231` the worker started while locked. At first unlock only
the tray icon appeared. A separate restart preserved pause. See
[the two restarts](../../docs/first-pair.md#sign-in-after-the-update)
and [#19](https://github.com/skt-t1-byungi/winrei/issues/19).
If the error returns, record only the displayed step and numeric code.

**To update**, [build](README.md#build) from `main`, show the owner
both SHA-256 values and, after approval, double-click `WinRei-Setup.exe` in the
new folder. The paired Mac stays. To see both values again in the installer
before it changes anything, run this instead.

```powershell
.\WinRei-Setup.exe --machine-update
```

The update to `99eceba` was the first with the
[new setup](verification.md#check-on-a-real-installation). A failure shows an
[error number](README.md#failures-and-error-numbers).

Start every change from `origin/main`. Follow
[D-008](../../docs/changes.md#subsequent-decisions) for pairing.

### Open on Windows

1. Verify sign-in with a different Windows account. Check that it cannot
   start the selected account's worker or tray, including while paused.
2. The way back after a failed update on a real installation.
3. Exercise the bounded wait for process ID 0 and the update lock on the
   real installer. Check removal with protected files and unrelated startup
   entries.
4. Signing, and a review of the service and setup code by a person.
5. `--pair-check` still names enrollment as unsupported and under review.
6. A helper that refuses a launch pipe of a second account. The check and its
   use are tested, but only with a replaced answer about the owner.
7. Pause before a newly paired Mac first signs in with its own key. Verify
   access after resume and cleanup of expired grants on read.
8. The rest of the [checks](verification.md#check-on-a-real-installation) on
   the installed Host. The update, a click on the icon, its menu and two plain
   locks passed.
   Whether a notice reaches you on another virtual desktop is not checked.
9. An older Host reads the ledger of a newer one, but drops dates and notices
   with its next change. Look at the list before going back to an older version.
10. Too many registered Macs would not fit into one message to the window, by
   estimate from about 70 with the longest names. Each needs a code from this PC.
11. On a test installation, run a large transfer and use Pause or Disconnect
   while the Host applies files. Time both and check recovery before reuse.
   See [#80](https://github.com/skt-t1-byungi/winrei/issues/80) and the
   [known gaps](README.md#known-gaps).
12. Initiate revocation **from the Mac** with the Windows list visible.
    The two-Mac check started the removal in Windows. The window now
    polls each second while it shows Macs. A blocked read can still delay it.
13. Check the tray name with UI Automation while access is paused. Before
    pause and after resume it was `WinRei Host` in the expanded hidden icons.

The [known gaps](README.md#known-gaps) of the setup and the shared
[remaining checks](../../docs/first-pair.md#remaining-checks) continue this list.

### Things that cost time

- A window on another virtual desktop gives no text to UI Automation. Look
  there before suspecting the app.
- The [native checks](verification.md#run-the-native-checks) name what a race run
  needs and which packages belong to the Mac and fail on Windows.
