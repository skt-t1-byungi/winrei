# Windows Host · native evidence

[Current state](handoff.md#current-state) · [What the Mac saw](../../docs/first-pair.md#evidence-from-the-physical-pair) · [Setup](README.md)

## On the real PC

The [two-Mac check](../../docs/first-pair.md#second-mac-on-the-same-pc)
on 2026-12-30 used installed Host `8042231`. The owner signed in through
Windows App and saw the PC lock after disconnect. Removing the second Mac
in WinRei Host left the first Mac's access intact.

On 2026-12-22, Windows 11 Pro 26300 x64, signed in and unlocked. The Host came
from the trial branch, with enrollment on. These checks belong to parts of
PKG-02, PKG-05, CON-02, CON-03, CON-05 and RUN-05.

| Check | Result on Windows |
|---|---|
| Update in place from `a16202a` to `7be83a5` | Pass at the first try, exit 0. The installed file has the approved SHA-256 |
| Service after the update | Running, both ports listening, not paused, as before |
| Window and worker | New processes, opened without a further step |
| Leftovers | None in the program folder. The folder that only the service may read was not checked |
| Firewall rules and worker files | Same as before the update |
| Service registration | Equal to the one setup creates, compared before the update with the service running |
| Pairing after the update | One Mac listed before the update and after it |
| Removal from the Mac | The list became empty. The open window followed a few seconds later |
| New pairing | One request ended without a grant and stored nothing. The next one worked. The notice to confirm on the Mac appeared and went away |
| Mac name | The Mac's own name is in the list with the generated one under it |
| During the Mac's tests | Same service, worker and window processes throughout. No error or warning about WinRei in the Windows logs |

Two samples of `ping.exe` during the forced stops belonged to the worker, and
none was left at the end. No foreign `ping.exe` ran, so this doesn't show that
one would survive.

**Not tested here:** the way back after a failed update on a real
installation, a start with Windows, a second Mac, and a removal while a
command runs.

Two builds of `7be83a5` from separate clean checkouts on this PC and one on
the Mac were identical with CRLF files. With LF files the Mac saw a difference
only in the Go build ID.

On 2026-12-23 the same PC ran the setup EXE built from `aee471d`:

| Check | Result on Windows |
|---|---|
| Update in place from `0d08bf3` | Pass at the first try. Same service registration and firewall rules, window and worker reopened |
| Pairing across that update | Not tested. The list was empty afterwards, but the ledger had last changed four hours before the update |
| Service stop, then start | Pass. Process ID 0 right after `Stopped`, nothing left while stopped. The window opened again from Explorer |
| Removal | Pass. The window closed together with the service. Service, both rules, program folder and processes gone. Workspaces, other rules and the network label unchanged. Windows kept the profile folder of the service account |
| New installation from the same file | Pass. Same registration and rules as before, started paused with an empty list |

## Signing in to Remote Desktop

On 2026-12-31, uncommitted edits on the same PC through WinRei. A test Host
answered over SSH on a loopback port. The installed Host stayed as it was. The
checks belong to parts of UI-03 and AT-17.

| Check | Result on Windows |
|---|---|
| Tests of `host`, `platform/windows`, `contract` and `cmd/winrei-host` | Pass |
| Account of a PC with a Microsoft account | Pass. The address, without a prefix. The PC's own log shows an earlier Windows App sign-in with the same form |
| Settings showed another page, then the Mac's request came | Pass. Settings turned to the sign-in options, on the screen of the unlocked PC |
| User name in Windows App on a second Mac | Pass with a synthetic short name. The login window showed it |

**Not tested here:** a login window filled in with the address of a Microsoft
account, a PC with a local account or one of a domain or an organization, the
request on a locked PC, and the button in the installed apps. Only a table of
synthetic names tests which accounts are named.

## Opening the setup file

On 2026-12-29, uncommitted edits on the same PC through WinRei, never
elevated and nothing installed. They belong to parts of PKG-02 and AT-03.

| Check | Result on Windows |
|---|---|
| Tests of `cmd/winrei-host`, `hostui`, `setup`, `locale`, `service` and the busy check in `host` | Pass |
| Dialogs with synthetic data in Korean: port in use, previous version back, running command, Host not open, Host can't open, plan and removal | Shown by Windows as task dialogs with the named buttons, the last one preselected. Read at 100 % |
| Progress window with a replaced installer | Shown at 100 %. The close button is off. A close request from outside removes the window, and the process goes on |

**Not tested here:** everything in the next section, 150 %, English dialogs
and a screen reader.

### Check on a real installation

The owner approves each run. Use a build from a clean checkout and compare its
SHA-256 first. Note every error number.

1. **Update.** As the selected account with a readable idle workspace, double-click `WinRei-Setup.exe`. The
   approval by Windows comes to the front and is the only question. Choose
   No: nothing appears, and the Host still runs.
2. Repeat and choose Yes. The progress window says that it updates, can't be
   closed and ends by itself. WinRei Host opens. No other window appears.
   The paired Mac, the pause state and the service registration are as before.
3. Repeat step 2 with the same file. It ends the same way without a change.
4. **Running command.** On the Mac run `winrei run -- ping -n 120 127.0.0.1`,
   then open the setup file. After Windows approval, check that Setup
   asks before updating. Enter cancels. Verify the command and the original
   installation are intact. Have another administrator approve the prompt
   on a test installation. Setup must report uncertainty and ask again
   before updating. Decline and check the original job. Repeat from the
   selected account and choose Update. WinRei Host opens, but the Mac
   can't connect. After the command has ended, open WinRei Host again. The Mac
   connects and `winrei status` shows the result.
5. **Failure.** Run the setup file as administrator from the context menu. It
   refuses with error number 38-0 and changes nothing.
6. **Clean installation**, after `--machine-remove` with approval. Remove asks
   once and says when it is done. Let another program listen on port 49731 and
   open the setup file. The failure comes to the front, names the port, says
   that nothing was changed and shows 25-10048. No folder, service, rule or
   startup entry stays. End that program and repeat. WinRei Host opens paused
   and offers Connect a Mac.
7. **Command line.** `--machine-install` and `--machine-update` show the plan
   or both SHA-256 values after the approval, and Cancel changes nothing.
8. Repeat steps 2 and 5 at 150 % display scale. Text and icons are sharp.
9. **Sign-in.** Sign out and in. Only the tray icon appears.
10. **Lock.** Open the window, press Win+L and unlock. One icon is back within
    seconds, without the window. Repeat three times, once with an open code,
    which must be cancelled, and once paused. Also lock within five seconds of
    opening: no error appears.
11. **Quit.** Quit, lock and unlock. No icon appears. Then open the program
    twice. One icon exists and the window is in front.
12. **Icon.** A click opens the window or brings it forward, and another one
    hides it. A double click only opens it. The right-click menu says the same
    as the window.
13. Update with the icon running. No old `WinReiHost.exe` stays.

## Pairing with the code only

On 2026-12-24, commit `7fe6742` on the same PC, not installed. Local runs with
synthetic identities. They belong to parts of CON-02, CON-03, AT-04 and AT-05
and to the ten conditions of
[Grant without a click](../../docs/wire-v1.md#grant-without-a-click).

| Check | Result on Windows |
|---|---|
| Module check, `go vet`, `mygo vet`, setup build | Pass |
| [Native checks](#run-the-native-checks) with installer, desktop and self-build cases | Pass, 19 packages |
| The same packages as a race run | Pass, no race reported |
| `TestNativeSamples` | Console and Go dialog pass. WPF skipped without an SDK |
| 66 rules of this change broken on purpose | Each caught by a test |
| Window of the isolated preview | Minimize and close cancel an open code. Notice and code page read in both languages at 484 × 411 and 608 × 631 |
| Two AI security reviews | No way to a grant without the code, to two grants from one code or to a grant without a notice. One [known gap](README.md#known-gaps) of medium weight stays open: an operation of a Mac can hold up the window |

Skipped, because the Host is installed on this PC or a switch was left off:
`TestNativePlan`, `TestPinIDChanges`, `TestNativeProfiles`,
`TestInstalledRegistration` and one way back in `TestUpdateInterrupted`.

**Not tested here:** the real pair with a new Mac, an update of the installed
Host, a real lock of the PC with an open code, a second virtual desktop and
screen readers.

## Before the first pair

Local runs on the same PC with synthetic identities, temporary stores and
loopback connections. No row closes a paired acceptance check. The dated
reports, their screenshots of earlier interfaces and the measurements stay in
[the tree at `96cff9c`](https://github.com/skt-t1-byungi/winrei/tree/96cff9c/packaging/windows).

| IDs | Shown locally | Open before the first pair |
|---|---|---|
| CON-01–06 · AT-04–08 | Consent, refusal, expiry, five attempts, pinned identity, revocation on a reused channel, persisted pause. Record creation and withdrawal with injected registration | A changed identity and a second Mac on real devices |
| WS-01–06 · AT-09–12 | Byte round trip, same-size edits, conflict review, aliases, junctions, alternate streams, hard links. Forced exits during upload, copy, ownership, commit and fence | Real network cuts, slow or full disks, other filesystems, power loss |
| RUN-01–05 · AT-13–15 | Verified launch, exact streams and exits, lookup by original key, no replay, cancellation, surviving descendants, log rotation, no-retain, worker crash at every journal step | A real restart, session loss, long workloads. A fence stays when the end of the old process can't be proved |
| UI-01–03 · AT-16, 17, 20 | Launch, list, place, capture, replace and refuse a stale window over a pinned SSH connection. Go and WPF samples. The Host built its own candidate | Locked, secure and disconnected sessions, elevated and GPU-only windows, RDP handoff |
| PKG-02, 04, 05 · AT-03, 19 | Install, language, repair, conflicting startup entry, locked and modified files, selective removal in temporary folders and an isolated registry key | A clean standard profile, Windows Home, ARM64, signing |

The interface was exercised in both languages at 500 × 420 and at 100, 150 and
200% MyGo scale. Actions of the native right-click menu, physical mixed DPI,
input methods and screen readers remain unverified.

## Run the native checks

Use an unlocked Windows test session with a populated module cache. Run from
the repository root after [building](README.md#build). Give each run a fresh
evidence folder. Keep verbose logs outside Git and never point a test at
personal SSH paths. The desktop and self-build cases open only their own
sample windows.

```powershell
go mod verify
go vet -mod=readonly ./...
go -C tools/mygo tool mygo vet ../../internal/host/hostui
go -C tools/mygo tool mygo vet ../../internal/design
$env:WINREI_TEST_INSTALLER = $exe
$env:WINREI_TEST_EVIDENCE = (New-Item -ItemType Directory -Path "$out/evidence").FullName
$env:WINREI_TEST_DESKTOP = '1'
$env:WINREI_TEST_SELF = '1'
go test -mod=readonly -p 1 -count=1 -v ./internal/design ./internal/contract/... ./cmd/winrei-host ./internal/host/... ./internal/platform/windows/...
```

- For the race run use a separate shell without the variables above and an
  isolated LLVM-MinGW on PATH. Set `CC=clang`, `CGO_ENABLED=1` and
  `GORACE=atexit_sleep_ms=0`, then add `-race -shuffle=on`.
- `WINREI_TEST_INSTALLED=1` with `-run TestInstalledRegistration` compares the
  real service with the one setup creates. It only reads.
- On a PC without the Host, `WINREI_TEST_PROFILES=1` with
  `-run 'TestNativePlan|TestPinIDChanges'` covers two tests that fail or skip
  while it is installed.
- `go test -run '^$' -bench . -benchmem ./internal/host/tree` measures local
  staging and journal reads without a network.
- `cmd/winrei` and `internal/activity`, `client`, `macui` and `setup` are for
  the Mac. They fail on Windows with or without the Host changes, because of
  Unix permissions, locks, links and fonts.

### Native samples

`TestNativeSamples` builds, edits and captures the console, Go dialog and WPF
[sample projects](../../testdata/projects/README.md) through the local Host in
temporary workspaces. It pins four source hashes, so extract the sources with
LF endings. Use a new directory for each run.

```powershell
$qa = New-Item -ItemType Directory -Path (Join-Path $env:TEMP "winrei-$(New-Guid)")
git -c core.autocrlf=input -c core.eol=lf archive --format=zip --output="$qa/projects.zip" b6ca2f3f5a975dcbbc1ae8c6b514277e4e336954 testdata/projects
if ($LASTEXITCODE) { throw 'Could not archive reviewed sample sources' }
Expand-Archive -LiteralPath "$qa/projects.zip" -DestinationPath "$qa/src"
$env:WINREI_TEST_PROJECTS = "$qa/src/testdata/projects"
$env:WINREI_TEST_EVIDENCE = $qa.FullName
# Enable only with a .NET 10 desktop SDK on PATH and the matching runtime.
$env:WINREI_TEST_WPF = '1'
go test -mod=readonly -count=1 -v -run '^TestNativeSamples$' ./internal/host 2>&1 | Tee-Object -FilePath "$qa/results.txt"
if ($LASTEXITCODE) { throw "Inspect results in $qa" }
```

- For a private SDK, set `DOTNET_ROOT` and `DOTNET_ROOT_X64` to its directory
  and prepend it to PATH. Omit `WINREI_TEST_WPF` to skip WPF.
- `-run '^TestNativeSamples$/^console$'` runs the console alone, which also
  works without a desktop.
- Check that every intended subtest ran. Inspect both Go dialog images and all
  four WPF images for the right A or B marker, readable Korean text and only the
  selected window. WPF placement should be (80, 80) at 640 × 360 pixels.
