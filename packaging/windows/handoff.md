# Windows Host · handoff

[Shared state and next work](../../docs/first-pair.md) · [Setup commands](README.md#machine-setup-for-the-first-trial) · [Evidence](verification.md)

## Current state

| On the owner's PC | Value on 2026-12-23 |
|---|---|
| Installed Host | `aee471d` from `codex/lean-repo`, removed and installed again that day |
| SHA-256 of the setup EXE and of `C:\Program Files\WinRei\WinReiHost.exe` | `B9FED51476D606BFDDE2BDBFFD2229FED7700DA7B789709C96A538F40FCC5B0D` |
| Service | `WinReiHost`, manual start, no recovery actions |
| Ports | TCP 49731 for pairing, TCP 49732 for SSH |
| Paired | None since the new installation. It starts paused and has a new PC identity |
| Setup folder | `C:\github\winrei-local-qa\lean-aee471d\package`. Older ones are in `C:\github\winrei-trial-setup` |

Leave the installation, the pairing and the workspaces as they are. The owner
approves every install, update and removal and starts every pairing. Never ask
for a code or an address.

The installed Host still shows letters and asks for an approval. The version
that needs [only the code](README.md#a-new-mac) is not installed yet. A Mac with
the newer version shows no letters to compare, so update both sides together.

**After a restart with the older manual-start build**, run this as administrator and then open
`C:\Program Files\WinRei\WinReiHost.exe`. The Mac can connect only while that
program runs. Its window may be closed.

```powershell
Start-Service WinReiHost
```

**To update**, [build](README.md#build) from `main`, show the owner
both SHA-256 values and, after approval, run this from the new folder. The
pairing stays.

```powershell
.\WinRei-Setup.exe --machine-update
```

Start every change from `origin/main`. It pairs new Macs since
[D-006](../../docs/changes.md#subsequent-decisions).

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
7. A pause between the grant and the first sign-in leaves an unused grant on the
   PC until it lapses. A lapsed grant stays on disk, without effect, until the
   next change of the ledger.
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
14. Go 1.27.5, on both sides together.

The [known gaps](README.md#known-gaps) of the setup and the shared
[remaining checks](../../docs/first-pair.md#remaining-checks) continue this list.

### Things that cost time

- A window on another virtual desktop gives no text to UI Automation. Look
  there before suspecting the app.
- The [native checks](verification.md#run-the-native-checks) name what a race run
  needs and which packages belong to the Mac and fail on Windows.
