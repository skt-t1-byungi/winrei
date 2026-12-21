# Windows Host · Plugsuit White

[Source boards](../../docs/design/README.md) · [Mac references](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7913987963) · [Windows UI checks](../../internal/host/hostui/README.md) · [Previous handoff](handoff.md)

Windows 11 Pro x64, Go 1.27.3. The captures use the UI in `36a98c1e8d870d7d625af9f97f48bd7be3947855`. Setup shows the unsigned EXE before installation. The other images show native MyGo windows with test data. The QA flyout opened from a test hook. No working pairing code or real Mac identity appears here. The packaged preview still has no enrollment adapter.

## Setup and settings · PKG-02/04/05, UI-03

| Packaged setup | Completion in the QA app |
|---|---|
| ![Setup](evidence/design/setup-exe.png) | ![Completion](evidence/design/installed.png) |
| Narrow English setup | Narrow English completion |
| ![Small setup](evidence/design/small.png) | ![Full settings label](evidence/design/done-en.png) |

A shorter caption, numbered installation summary, 14 DIP body and cool footer restore the Windows hierarchy. Only changes this EXE actually makes appear in setup. The Mac app and Host share the display typeface, 32 DIP horizontal inset at normal width, thin rules, small seam tip, section numbers and 48 DIP minimum rows. In a short window the installer drops its redundant device label before squeezing the scope and unsigned warning. Completion and repair use less height. Automatic resizing leaves manually resized or maximized windows alone.

## Consent · CON-02/03, AT-04/05

| Local code display | Verified peer review with synthetic data |
|---|---|
| ![Grouped digits and time ruler](evidence/design/tick.png) | ![Authority by operation](evidence/design/review.png) |

The six digits are grouped for display only. The 64 DIP numerals and 22 DIP clock use the shared condensed serif. The ruler uses the actual two-minute lifetime. The digits disappear at expiry even if polling is delayed. The fingerprint stays intact. File transfer is scoped to the workspace. Commands run with the account’s broader permissions. Window capture has a separate row. Decline receives initial keyboard focus at the former Cancel position. Approval starts disabled to prevent an accidental second click.

## Notification area · CON-05, UI-03, AT-07/17

| Status | Paused |
|---|---|
| ![Host status flyout](evidence/design/tray-ko.png) | ![Paused flyout](evidence/design/tray-paused.png) |
| Settings after pause | Long name and English review |
| ![Paused settings](evidence/design/paused.png) | ![Narrow consent](evidence/design/narrow.png) |

The left-click status panel omits names, identifiers, fingerprints and codes. It separates paused operations from continuing jobs and saved registrations. The right-click menu retains open, pause or resume and quit. Read failures use neutral recovery styling. Red warning surfaces remain reserved for safety stops.

## Review evidence

- Native automation opened the flyout, dismissed it with Escape and exercised resume and open settings. The host window reflected the action after the panel closed. The notification icon itself and right-click menu still need physical interaction checks.
- Six consecutive settled Korean approval frames matched byte for byte. The countdown changed in the waiting state. Tested approval, rejection, cancellation, pause, refresh, repair and the failure view. Checked two languages, a long device name and 500 × 420 setup. MyGo Tester also exercised 1× and 1.5× layout.
- Independent review identified the cancel-to-approval position change, scope wording, the cut through the hexagon pattern and tray copy. Regression coverage includes the click target, keyboard focus, expiry without polling, compact setup and task heights. See Draft #8 for final test commands and commit.
- Outstanding checks include real paired operation, actual sign-in and notification clicks, physical mixed DPI, screen readers and further languages. No change to the shared contract, the Mac app or Windows network settings.
