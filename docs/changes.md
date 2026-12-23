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
