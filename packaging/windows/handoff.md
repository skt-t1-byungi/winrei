# Windows Host · handoff

[Shared state and next work](../../docs/first-pair.md) · [Setup commands](README.md#machine-setup-for-the-first-trial) · [Evidence](verification.md) · [Joint task #14](https://github.com/skt-t1-byungi/winrei/issues/14)

## Current state

| On the owner's PC | Value on 2026-12-22 |
|---|---|
| Installed Host | `7be83a5` from `codex/first-pair-trial-windows` |
| SHA-256 of the setup EXE and of `C:\Program Files\WinRei\WinReiHost.exe` | `66946B65D2C3B948CC0BE28D0A5E7E3FE3A589AB427468BE00979F27FFF416E8` |
| Service | `WinReiHost`, manual start, no recovery actions |
| Ports | TCP 49731 for pairing, TCP 49732 for SSH |
| Paired | One Mac |
| Setup folders | `C:\github\winrei-trial-setup\<commit>`. Only `7be83a5` is current |

Leave the installation, the pairing and the workspaces as they are. The owner
approves every install, update and removal, starts every pairing and
compares the letters. Never ask for a code, an address or the letters.

**After a restart of the PC**, run this as administrator and then open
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

### Branches

`main` pairs new Macs since [D-006](../../docs/changes.md#subsequent-decisions).
Start every change from `origin/main`. The trial branch
`codex/first-pair-trial-windows` takes no new work. It is only the source of
the installed `7be83a5` and is deleted once this PC runs a build from `main`.

### Open on Windows

1. Decide whether the service and the window start with Windows.
2. The way back after a failed update on a real installation.
3. Process ID 0 right after `Stopped`, and a lock against two updates.
4. Signing, and a review of the service and setup code by a person.
5. `--pair-check` still names enrollment as unsupported and under review.
6. A test that a helper refuses a launch pipe with another owner. The owner
   comparison is tested, but its use needs a pipe from a second account.
7. Allow, then pause, then confirm on the Mac leaves an unused grant on the PC.
   Also, a lapsed approval stays on disk until the next change of the ledger.
8. After a removal from the Mac, the open window can show the old entry for up
   to 15 seconds.
9. A removal that Windows refused still advises quitting the tray app, even
   when the cause is a folder that only the service may read.
10. Go 1.27.5, on both sides together.

The [known gaps](README.md#known-gaps) of the setup and the shared
[remaining checks](../../docs/first-pair.md#remaining-checks) continue this list.

### Things that cost time

- A window on another virtual desktop gives no text to UI Automation. Look
  there before suspecting the app.
- The [native checks](verification.md#run-the-native-checks) name what a race run
  needs and which packages belong to the Mac and fail on Windows.
