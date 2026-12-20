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
safe. Never infer visual success from a process exit code.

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

## UI-03

**Human inspection** · Alpha

Offer “Open in Windows App” on Mac for direct human review. On Windows label
the capability Remote Desktop (RDP host). Leave Windows credentials and sign-in
in the RDP client. Report RDP readiness only after actual verification. Provide
a clear fallback if the client is missing or handoff is unsupported. No custom
desktop streaming. RDP is optional. Windows Home or disabled RDP cannot by
itself invalidate a successful command and file transfer check.

## UI-04

**Agent interaction** · Later

Expose Windows UI Automation elements and actions where available. Prefer
semantic state over imagery, then region or window capture as appropriate.
Support scoped click, keyboard and scroll input as needed. Avoid stealing focus.
Pause input on conflict with a human or on an explicit access pause. Do not
interact with unrelated windows, protected prompts or elevated apps outside
the permitted context. No silent escalation. The agent selects actions,
defines scenarios and evaluates the evidence.
