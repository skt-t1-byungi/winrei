# Windows Host · private preview

[Continue here](handoff.md#current-state) · [Evidence](verification.md) · [Quick start in five languages](guide.txt) · [View QA](../../internal/host/hostui/README.md) · [First physical connection](../../docs/first-pair.md)

Double-click `WinRei-Setup.exe` as a normal user for
[machine setup](#machine-setup-for-the-first-trial). It installs on a new PC
and updates when it finds both the service and the installation folder. The
approval by Windows is normally the only question. A small window shows the progress,
then it closes and WinRei Host opens. Setup leaves OpenSSH, personal
credentials and RDP policy untouched.

Other windows appear only for a [failure](#failures-and-error-numbers), a
busy or uncertain update, or a Host that did not open.
The [command line](#machine-setup-for-the-first-trial) shows every detail and
asks before it changes anything.

Connecting a new Mac is on for [private use only](../../docs/wire-v1.md#review-status).
A person must review it before any public release. The code from the Host
window is the [only confirmation](#a-new-mac) that a new Mac needs.

## Build

Use a clean Windows x64 checkout with Go 1.27.5 and Git. Choose a fresh
private output directory outside the checkout.

```powershell
$out = Join-Path $env:TEMP ([guid]::NewGuid().ToString("N"))
./packaging/windows/build.ps1 $out
$exe = Join-Path $out 'WinRei-Setup.exe'
Get-FileHash -LiteralPath $exe -Algorithm SHA256
Get-AuthenticodeSignature -LiteralPath $exe | Select-Object Status, SignerCertificate
& $exe --inspect | Out-String
& $exe --self-check | Out-String
& $exe --pair-check | Out-String
```

The read-only `--pair-check` reports local prerequisites. It never reports
`Ready` and still names enrollment as unsupported and under review. Use only
its other entries. A successful probe alone grants no access. See the
[next work](../../docs/first-pair.md#next-work).

The build runs a fixed local self-check against the packaged binary before
writing checksums. It uses a temporary policy, the two-file proposal from
Mac #9 and a child running only `--help`. It checks the v1 workspace lease,
verified readback, duplicate refusal, retirement, pause and revocation.
It makes no network connection.
`--inspect` reports the local session, service and account category with
suggested next checks. It neither starts a service nor authorizes access.

Keep the EXE with `NOTICES.txt`, `BUILD.txt`, `README.txt` and `SHA256SUMS`.
The checksum detects changes but cannot authenticate a publisher. The private
preview build checks the EXE before running it and records
`Authenticode=NotSigned` in `BUILD.txt`. A different result stops packaging.
Verify the EXE again before distribution and review the notices in
[#84](https://github.com/skt-t1-byungi/winrei/issues/84).
**Unsigned**. Windows may warn or block execution. Follow device policy.

After changing `cmd/winrei-host/app.manifest` or the shared
`internal/design/assets/mark-color.svg`, run `go -C tools/mygo run ./winres`
from the repository root. Commit the regenerated `rsrc_windows_amd64.syso`.
This keeps plain Go builds branded. The release workflow sets `WINREI_VERSION`
to stamp the alpha version on the unsigned installer before verification.
The installed Host uses the same file.

## Per-user setup

The settings-only preview cannot connect to a Mac. To use it separately,
run `.\WinRei-Setup.exe --preview`. Install registers the current user's
sign-in entry. Select Done to leave the app in the tray. For diagnostics
before setup, use `--inspect`.
The installed path is `%LOCALAPPDATA%\WinRei\WinRei-Host.exe`. Click the
tray icon to open or hide the window. Right-click for pause, resume and quit.

When the original receipt and binary match, Repair can restore a missing
sign-in entry. The same external build can restore a missing app file.
The external installer's `--install` option starts the tray and can restore
a missing executable or registration from the same build. Use PowerShell
`Start-Process -Wait -PassThru` to check the GUI installer's exit code.
A changed binary, conflicting sign-in entry or damaged receipt can block
setup. Preserve affected files and inspect ownership before proceeding.

Quit the Host before running the **external** installer with `--uninstall`.
Removal checks the binary digest and exact registration, removes only
owned entries and pauses retained policy. State, receipts, logs, workspaces
and unrelated files remain for review. A newer build requires deliberate
removal of the old build. No automatic rollback or migration is claimed.

## Machine setup for the first trial

Follows [wire v1](../../docs/wire-v1.md). Separate from the
per-user preview above. Use a setup EXE for these commands, never the
installed program.

| Command | Effect |
|---|---|
| `.\WinRei-Setup.exe --machine-plan \| Out-String` | Prints the exact plan. Needs no elevation and changes nothing. |
| `.\WinRei-Setup.exe --machine-install` | Asks Windows for elevation, shows the same plan and asks once, then installs, starts the service paused and opens the Host. |
| `.\WinRei-Setup.exe --machine-update` | Asks for elevation, shows the installed and the new SHA-256 and asks once, then replaces the program, restarts the service and opens the Host. Run it from the new setup file. |
| `.\WinRei-Setup.exe --machine-remove` | Asks for elevation, shows what goes and asks once, then removes the rules, the service and known files. |

The process that a person starts has no administrator rights. It shows the
progress and every result in the language of that person. The elevated process
opens a window only for the question of the command line. It checks the plan
or the receipts again on every path, and its exit code is all that it reports.
Closing the progress window can't stop it.

Setup adds `C:\Program Files\WinRei`, the automatic service `WinReiHost`
and the firewall rules `WinReiHost-Enrollment` (TCP 49731) and
`WinReiHost-SSH` (TCP 49732). Each rule names the service, program, adapter,
current profile and local subnet. Setup never changes a network label, a
default policy or an existing rule. It stops if inbound connections are
blocked, policy ignores local rules, a port is in use or the names exist.

- The account is the one signed in to the session, never the one approving
  elevation. The network is the exact one in use. Choosing again means
  removing and installing again, which also ends every Mac grant.
- After provisioning, the service starts with Windows. A machine-wide
  `WinReiHost` value in the Windows Run key launches a short account check
  at sign-in. Only the selected interactive user can start the worker and
  tray app. They use the same service checks as opening the Host by hand.
  The sign-in launcher waits up to 45 seconds for the service. Windows can
  run the entry before the first unlock. The worker starts immediately once
  admitted. The launcher waits for the interactive desktop before requesting
  the tray, while the same worker and service remain alive. This wait does
  not consume the tray launch deadline or grant access. A paused Host stays
  paused. Only the tray icon appears. Closing the window leaves the worker
  available.
- The launcher stays until the user quits, because only it may
  [bring the tray icon back](#who-can-open-the-window-with-the-code). It ends
  when another start takes over, and after an update or a removal.
- Setup records the account in `Machine\sign-in.dat` before writing the Run
  value. Removal checks the receipt, value type and complete command before
  deleting it. Setup preserves conflicting entries, even an identical entry
  without a receipt. A disabled startup app or a Windows policy can prevent
  launch. Setup leaves those Windows settings alone.
- A failed step undoes the earlier ones: firewall first, then service, then
  files. A service changed by someone else is preserved and reported.
- An update checks the service registration before stopping it. Older
  installations use manual start. An update also switches them to automatic
  start and adding the sign-in entry after the new service starts successfully.
  If startup registration fails, the new version stays installed. Correct
  the reported problem and run the same update to complete registration.
- Updates take an exclusive lock before they compare or show the two digests.
  A second update exits without stopping the service. When Windows reports a stop,
  setup allows up to two seconds for the service process ID to clear.
- An update replaces the program and the receipt with its digest.
  Approved Macs, the pause state, the PC identity, firewall rules and
  workspaces stay. A command that is still running continues and its result
  is recorded, but Macs can't connect until it ends and `WinReiHost.exe` is
  opened again. After elevation, Setup asks before updating if it sees a
  busy workspace or cannot check the selected account, for instance when
  another administrator approved the prompt. If the new version doesn't
  start, the previous one is put back.
  After a power loss, or if the way back fails too, run the same command
  again. It continues from what is on disk. With the installed version it
  can start a stopped service and finish startup registration.
- An already-current, running installation with complete startup settings
  is a successful result. Setup reports failure if it restored the previous
  version or could not finish startup registration, even when reopening the
  Host succeeds.
- Windows may keep the service account's empty profile folder. Workspaces
  under the signed-in user's profile stay.

Quit WinRei Host from its tray icon before removal, because Windows keeps
the file of a running program. After any failure, fix the cause and run
`--machine-remove` again. The receipt goes last, so a second run can finish.

### Failures and error numbers

A failure says what to do, what is left on the PC and an error number, such as
`Error number 25-10048`. The first part is the step, the second the Windows
error code, or 0 if Windows gave none. Codes above 65535 are cut to their last
16 bits. The English detail is only on the error output of the command line.

Steps 1 to 9 are in the service. Steps 10 to 16 are in the program that the
user opens, which shows them if the worker or the window ends within 5
seconds. Steps from 20 are in setup.

| Step | Part | Step | Part | Step | Part |
|---|---|---|---|---|---|
| 1 | stored selection | 7 | local pipe | 13 | sign-in |
| 2 | receipt | 8 | network lookup | 14 | private pipe |
| 3 | ledger | 9 | discovery withdrawal | 15 | worker folder |
| 4 | key protection (DPAPI) | 10 | service connection | 16 | window |
| 5 | account binding | 11 | helper start | | |
| 6 | process access | 12 | service handle | | |

| Step | Setup | Step | Setup |
|---|---|---|---|
| 20 | administrator approval | 30 | another update in progress |
| 21 | the elevated process ended without a result | 31 | not installed |
| 22 | account and setup file | 32 | records or installed items that don't match |
| 23 | network in use | 33 | program files |
| 24 | already installed | 34 | deleting files |
| 25 | ports 49731 and 49732 | 35 | service registration, start or stop |
| 26 | firewall blocks all incoming connections | 36 | account, network or setup file changed meanwhile |
| 27 | policy ignores local firewall rules | 37 | per-user preview installed |
| 28 | firewall rules | 38 | setup file opened as administrator |
| 29 | startup entry `WinReiHost` | | |

The exit code of `--machine-*` is `result × 16777216 + step × 65536 + Windows
code`. Results are 0 unchanged or undone, 1 previous version back, 2 updated
without automatic startup, 3 installed but not running, 4 unfinished, 5 items
left for review and 6 unknown. 1223 means that a person declined.

On a normal start, step 3 can also mean that DPAPI could not read the ledger.

### A new Mac

Choose **Connect a Mac** in the Host window. Without any registered Mac this
also resumes a paused Host. It opens one six-digit connection code for two
minutes and shows next to it what a Mac with this code can do. Whoever enters
it gets that access, without another question here.

- Hiding, minimizing or closing the window cancels the code. So do Cancel, a
  pause, a locked screen, another virtual desktop and the end of the window.
- One code lets in at most one Mac. If the Host can't store the grant, it
  doesn't try again. Start again for a new code.
- The window then names the Mac, with the name that the Mac showed before you
  entered the code. It comes back if it was hidden and keeps the notice until
  you choose **Close**, also after a restart. Choose **Disconnect** for a Mac you
  don't know. Programs that it already started may keep running.
- A Mac is connected after its first sign-in with its own key. Without one, the
  access lapses two minutes after the code was opened.
- With 16 unseen notices the Host opens no further code.

A Mac that connects again gets a second entry. The list shows when each one was
added, newest first. Remove the older one.

### Who can open the window with the code

The service opens it only for the installed program, in the approved user's
session, outside every job object. Windows can put a double-clicked program
in a job of its own, so the program leaves that job once and checks again.

Commands from a Mac run in a job that refuses this, so they can't open the
window directly. That is the only thing the check stops. It is not a boundary
against code of the same account: a command can ask Explorer to open the
installed program. A code still takes an action in the window.

Locking the PC, switching users, an approval by Windows or a restart of the
service ends the window and its tray icon and cancels an open code. The icon
comes back as soon as the desktop is available again, without the window.
After three failed attempts in a row the launcher gives up. Open
`WinReiHost.exe` again then. While the PC is locked, registered Macs can still
connect. If a new one got in just before, its notice opens the window after the
unlock.

If Windows doesn't confirm that a discovery record was added or removed,
the Host stops announcing until the next service start and keeps serving.
Enter the address on the Mac instead. If the approved network then goes
away, the service ends with step 9, because the record could show up on
another network. Start it again as after a restart.

### Manual cleanup

If setup stopped partway through or reported an item it could not verify,
leave the files in place while checking ownership. Removing the installation
directory first can strand a startup entry without its receipt and block a
later install. An administrator should check the following locally. Keep
account identifiers, registry data and ledger contents private.

1. Check the installation path, service account, executable and firewall
   rules against the approved plan. Check for unexpected files and reparse
   points before opening any path. Stop if a path is redirected, access is
   denied or another program may own an item. A service or rule name alone
   does not establish ownership.
2. Before removing **any** receipt, check the `WinReiHost` value in the
   64-bit machine key `HKLM\Software\Microsoft\Windows\CurrentVersion\Run`.
   Leave the per-user preview and every other value alone.
   - If the value is absent, there is no startup value to remove. An
     interrupted install can still have a receipt. Preserve it for setup.
   - If present, require the protected `Machine\sign-in.dat` under the
     verified installation directory. Its complete contents must be the
     canonical SID of the account in `Machine\selection.dat`. The registry
     value must be `REG_SZ` and match `"<installed path>\WinReiHost.exe" --sign-in <SID>`
     exactly, including the quotes and one terminating NUL. Extra arguments,
     trailing bytes or a different type count as a mismatch.
   - If the receipt is missing, damaged or inconsistent, or ownership is
     uncertain, **stop**. Preserve the value, the service, the directory and
     all remaining records for review. Do not remove the directory to force
     another installation.
3. With the owner's approval, quit the tray app and use the external setup
   file with `--machine-remove`. Use a build that understands the sign-in
   receipt. It checks the registration again, removes matching items and
   keeps the installation receipt until the end. This ends every Mac grant.
   If a service or rule has changed, resolve its ownership first and retry
   only after the cause has been addressed.
4. If setup cannot finish, an administrator may remove **only** items whose
   ownership was established above and is still verified at removal time.
   For a matching startup value, remove only that value and confirm it is
   absent before removing its receipt. Keep the account selection and
   installation receipt until the service, rules, login entry and owned
   files are gone. Never delete the Run key, take ownership of an unknown
   directory or recursively remove the program folder. Leave unfamiliar
   files, workspaces, SSH settings and Windows profiles in place.

### Known gaps

- The service keeps the default privileges of a virtual account, including
  impersonation. `RequiredPrivileges` is not set, because its exact stored
  form is unproven and a mismatch would strand a first install.
- Seen on one real PC: install, removal, one update in place, service start,
  DPAPI, process access, network lookup, both listeners, the firewall rules,
  the worker and the window. See the [evidence](verification.md#on-the-real-pc).
- The way back after a failed update has run only with real files in a
  temporary folder and a replaced service manager.
- On the first PC the panel failed during locked sign-in on `f30f5a5`.
  [First unlock on `8042231`](../../docs/first-pair.md#sign-in-after-the-update)
  brought the tray icon back without opening a window. Sign-in with a
  different account still needs a check.
- The code is not hidden from screen capture. A program that runs as the same
  account, or somebody who watches a shared screen, can read it while it is
  open.
- The notice is no boundary against code of the same account either. A Mac that
  got in can start a program that chooses Close in the window, and then remove
  itself, so that neither the notice nor the list shows it any more. Such a
  program can also end the window.
- A workspace commit verifies pinned files outside the service ledger
  and rechecks access for at most 32 changes at once. A pause or revocation
  between batches stops the next batch and triggers journal recovery.
  A blocked system call or a suspended worker can still delay the window.
  [#80](https://github.com/skt-t1-byungi/winrei/issues/80) tracks a timed
  check on the installed Host.
- Just before resuming a suspended child, the worker confirms access with
  the service. A lost Mac connection before confirmation blocks the start.
  After confirmation, Pause waits for the worker's decision. Already running
  jobs continue. See [#81](https://github.com/skt-t1-byungi/winrei/issues/81)
  for the installed service check.
- The Host follows the Windows text size within the space available.
  A small window can limit the increase so that the connection code and
  permissions stay visible together. Check display and text scale separately
  on a real desktop in [#83](https://github.com/skt-t1-byungi/winrei/issues/83).
- Setup checks for work under the update lock. A new command can still
  start after the check. See [#82](https://github.com/skt-t1-byungi/winrei/issues/82)
  for the remaining multi-account check.
- The EXE is unsigned, so Windows shows an unknown publisher.
- The service code had reviews by AI only.

## Local execution boundary

The harness accepts a principal and selected manifest. It reuses the
repository input calculation and foreground examples. The v1 adapter tests
use ephemeral SSH keys, approved synthetic identities and an isolated Windows worker.
A real Mac uses the [machine setup](#machine-setup-for-the-first-trial).
Approved programs run with the signed-in user's permissions. Workspaces are not a sandbox.

- Policy, accepted manifests, receipts and logs use per-user DPAPI. New
  operations check pause and revocation. The local enrollment controller
  allows five attempts in two minutes around an injected exchange.
- Reuse requires matching hashes and lengths. Windows edits need review
  before replacement. Artifact reads are limited to 64 MiB.
- Look up uncertain requests by original key. A direct process exit can
  coexist with a surviving descendant holding the workspace lease. Explicit
  force approval is required to stop the remaining owned family. A worker
  crash or blocked receipt write leaves a fence, because descendants may
  still run. The next command clears it once Windows has provably restarted:
  a later boot number, and either a lower uptime or a boot that began after
  the fence was written. Enrollment, receipt, input and run ID must match.
  The original outcome and replay refusal stay. Inconclusive cases remain
  blocked. Never resubmit automatically.
- Each stream returns up to 64 KiB. Retention keeps eight log pairs per
  workspace, up to 4 MiB per stream. Truncation and read failure are
  distinct. No-retain saves the outcome without raw output.
- Window evidence requires an eligible unlocked desktop and a live managed
  process. The renderer can time out. No whole-display fallback is used.
