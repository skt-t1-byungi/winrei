# Connection and authorization

[Specification map](../README.md) · [Release plan](../roadmap.md) · [Checks](../acceptance.md)

A device address is a route. Pairing binds a Mac to an approved Windows identity. Network discovery alone must never grant access.

## CON-01

**Discover the intended PC** · Alpha

The Mac shows nearby Windows Hosts by name, OS and architecture. On a network
that Windows labels private, a PC announces its computer name. Elsewhere it
announces [a neutral one](../wire-v1.md#pc-name), such as `Windows PC 7K2M`. Prefer
Bonjour/mDNS during enrollment. Provide a manual hostname, IP or existing VPN
address when discovery fails. Offer a permissions fix if local networking is
blocked. A paused Host is not announced, so an empty list says that this may be
the reason. Direct address entry still requires an installed Host and pairing.

Reuse compatible OpenSSH infrastructure and routing settings. Do not offer a
Host-free mode, edit unrelated SSH entries or expose remote ports publicly.

## CON-02

**Pair and prove readiness** · Alpha

The user chooses **Connect a Mac** on Windows, picks the PC on Mac and enters
the single-use six-digit connection code displayed on Windows. Then both are
connected. No manual keys, port numbers or firewall editing on the normal path.
The apps say connect and disconnect. "Pairing" stays a word for these documents
and for commands of the CLI.

A Host without any registered Mac offers that button even while it is paused.
The click resumes access and opens the code in one step. If access can't be
resumed, no code opens and the page says why. With a registered Mac,
[resuming](#con-05) stays a step of its own, because it lets that Mac in too.

**Entering the code is the only confirmation.** Ask for no comparison and no
second approval on either device. Say what matters before the code is used:

- Windows shows what a Mac may do next to the code.
- Mac shows [which stored PC](#con-03) the new one may replace, and the name
  that the PC will show for this Mac.

Afterwards the Mac says whether a stored PC was replaced or kept. Windows names
the Mac that connected and offers to disconnect it, until the user dismisses that.

Whoever sees the code and reaches the approved network can use it first or pose
as the PC. A blind guess succeeds in five of a million codes. The owner accepted
this ([D-008](../changes.md#subsequent-decisions)). The code therefore lasts two
minutes, works once, allows five attempts and is never sent or logged. Without a
click to approve, the Host has to
[keep what that click also guarded](../wire-v1.md#grant-without-a-click).

Use an established authenticated pairing design with a short expiry, bounded
attempts, replay prevention and authenticated binding to the SSH host key.
Do not invent a cryptographic protocol. Each Mac registers its own public key.
Keep private keys local in OS-protected storage. Confirm the same approved
identity for both command and transfer paths.

Mark development ready only after a real command succeeds and a temporary file
round trip verifies its contents. Clean up the probe. Track desktop and RDP
readiness separately. Failure includes the specific failed step and a recovery
action. Discovery or a successful socket connection alone proves neither.

## CON-03

**Privileges, identity and revocation** · Alpha

Use the Windows login that is signed in during setup, with least privilege.
Clearly scope any necessary elevation and obtain approval. Do not assume SSH
commands mapped to an administrator will prompt for consent. Avoid silent
registration in an administrator-wide key file. When safe enrollment cannot be established, stop
and explain the narrow action needed. No WinRei account creation subsystem.
For an administrator login, setup and the screen with the code explain the
[wider authority](../wire-v1.md#account-selection).

SSH grants the underlying account's permissions. A workspace boundary controls
WinRei file operations and does not sandbox arbitrary commands. The pairing
experience must communicate the authority being granted.

Keep distinct credentials per Mac/PC relationship, separate from personal SSH.
Users can revoke one Mac without disturbing others. Unpairing on the Mac takes
the PC off every list and stops its use at once. If the PC can't confirm, say so
plainly and finish the removal without the user as soon as it answers. Keep the
key for that purpose only, and never claim that an unreachable PC removed anything.
If this copy of WinRei can't use the key, say that the user has to remove this
Mac on the PC.

Pairing again is the way to repair any connection. No cleanup comes first:

- **A PC that was installed again** has a new identity. With its code it takes
  the place of the PC stored at that address, including the default and project
  choices. Before the code, show the ID of the stored PC and the choices that
  would move, because every PC starts with the same name. Replace only the PC
  that was shown, and none if several share the address.
- **Another PC at a reused address** must not push out one that can be found.
  Look for the stored PC at the other announced addresses first. If it proves
  its pinned key there, keep it with its new address and add the other PC
  beside it. A PC that is off, paused, not announced or whose key this copy of
  WinRei can't use looks like one that was installed again, and gives up its
  place. Say so before the code, with the way to keep both.
- **A PC that still accepts this Mac** keeps its key. Windows would hold a
  second one beside it, so retire a key only after the PC has given it up. If
  this copy of WinRei can't use the key, the user has to remove the older entry
  on the PC. Say so before the code if the PC is stored at that address, and
  after pairing in any case.
- A failed attempt drops no stored PC. Only a verified new address may stay.

The PC lists each Mac by its [own name](../wire-v1.md#mac-name) next to the
generated one. The Mac shows that generated name in its settings, so that the
right entry can be found. Neither app shows a key fingerprint. Nobody compares it.

## CON-04

**Choose and remember targets** · Alpha

Track stable ID, name, OS, architecture and capability state. Permit many PCs
per Mac and independent Macs per PC. Resolve an explicit selection first, then
an approved local project mapping, then the user's default, then the sole
eligible paired device. Ask if still ambiguous. A missing or offline selected
target cannot silently redirect code to another PC.

Show each PC by the name that the user chose on the Mac, else by its computer
name, which the PC tells an approved Mac. A selection accepts a name or an ID.
If two PCs have the name, list them and do nothing. A name never decides which
PC is reached. The stored identity does.

The first PC is the default without a question. Another one changes nothing.
With several, the app says where commands run and offers to change it. After the
default is disconnected and several remain, none takes its place. The next
command that needs a default stops, runs nothing and lists the PCs. A project
with its own PC never moves to another one.

After a reboot or address change, rediscover and authenticate the same device.
Stop on identity change. Repository data may express a target architecture.
It cannot choose an unapproved machine, destination path or credential.

## CON-05

**Pause and resume** · Alpha

An explicit pause persists across Host restart and Windows reboot. Block new
WinRei commands, transfers, captures and remote input, including requests over
a reused connection. Stop ongoing input immediately. Already running apps and
builds continue. Keep pairings. Resume only on user action. **Connect a Mac** on
a Host [without any registered Mac](#con-02) is such an action. Personal SSH and
separate RDP sessions remain available.

Locking the PC ends an open code and the window's channel to the service. After
the unlock the tray icon comes back for the selected account, unless the user
quit the program. The window opens only if a new Mac waits to be seen.

Closing settings, an unexpected Host failure and explicit pause are distinct.
Existing basic SSH capabilities survive UI closure or Host trouble when safe.
No WinRei fallback may bypass a pause. If authorization state is unknown, do
not start new managed activity. Pause is not emergency termination of all
Windows processes or revocation of independent OS access.

## CON-06

**Recovery and wake** · Alpha recovery · Later wake

Retry safe discovery, transport setup and interrupted transfers with bounds.
Recheck device identity and transfer completeness. Never retry a command whose
start or effects are uncertain. Report actionable offline, authorization and
session states separately.

Later, detect Wake-on-LAN capability and offer wake on demand. Explain when
unavailable. Do not silently change Windows power policy.

## CON-07

**Parallel targets** · Later

Fan out only to the explicitly selected set of approved devices. Keep each
device's source state, architecture, run ID, evidence and outcome separate.
One failure cannot become a global pass. The agent compares the results.
