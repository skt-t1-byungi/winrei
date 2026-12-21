# Windows Host · interface review

## Current setup · PKG-02, PKG-04, PKG-05

Captured on Windows 11 Pro x64 at `88b6285723e3d5b06466314ec4833d0ead8f6fa5`.
The first window is the unsigned packaged EXE, closed before approval.
The other five are native Windows views with a synthetic in-memory backend.
The previous design is [archived below](#previous-mac-alignment-review).

| Before approval · packaged EXE | After installation · QA |
|---|---|
| ![Per-user changes only](evidence/setup-checked.png) | ![Completion and tray hint](evidence/setup-installed.png) |
| Settings · default | Settings · expanded |
| ![Collapsed PC details](evidence/setup-collapsed.png) | ![Optional diagnostics with Refresh](evidence/setup-opened.png) |
| English completion | Narrow window · scrolled |
| ![Optional tray navigation](evidence/setup-done-en.png) | ![One column and fixed footer](evidence/setup-small-en.png) |

The 640 × 504 setup window shows user scope, sign-in behavior and preview
limitations. The GUI checks local tools, desktop availability, architecture
and RDP configuration after installation. The explicit `--inspect` command
still works before installation. No service, tool or firewall change was added.

The unsigned build warning and Mac connection limitation appear before
approval. Technical details about unchanged SSH and firewall settings
stay in the [setup notes](README.md). Completion shows Host status and
how to reopen settings, without another list of prerequisites.
An existing pause survives reinstall. Done hides to the tray when available.
If tray creation fails, the only completion action opens settings. The
settings summary separates command access, desktop and RDP. Expanding PC
environment details reveals four binary checks and Refresh. Enter and Space
toggle the native MyGo disclosure.

### Verification

- Go and MyGo vet passed. Five shuffled runs of the entry point, UI, catalog
  and setup tests passed. Tests cover deferred checks, failed installation,
  preserved pause, rapid clicks, disclosure state and 1× and 1.5× MyGo scale.
- In the QA window, Done left the process running and a second invocation
  reopened settings with diagnostics collapsed. Tested both languages and
  scrolled a 500 × 420 window. Independent reviews led to a no-tray
  double-click guard and clearer English guidance.
- See the PR for the final tested commit and [native test commands](verification.md#reproduce).
  Partial Windows coverage of AT-03, AT-07, AT-17 and AT-19. Physical tray
  activation, actual sign-in, physical 150% scaling, accessibility readers and
  real Mac connections remain unverified.

## Previous Mac alignment review

Windows 11 Pro x64, Go 1.27.3, MyGo 1.0.0-beta.14. Native captures at
`ac109814f119037cd3374be16a5c0f357c56c336` with the updated recovery view
at `712dadf5f0aed51930db111a11152054b96ab369`. The PR records the final build.
The [nine Mac references](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7913987963)
and [Mac style definitions](https://github.com/skt-t1-byungi/winrei/blob/b6ca2f3f5a975dcbbc1ae8c6b514277e4e336954/internal/macui/style.go)
are from #9. The [earlier report](verification.md) preserves the baseline.

## Installation · PKG-02, PKG-04, PKG-05

Both images show the packaged unsigned EXE before approval. The QA machine
had PowerShell and Git. Neither server binary was detected. RDP was enabled
in configuration and the connection was untested. No install on the developer
profile was approved. Isolated installation tests use a temporary destination
and registry key.

| Previous Windows installer | Current Windows installer |
|---|---|
| ![Original installer](evidence/setup.png) | ![Current packaged installer](evidence/ux-aligned.png) |

- The installation summary comes first. A missing binary does not block setup.
  Refresh belongs to PC environment. Its result stays visible for 1.5 seconds.
- One selector shows the system choice and each language in its own name.
  English and Korean ship today. A third entry was exercised in a catalog
  test only. A failed save restores the prior choice.
- The title separator spans the pane. The accent rule, section borders and
  rows share a 32 DIP inset. Section gaps are 20 then 28 DIP, row height is at
  least 48 DIP and the device name and ID have a 5 DIP gap. Titles use the
  shared display face at 32 with horizontal scale 0.84.
- The Windows Host has one setup screen. It keeps the Windows caption controls,
  36 DIP footer buttons and Ctrl+Q. Initial height is capped to the primary
  work area. The footer stays fixed as the body scrolls.

## Native MyGo preview · synthetic state

The following captures are running Windows QA windows. The fixture controls
devices and states. No physical Mac was connected.

| System preference and native names | English after switching |
|---|---|
| ![Language menu](evidence/ux-language.png) | ![English keyboard focus](evidence/ux-english.png) |
| Refresh feedback | Recovery beside the error |
| ![Updated status](evidence/ux-refresh.png) | ![Read failure](evidence/ux-error.png) |

## Devices · CON-05, UI-03

Command access, local desktop availability and RDP connection status are
independent. Local binary detection cannot establish remote readiness. The
Host does not accept Mac connections. Inline confirmation keeps Cancel at
the original click position. Escape returns focus to the selected device.
The accessible action includes both name and ID.

| One device selected for revocation | Access paused |
|---|---|
| ![Inline confirmation](evidence/ux-confirm.png) | ![Paused Host](evidence/ux-pause.png) |
| Long name and unavailable desktop | Narrow view, last row visible |
| ![Names truncate before actions](evidence/ux-long.png) | ![Korean Tab](evidence/ux-tab-ko.png) ![English wheel](evidence/ux-wheel-en.png) |

## Verification and limits

- The [native test sequence](verification.md#reproduce) passed all 55 top-level
  tests including helper entry points with desktop, installer and self-build
  enabled. Go vet, MyGo vet and five shuffled repetitions of the Host UI,
  catalog and setup packages passed. Race results in the earlier report apply
  only to the earlier implementation.
- Manual and automated review covered all nine Mac references. Separate code and
  visual reviews identified a retry double-click risk, missing refresh feedback
  for keyboard users and an icon touching the focus ring. Regressions cover
  same-coordinate retry, keyboard selection, save failure, escape, refreshing
  with a changed snapshot, focus and the MyGo announcement queue.
- Native automation used wheel and Tab in Korean and English at 500 × 420
  (484 × 411 content). Six consecutive idle setup frames had the same hash.
  MyGo Tester exercised scale factors 1 and 1.5 with six long device names
  and checked last-row clearance. Physical Windows scaling at 150%, Narrator,
  actual sign-in, mixed monitors and physical tray use remain unverified.
- Windows portions only of AT-03, AT-07, AT-17 and AT-19. Pairing, transport,
  live job control, actual RDP and cross-device pause and revocation remain
  open. Both platforms [confirmed the ten foreground examples](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7908014000)
  at `a7ade1964bfd719bd6c050433c95f9d319b80300`. No shared contract changed.
