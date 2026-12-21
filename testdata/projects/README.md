# Disposable project checks

Run from the WinRei repository root. Each directory represents one independent
customer project. Project tools belong on the test PC. WinRei uses its common
CLI for all three.

## Mac preflight

```sh
go test -mod=readonly -count=1 -v ./testdata/projects
```

Go skips `testdata` during `./...` discovery. This explicit check builds the
Mac CLI and runs `preview` on fresh copies in Unicode directories with spaces.
It checks source hashes, an equal-length edit with original mtime restored and
a repeat. It runs the console locally with exits 0 and 7, checks Windows x64
PE headers for both Go samples and parses the WPF project XML. Native Windows
build, execution and window checks remain separate.

## Real pair only

Wait for reviewed transport and Host support. Put the candidate `winrei` on
PATH and set `pc` to the approved test PC's exact device ID. Use a disposable
Windows 11 x64 profile with Go and the .NET 10 desktop SDK. Keep receipts
and output private. Record both heads, shared revision, target, session,
input, request, run and evidence per [acceptance](../../docs/acceptance.md).
Stop on any unexpected result. If submission is uncertain, use `status` with
the original target, project root and request ID before further action.

### Console · parts of AT-04, AT-09, AT-11 and AT-13

```sh
testdata/projects/check-pair.sh --target "${pc:?set the paired test device ID}"
```

This submits real builds and commands. Keep the printed directory for review.
The workspace source is its `작업 공간` subdirectory. The script checks a
byte-for-byte round trip, edits and rebuilds, checks arguments including an
empty string and embedded quotes, then checks exit 7 and both raw streams.
Inspect the two build receipts for the selected device, same workspace and
distinct verified inputs. A failed or missing receipt needs investigation.

### Dialog and resizable window · parts of AT-16, AT-17 and AT-20

Use a fresh copy for each app. Execute one command at a time and check its
receipt before continuing. For the Go dialog use these commands.

```sh
out=$(mktemp -d)
mkdir "$out/src"
cp testdata/projects/dialog/main_windows.go "$out/src/"
sample() {
    op=$1
    shift
    winrei "$op" --project "${out:?}/src" --target "${pc:?}" "$@"
}
sample run --json -- go build -ldflags=-H=windowsgui -o dialog.exe main_windows.go
sample run --gui --json -- '.\dialog.exe'
```

For WPF keep the same shell function and use a new directory.

```sh
out=$(mktemp -d)
mkdir "$out/src"
cp testdata/projects/wpf/Program.cs testdata/projects/wpf/WindowSample.csproj "$out/src/"
sample run --json -- dotnet build WindowSample.csproj -o out
sample run --gui --json -- '.\out\WindowSample.exe'
```

After **each** launch, set `run` from that launch's receipt. List its windows,
identify the title (`Go dialog` or `WPF sample`) and set `window` to its ID.
Use a fresh local output path for every capture.

```sh
sample windows "${run:?}"
sample screenshot --window "${window:?}" --out "$out/window.png" "$run"
# WPF only
sample place --window "$window" --x 80 --y 80 --width 640 --height 360 "$run"
sample windows "$run"
sample screenshot --window "$window" --out "$out/resized.png" "$run"
```

Verify the selected window alone shows `dialog-A` or `wpf-A` and the Korean
text. Check updated bounds for WPF. Lock the PC and request a fresh capture.
Expect an explicit block with no image. Unlock and repeat the visual check.
Close the owned instance, confirm exit, change its source marker to `-B`
in the disposable copy, then rebuild, relaunch and verify the new marker
with fresh IDs and output names. Keep every original result.
