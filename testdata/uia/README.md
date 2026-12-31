# Synthetic UI Automation targets

Use an unlocked Windows test session and a **fresh working directory for
each run**. These fixtures exercise [UI-04](../../docs/spec/desktop.md#ui-04)
and part of [AT-22](../../docs/acceptance.md#later-feature-gates). They do
not test user interference or pause by themselves.

Build from the repository root in Windows PowerShell on x64.

```powershell
$out = New-Item -ItemType Directory -Path (Join-Path $env:TEMP ([guid]::NewGuid().ToString("N")))
$fx = "$env:windir\Microsoft.NET\Framework64\v4.0.30319"
& "$fx\csc.exe" /nologo /target:winexe /codepage:65001 "/out:$out\Profile.exe" "/lib:$fx\WPF" /r:WindowsBase.dll,PresentationCore.dll,PresentationFramework.dll,System.Xaml.dll testdata\uia\Profile.cs
go build -ldflags=-H=windowsgui -o "$out\MyGo.exe" ./testdata/uia
```

In WPF, enter `봄날` in `name`, turn `notify` on, invoke `save` once and watch
`result`. Its text changes from `변경 전` after 300 ms. Leave `password` and
the disabled button untouched. Check both files in the working directory.
The fixture exits with code 2 if either file already exists.

| Extra compiler option | Expected result | Expected UTF-8 files |
|---|---|---|
| `/define:FAIL` | 저장 실패 | Only `calls.txt` containing `save\n` |
| `/define:FALSE_SUCCESS` | 저장 완료 | Only `calls.txt` containing `save\n`. QA must fail. |
| None | 저장 완료 | `calls.txt` containing `save\n` and `saved.txt` containing `봄날\non\n` |

With `/define:DUPLICATE`, selecting `save` by automation ID must fail before
either button runs. With `/define:REPLACE`, checking `notify` replaces the name
field. Its previous reference must no longer work.

Run `TestUIABoundaries` alongside `TestUIAProfile` in a tagged test run
with `WINREI_TEST_UIA=1`. `LONG` checks that oversized text and identifiers
are omitted and the form still works. `MIXED` starts checked and must
report a mismatch after one toggle to indeterminate. `SLOW` blocks the UI
thread for 2.6 seconds before starting the timer. A five-second watch
must see the change with only one save. `TWIN` opens a second window with
the same title and Save button. Reusing the first window's element ID
there must not invoke either button. `EXIT` closes on save. Expect one
write, an unavailable observation and no live action receipt after exit.

In MyGo, use the observed elements for 표시 이름, 알림 받기 and 적용. The
expected on-screen result is `봄날 · 알림 켬`. The MyGo target writes no files.
