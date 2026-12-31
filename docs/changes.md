# Decision changes

[Map](README.md) · [Original decisions](decisions.md) · [How to change a spec](../CONTRIBUTING.md)

## Baseline 0

The baseline consolidates the final product decisions through Q105. The
following later answers replaced earlier alternatives during design.

| Topic | Final interpretation | Reference |
|---|---|---|
| Name | WinRei, pronounced 윈레이. CLI and skill use lowercase winrei. Logo and visual identity are undecided. | Q105 |
| Simplicity | Preserve an easy pairing experience. Product complexity is justified when it removes setup burden safely. | Q18, Q60–63 |
| Host | Required installation. Reuse compatible SSH, keep authentication distinct, close settings freely and retain explicit pause across reboots. | Q44, Q63, Q73–75 |
| Execution | One run covers transfer and execution. Survive Mac disconnect. Use --replace only for confirmed managed instances. | Q49, Q71, Q77 |
| Integration | DMG only. Shared agent skill. No MCP, package manager or build recipe system. | Q20, Q35–36, Q46, Q51 |
| Language | Prefer Go for equivalent UX across all components, including GUI and Host. | Round 6 |
| Trust | Existing Apple membership for Mac signing. Free-only Windows signing evaluation. Signed updates required independently. | Q93 |
| Release | Private development, internal validation, public alpha after explicit approval. | Q96–104 |

## Subsequent decisions

Append accepted changes here. Keep proposals in issues or draft PRs until
approved. Use a unique key such as D-001 and preserve the earlier rationale.

| Decision | Date | Affected IDs | Supersedes | Rationale and effect | Approval / PR |
|---|---|---|---|---|---|
| Baseline 0 | Initial design | Q1–Q105 | Interview drafts | Consolidated user decisions | Initial specification |
| [D-001](architecture.md#mygo-native-ui) | 2026-12-21 | PRD-02, PKG-01, PKG-02, PKG-04 | Resolves the GUI toolkit choice under Round 6 | Use MyGo Native UI for both WinRei apps to share Go UI practices and support the Mac menu bar and Windows tray. Keep the CLI and Host services independent of the GUI. | Owner decision, 2026-12-21 |
| [D-002](wire-v1.md#account-selection) | 2026-12-22 | CON-03, PKG-02, AT-04, AT-07 | Standard-only rule in wire v1 item 4 | For usability, setup defaults to the signed-in Windows account, standard or administrator, without a separate opt-in. An administrator runs with its ordinary UAC-limited token only. The owner accepted that an approved Mac may then control the whole PC and that pause and revoke cannot contain a hostile Mac. | Owner decision, 2026-12-22 |
| [D-003](wire-v1.md#approved-network) | 2026-12-22 | CON-01, PKG-02, AT-03, AT-04 | Private-profile condition in the Windows setup code | The user should not have to change Windows network settings. Setup approves the exact current network under either label and listens nowhere else. | Owner decision, 2026-12-22 |
| [D-004](wire-v1.md#check-value) | 2026-12-22 | CON-02, AT-04 | Full key fingerprint on both approval screens | The owner found the 43-character fingerprint too long to compare. Both screens show a six-letter check value from this one exchange, and the user confirms it on each side. A commitment keeps it as hard to forge as a blind guess. | Owner request, 2026-12-22. Independent review open |
| [D-005](wire-v1.md#mac-name) | 2026-12-22 | CON-02, CON-03, RUN-04, AT-15 | No forced termination in v1. Only generated Mac names cross the network | On the real pair a console program could not be cancelled and blocked its workspace, and generated names made Macs hard to tell apart. Add an explicit forced stop of one run, and send the Mac name to an approved PC only, as a display hint. | Owner decision, 2026-12-22 |
| [D-006](wire-v1.md#review-status) | 2026-12-22 | CON-02, CON-03, AT-04, AT-05 | Enrollment off on `main` until an independent security review | The owner accepted the recorded AI reviews for private use, so that `main` can pair a new device without a separate trial build. The owner knows that the `spake2-go` provider has no external audit. Code, letter comparison and approval on the PC stay required each time. A review by a person is required before any public release. | Owner decision, 2026-12-22 |
| [D-007](spec/connection.md#con-03) | 2026-12-23 | CON-03, AT-05, AT-06 | "Revocation pending" as a state that the user has to clear. A stored address blocks a new pairing | The owner found it old-fashioned to clean up by hand after a PC was installed again. Pairing again repairs the connection and takes the place of the stored PC, which is shown next to the letters. Unpairing hides a PC at once, and WinRei finishes the removal on the PC when it answers. The key is kept until then. The wire bytes do not change. | Owner decision, 2026-12-23. [AI review](wire-v1.md#review-status) done |
| [D-008](spec/connection.md#con-02) | 2026-12-24 | CON-02, CON-03, AT-04, AT-05 | The letters on both screens (D-004), the approval on the PC, and the sentence in D-006 that requires both each time | The owner paired the real PC and found it poor to confirm several times on two devices. Opening pairing on the PC and entering its code on the Mac is now the only confirmation. The authority and the stored PC to be replaced are shown before the code is used, and the PC then names the connected Mac and can disconnect it. The owner accepted that somebody on the approved network who sees the code within two minutes can connect first or pose as the PC. A blind guess succeeds in five of a million codes. The wire bytes do not change. Both apps have to be updated. | Owner decision, 2026-12-24. [AI review](wire-v1.md#review-status) of each half required |
| [D-009](wire-v1.md#pc-name) | 2026-12-29 | CON-01, CON-04, AT-04, AT-06 | One announced name, `Windows PC`, for every PC | Two PCs looked the same everywhere, and finding one again by name was ambiguous. On a private network other devices can see the computer name anyway. A public network gets a neutral name with random characters. An approved Mac learns the computer name over the pinned connection, and the user can choose another one there. | Owner decision, 2026-12-29. [#46] |
| [D-010](spec/connection.md#con-02) | 2026-12-29 | CON-02, CON-03, CON-05, PKG-02, AT-03, AT-04 | Resuming always a step of its own. "Pairing" in the apps. Key fingerprint in the details (D-005) | A clean Host starts paused and neither app said what to do next. With no Mac registered, **Connect a Mac** resumes and opens the code. Nobody else gets in by that. The apps say connection code, connect and disconnect. The fingerprint is gone, because nobody compares it. | Owner decision, 2026-12-29. [#36] [#48] [#49] |
| [D-011](spec/workspace.md#ws-05) | 2026-12-29 | WS-05, AT-11 | The app could only keep the Mac version. A file that exists only on Windows could never be replaced. `run --resolve` | Somebody who wanted the edits of the PC had no way to finish. Each file gets the same two choices, applied together. Replaced versions go to the Trash of the Mac first, or nothing is replaced. Only an explicit choice for that file reaches one that WinRei did not send, and an older Host still refuses it. | Owner decision, 2026-12-29. [#45] [#58] |
| [D-012](spec/distribution.md#pkg-02) | 2026-12-29 | PKG-02, PKG-04, AT-03 | Setup shows the needed changes in the window. A language setting in the Host | A page that only asks to read and continue feels out of place. The approval of Windows is the only question, and the command line still shows every change first. The warnings about an administrator account and a public network move to the code, where access is granted. The Host follows the language of Windows. Sign-in and unlock bring back the tray icon only. | Owner decision, 2026-12-29. [#38] [#39] [#42] [#43] |
| [D-013](spec/desktop.md#ui-03) | 2026-12-29 | UI-03, AT-02, AT-17 | Remote Desktop always unknown | Windows App could never be opened. The PC reports its setting and the Mac tests the connection. Both together count as the actual verification that UI-03 asks for. | Owner decision, 2026-12-29. [#47] |
| [D-014](spec/execution.md#run-05) | 2026-12-29 | RUN-01, RUN-02, RUN-05, WS-03, PKG-03, AT-13, AT-16, AT-18 | The start of long output. JSON as the answer to people. Whole lines hidden | The reason for a failure is usually last, and it was cut or hidden. Results name the PC, keep the end, hide only the value of a secret and say what comes next. Live output stays out for now, because it needs both sides and secrets split across parts would be hard to hide. | Owner decision, 2026-12-29. [#52] [#53] [#54] [#55] [#56] [#57] [#59] |
| [D-015](spec/connection.md#con-04) | 2026-12-29 | CON-04, AT-06 | No default until the user sets one | Connecting a second PC stopped commands that had worked. The first PC is the default. If it is disconnected and several remain, the user chooses the next one. A single remaining PC needs no choice. | Owner decision, 2026-12-29. [#60] |
| [D-016](spec/execution.md#run-05) | 2026-12-30 | RUN-05, AT-13 | All output read as UTF-8 | `ping` and errors of `cmd` were unreadable from a Korean PC. The PC reports the code page of its console, and the Mac converts Korean text in it only to show it. The bytes on the wire, in the log and with `--raw` stay as they are. Other code pages follow when a PC with them is tested. | Owner decision, 2026-12-30. [#66] |
| [D-017](spec/distribution.md#pkg-01) | 2026-12-31 | PKG-01, PKG-03, PRD-02, RUN-05, AT-18 | Agent guidance begins only after installation | Let a person or agent select tools from the Mac app before the CLI is on PATH. Continue to the first project in the same conversation. Keep Windows approval and code entry with the user. | Owner authorized private implementation and testing with an existing connection. Fresh pairing and release remain separate. |
| [D-018](spec/desktop.md#ui-03) | 2026-12-31 | UI-03, AT-17 | Windows App opened with the address alone | People know their PIN, not the account and password that Remote Desktop wants. The PC names its account to an approved Mac, which fills it in, says which password it takes and opens the place to change it. The account is a line of Windows App, not a feature beside it. The password stays with Windows, Microsoft and Windows App. | Owner decision on the screen board, 2026-12-31 |
| [D-019](spec/distribution.md#pkg-04) | 2026-12-31 | PKG-04, AT-03 | English and Korean apps and website. User docs only as Markdown on GitHub | Add Japanese, Simplified Chinese and Traditional Chinese (Taiwan) to both apps, the setup program, its README and the website, written for each language. The website has its own documentation pages with pictures of the apps, and links there instead of to Markdown files. The CLI stays English. | Owner request, 2026-12-31 |
| [D-020](../SECURITY.md#known-limits) | 2026-12-31 | PKG-05, CON-02, CON-03, AT-04, AT-05 | A review by a person before any public release (D-006). A private repository | The owner opened the source and the first alpha with the AI reviews only, knowing that a flaw in pairing could let somebody on the same network run commands on a PC. SECURITY.md and the website say that no person has reviewed that code. The review stays open, and a change to the provider, the password profile or the bootstrap bytes still needs a new one. | Owner decision, 2026-12-31 |
| [D-021](spec/execution.md#run-02) | 2026-12-31 | RUN-02, RUN-04, AT-15 | Build servers of .NET counted as part of a finished command | After a plain `dotnet build` the project stayed busy for minutes and `winrei jobs` showed nothing that still ran. MSBuild nodes and the compiler server are shared by all builds of an account, so ending them could break another build. Two variables turn them off for each command instead. A single project builds as fast as before, further compilations in one command took 0.9 s longer. Other leftovers still need `cancel --force`, which the CLI now names. | Proposed with its pull request. The owner approves it by the merge |
| [D-022](spec/desktop.md#ui-02) | 2026-12-31 | UI-02, UI-01, AT-16 | Capture without regard to the display. Black border in the image | While the display slept, WPF windows were refused or, worse, returned as an old image. People who work on the Mac leave the PC alone, so this is the usual state. A power request does not wake a display, so the Host sends a mouse move over no distance, only for an approved capture on an unlocked PC. The display then stays on for the time set in Windows. | Proposed with its pull request. The owner approves it by the merge |
| [D-023](roadmap.md#next-release-after-v010-alpha4) | 2026-12-31 | UI-04, CON-05, AT-22 | Sets the follow-up timing for Q98 | An agent needs to exercise a Windows app and verify its output. Include UI Automation and separately authorized physical input using elements or captured pixels in the next release. Keep browser automation out of scope. Track target visibility and installed-pair evidence separately. | Owner decision, 2026-12-31 · [#107](https://github.com/skt-t1-byungi/winrei/pull/107) · [#109](https://github.com/skt-t1-byungi/winrei/pull/109) |

[#36]: https://github.com/skt-t1-byungi/winrei/issues/36
[#38]: https://github.com/skt-t1-byungi/winrei/issues/38
[#39]: https://github.com/skt-t1-byungi/winrei/issues/39
[#42]: https://github.com/skt-t1-byungi/winrei/issues/42
[#43]: https://github.com/skt-t1-byungi/winrei/issues/43
[#45]: https://github.com/skt-t1-byungi/winrei/issues/45
[#46]: https://github.com/skt-t1-byungi/winrei/issues/46
[#47]: https://github.com/skt-t1-byungi/winrei/issues/47
[#48]: https://github.com/skt-t1-byungi/winrei/issues/48
[#49]: https://github.com/skt-t1-byungi/winrei/issues/49
[#52]: https://github.com/skt-t1-byungi/winrei/issues/52
[#53]: https://github.com/skt-t1-byungi/winrei/issues/53
[#54]: https://github.com/skt-t1-byungi/winrei/issues/54
[#55]: https://github.com/skt-t1-byungi/winrei/issues/55
[#56]: https://github.com/skt-t1-byungi/winrei/issues/56
[#57]: https://github.com/skt-t1-byungi/winrei/issues/57
[#58]: https://github.com/skt-t1-byungi/winrei/issues/58
[#59]: https://github.com/skt-t1-byungi/winrei/issues/59
[#60]: https://github.com/skt-t1-byungi/winrei/issues/60
[#66]: https://github.com/skt-t1-byungi/winrei/issues/66
