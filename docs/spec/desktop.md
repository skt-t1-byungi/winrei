# Desktop sessions and evidence

[Specification map](../README.md) · [Release plan](../roadmap.md) · [Checks](../acceptance.md)

Command availability, an interactive desktop and Microsoft Windows App connectivity are distinct capabilities.

## UI-01

**Model session readiness** · Alpha

After initial setup, allow background operations before sign-in and while
locked where account, service and OS policy permit. Desktop work requires an
eligible interactive session. A locked, unavailable or disconnected desktop
may block UI checks. Preserve command results, state which check is pending,
and offer unlock or connection guidance. Resume only the pending check when
safe. Never infer visual success from a process exit code. An app that has closed
is a different answer from a locked PC and never asks for an unlock.

Do not enable automatic login or store a Windows password to work around a
missing interactive session. Secure prompts and elevation belong to the user.

## UI-02

**Launch and inspect a window** · Alpha

Launch GUI apps in the intended user's desktop. List and identify relevant
windows, adjust size and placement, and return a current screenshot of the
selected window or related dialog. Associate evidence with the correct run
and target. If a window is unavailable, minimized, protected or stale, report
the condition and a recovery action. Never substitute an old image or silently
capture a whole display. Get explicit permission before expanding scope.

Windows turns off the display of an unused PC without locking it. Many apps then
stop drawing, and their window is empty or shows an old image. A capture turns
the display on first and waits for a fresh image. It never does so on a locked
PC. If the display stays off or the window stays empty, there is no image. Leave
the invisible border that Windows adds for resizing out of the image.

## UI-03

**Human inspection** · Alpha

Offer “Open in Windows App” on Mac for direct human review. On Windows label
the capability Remote Desktop (RDP host). Leave Windows credentials and sign-in
in the RDP client. The PC reports whether Remote Desktop is turned on and the Mac
tests whether it answers. Only both together count as ready. Otherwise say which
part is missing: turned off, not part of this Windows edition, or no answer.
WinRei never turns it on. Say before the handoff that the PC usually stays
locked after the session ends. Window captures then wait for an unlock. In the
app, the capture status says so.
Fill in the user name that the PC reports and say which password belongs to it,
because the PIN of Windows doesn't work there. Hand over the name only right
after the PC at that address has proved its identity, else the address alone. If
another PC answers or the PC was removed, open nothing. Windows App then connects
on its own. After an attempt, offer the place where that password is made or
changed: Microsoft's page on the web for a Microsoft account, else the sign-in
options in the Settings of the PC. An account
of a domain or an organization is not named and gets no such help. Show the
account only in the app. Never ask for the password.
Provide a clear fallback if the client is missing. No custom
desktop streaming. RDP is optional. Windows Home or disabled RDP cannot by
itself invalidate a successful command and file transfer check.

## UI-04

**Agent interaction** · [Next release](../roadmap.md#next-release-after-v010-alpha4)

Expose Windows UI Automation elements and actions where available. Prefer
semantic state over imagery, then region or window capture as appropriate.
Support scoped click, keyboard and scroll input as needed. Avoid stealing focus.
Pause input on conflict with a human or on an explicit access pause. Do not
interact with unrelated windows, protected prompts or elevated apps outside
the permitted context. No silent escalation. The agent selects actions,
defines scenarios and evaluates the evidence.

Grant [semantic actions](../cli.md#qa-of-a-running-app) only at launch with
`--gui --control` for a single run. Physical input also requires `--input`.
Reject an unsupported request without changing the mode. Reuse
the Host's Pause control to stop further actions. Do not infer successful
QA from dispatch or an observed change. Scope physical input to the
foreground client of that run using a fresh element or
window image. Keep each gesture bounded. Require a new observation when
a target changes. On interruption stop new actions, release only the
inputs this gesture pressed and preserve uncertain delivery. Keep browser
automation and control across a lock or user takeover out of scope.
