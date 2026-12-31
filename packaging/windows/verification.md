# Checks on Windows

[Current state and open checks](../../docs/first-pair.md) · [Setup](README.md)

## Evidence

On the owner's Windows 11 Pro x64 PC (build 26300), with synthetic data. What the
paired Mac saw is in the [first pair](../../docs/first-pair.md#evidence). The dated
reports are in the [full version at `67812db`](https://github.com/skt-t1-byungi/winrei/blob/67812db/packaging/windows/verification.md).

| Area | Result on Windows |
|---|---|
| Update in place · PKG-02 | Pass. The installed file had the approved SHA-256. Service registration, firewall rules, workspaces and the paired Mac stayed, and nothing was left in the program folder |
| Removal and new installation · PKG-02 | Pass. Service, rules, program folder and processes were gone. Workspaces and other rules stayed. Windows kept the empty profile folder of the service account |
| Dialogs and progress window of setup · AT-03 | Shown at 100% in Korean with synthetic data. With a replaced installer, a close request removed the window and the process went on |
| Pairing with the code only · CON-02, CON-03, AT-04, AT-05 | Pass at `7fe6742` with the ten conditions of [Grant without a click](../../docs/wire-v1.md#grant-without-a-click). Two AI reviews found no way to a grant without the code or without a notice. Each of 66 rules broken on purpose was caught by a test |
| Remote Desktop sign-in · UI-03, AT-17 | The right account for a Microsoft account, and the sign-in options opened on the screen of the unlocked PC. Local, domain and organization accounts have only been tested as made-up names |
| Many files and late starts · CON-05 | While 3,000 files of 1 KiB were being applied, an isolated ledger answered Pause and revocation in about 3 ms, one sample each, and nothing was committed. The installed service has not been timed |
| Text size · AT-03 | In rendered images with an injected preference, text and controls grew at 150%. A small window limits the increase. No system setting was changed |
| Native suite | Pass at `56a34c8`, 399 tests in 17 packages, 13 skipped |

The local runs before the first pair, with their screenshots and measurements, are
in [the tree at `96cff9c`](https://github.com/skt-t1-byungi/winrei/tree/96cff9c/packaging/windows).

## Check on a real installation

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
6. **Installed apps (AT-19).** On a disposable PC with pre-existing SSH
   settings, check there is one WinRei Host entry with the installed version
   after install, upgrade and same-version repair. Delete the download.
   With the tray running, choose **Settings → Apps → Installed apps → WinRei
   Host → … → Uninstall**. Cancel at Windows approval and again at the Host
   dialog. Check the service, grants and listing are intact. Confirm removal
   is deferred for a running command. After it finishes, approve removal.
   Check the listing, service, startup value, two rules and grants are gone.
   Compare the project copies and SSH settings. Reinstall before restarting,
   then check that the new Host survives the restart and the old file is
   gone. Also check recovery with a current setup file and `--machine-remove`.
   For a clean installation, let another program listen on port 49731 and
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

## Run the native checks

Use an unlocked Windows test session with a populated module cache. Run from
the repository root after [building](README.md#build). Give each run a fresh
evidence folder. Keep verbose logs outside Git and never point a test at
personal SSH paths. The desktop and self-build cases open only their own
sample windows. `WINREI_TEST_DESKTOP` also turns the display off and on again.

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
  selected window without a black border. WPF placement should be (80, 80) at
  640 × 360 pixels, and its images 624 × 352 at 100% display scale.
