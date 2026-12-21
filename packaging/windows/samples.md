# Native sample checks

Run from the Windows checkout in a fresh PowerShell session on an unlocked
test desktop with Go and Git. These tests call the local Host directly with
synthetic approval in temporary workspaces. They start and close their own
sample windows. The console subtest also works without a desktop.

Use a local copy of the reviewed Mac sample commit. The archive needs LF
endings for the four pinned source hashes. Keep the extracted files, verbose
log and screenshots in a private directory outside the repository.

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
$qa.FullName
```

For a private portable SDK, set `DOTNET_ROOT` and `DOTNET_ROOT_X64` to its
directory and prepend it to PATH in that session. Omit `WINREI_TEST_WPF`
to skip WPF. Use `-run '^TestNativeSamples$/^console$'` for console only.

Check that every intended subtest ran. Compare the A and B run and input
IDs. The harness checks source bytes after both builds, raw streams and
exits 0 and 7, graceful GUI exits, stale capture refusal and PNG dimensions.
Inspect both Go dialog images and all four WPF images for the correct
A or B marker, readable Korean text and only the selected window. WPF
placement should be (80, 80) at 640 × 360 pixels. Keep earlier results and
use a new directory for each run.

This covers Windows portions of [AT-04, AT-09, AT-11, AT-13, AT-15, AT-16,
AT-17 and AT-20](../../docs/acceptance.md). Paired CLI operation, actual lock
and disconnect, RDP handoff and installation require separate evidence.
