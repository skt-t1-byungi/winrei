# WinRei control protocol v1

**Mac integration baseline for [#5](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7916949257).**
Pin the reviewed Git SHA alongside version 1. Both owners must confirm that
SHA before enabling dependent adapters. The codec and examples are executable.
[Enrollment](#enrollment-review) is on. The Host
listens for it only after the machine setup and accepts a Mac only while a
code is open.

The first pair requires **workspace + foreground**. Request optional features
only when needed. [Phase 0](contracts.md#phase-0-go-draft) remains the authority
for foreground evidence. The revision fixes the following adapter boundaries.

## Route and enrollment

CON-01–06, PKG-02, UI-01, AT-03–07. Windows owns installation, the listener,
machine identity, grant store, service, scoped firewall entries and rollback.
Mac owns route selection, client credentials and the approved PC pin.

1. Browse `_winrei._tcp.local.` with instance [display name](#pc-name), SRV target and
   TCP port 49731, TXT `v=1`, `os=Windows 11`, `arch=x64` or `arch=arm64`.
   Add `ip4=` with the IPv4 address of the opened route in dotted form.
   Register it again when the route changes. Windows answers address queries
   only for its own computer name, which a public network must not learn, so
   keep a neutral SRV target instead.
   A client prefers a valid unicast `ip4` over the target. It proves nothing.
   The same port applies to a manually entered hostname or IP. Never publish
   account names, codes or credentials. Records are hints only. On a port
   conflict report setup failure. Do not displace an existing service.
2. Only an explicit Windows action opens one enrollment window. Use six
   random decimal digits including leading zeros, 120 seconds from creation
   on the Host monotonic clock, at most five serialized attempts across all
   connections. Charge an attempt before verification. Never send or log the
   code. An explicit retry needs a new exchange. A verified attempt consumes
   the code. Expiry, pause, cancellation, restart or a replaced prompt
   invalidates outstanding work, including late grants. Show the authority
   that a Mac gets next to the code, before it can be used.
3. Use [RFC 9382 SPAKE2](https://www.rfc-editor.org/rfc/rfc9382), fixed
   SPAKE2-P256-SHA256-HKDF-HMAC with mutual confirmation. Mac is A, Host is B.
   Both use a single reviewed provider for the password profile and exchange.
   Bind A to the Mac's per-PC public key and displayed name, B to the stable
   DeviceID, service address port, account and full SSH host public key.
   Bind version and protocol purpose to the exchange. A verified exchange is
   the approval ([D-008](changes.md#subsequent-decisions)). Neither side asks
   again. Pins, grants and SSH keep the complete keys. Each grant is a fresh
   generation. It lapses at the end of the enrollment window unless a verified
   SSH login with that key came first, also across a service restart. Never use
   a code as an SSH password, trust a bare completion reply, or implement
   primitives in an adapter.
   Provider selection, the provider's password parameters and bootstrap byte
   vectors require independent security review before enabling enrollment.
   [D-006 and D-020](changes.md#subsequent-decisions) accept the recorded AI
   reviews for the alpha. A change to any of them needs a new review.
   Neither side may invent a fallback.
4. Windows provisions an isolated SSH endpoint on TCP 49732 for an eligible
   existing Windows account with explicit consent. Setup selects the
   signed-in account, [standard or administrator](#account-selection).
   Use that account only. No new login, global administrator key file,
   personal SSH configuration, general shell, forwarding, agent or password
   fallback. Reuse compatible OpenSSH facilities only with equivalent isolation.
   The endpoint admits only the [SSH subsystems](https://www.rfc-editor.org/rfc/rfc4254#section-6.5)
   `winrei-v1` and restricted `sftp` on the same authenticated connection.
   SFTP is a Host-controlled object namespace, never unrestricted account SFTP.
   Refuse setup if the boundary cannot be enforced. Restrict inbound access
   to [approved local or VPN routes](#approved-network). No public port mapping.
5. Use separate Ed25519 SSH key pairs for the installation and each Mac-PC
   approval. Use SSH public key blobs and OpenSSH SHA-256 fingerprints.
   Keep private keys in the Mac Keychain and Windows service-protected storage.
   Mac pins the complete approved Host key **before** client authentication
   on every connection. A change requires explicit re-enrollment. The address
   is only a route, so two stored PCs may share one. When another key answers
   there, Mac may look for the pinned one at the announced addresses for up
   to 15 seconds. Preserve pending revocation until Windows confirms removal.
   A missed completion permits only a pinned authentication check,
   never code replay.
   A public-key authentication failure from the pinned Host means that it
   holds no grant for this key and account. If the ledger cannot be read,
   the Host closes the connection without that failure. Mac accepts a received
   failure as confirmed removal only while it removes a PC that the user
   unpaired, or pairs again with a stored PC. A lost, altered or interrupted
   reply never counts. Paused Hosts still admit status and revoke.
6. A dedicated least-privilege Windows service identity (service SID
   `NT SERVICE\WinReiHost`) owns the machine key and authoritative grant
   ledger, ACL-restricted to the service and system. The interactive helper
   opens enrollment through authenticated local IPC for the selected user. Its
   loss closes the window. Never
   assume another account can decrypt [user DPAPI state](https://learn.microsoft.com/en-us/windows/win32/api/dpapi/nf-dpapi-cryptprotectdata).
   Existing preview grants are not imported implicitly. Execute only under
   the approved user token. If policy or a token is unavailable before login,
   report unavailable. Do not execute as the service, save passwords or log in
   automatically. Closing the UI leaves the service policy in force.

## Account selection

CON-03 · [D-002](changes.md#subsequent-decisions). Setup defaults to the
account signed in to the interactive session that starts it, standard or
administrator. If another administrator approves elevation, the selection
stays with the signed-in account. Show the account before the one setup
approval and store it with the machine selection. A Mac, helper or later
login never changes it. Changing it needs setup again and clears its grants.

For an administrator, the service accepts only the account's ordinary
interactive token from User Account Control (UAC): not elevated, elevation
type limited, medium integrity. Refuse a full or elevated token, which also
excludes a disabled UAC and usually the built-in Administrator. Never request,
pass on or store the linked full token, and never answer an elevation prompt.

UAC is [not a security boundary](https://learn.microsoft.com/en-us/windows/win32/secauthz/user-account-control).
Commands from an approved Mac may gain full control of the PC, including the
WinRei service and its ledger. Pause and revoke then stop an honest Mac but
cannot contain a hostile one. For an administrator, state this in the setup
approval and next to each code, without a separate opt-in step. No wire
field changes, so Mac shows the general warning.

## Approved network

CON-01 · [D-003](changes.md#subsequent-decisions). Setup approves the exact
network in use, shown by name, whether Windows labels it Private or Public.
Never change that label or require the user to. For a Public label, say so in
the setup approval. The approval covers that network only. On any other
network, including another Public one, close both listeners and stop
advertising, even where the firewall rule would still match.

Scope each firewall rule to the WinRei service, its port, the approved
interface and private addresses in that network. Never add an any-address
rule, change a default policy or turn off "block all incoming connections".
Discovery may fail on a Public network. A manual address still works.

## Enrollment review

CON-02/03 · AT-04/05. [Exchange](../internal/transport/enroll/exchange.go).
The provider, password profile and byte examples still need a review by a
person. The alpha is public without it (D-020). Both sides must use the same exact
revision. This adds no alternate login or fallback to an older peer. Check the
[provider notice](https://pkg.go.dev/github.com/backkem/spake2-go@v0.0.1#readme)
and [RFC 9382](https://www.rfc-editor.org/rfc/rfc9382). Successful fixtures
are evidence of interoperability only. No external audit is claimed.

1. B sends the offer including a fresh random 16-byte salt and A replies
   with the request and PA. The Host charges one serialized attempt once
   both are well formed, before any work that uses the code. The peer has
   ten seconds to reach that charge and ten more to confirm. The Host also
   caps waiting connections and keeps the original two-minute deadline over
   all of it. These public records carry only the [announced name](#pc-name), non-personal labels,
   identifiers and full SSH public blobs. User is an opaque account binding
   of 26 uppercase RFC 4648 base32 characters. The actual account stays local.
   Changing accounts invalidates that binding and its grants. The Mac
   name is `Mac ` and the first four characters of its random MacID.
   The Host rejects any other form.
2. Each frame is a four-byte big-endian length followed by 1 through 4096
   bytes of compact JSON, using Go 1.27 encoding/json/v2 defaults in record
   field order. Require a canonical round trip. The full prefixed request
   and offer are IdentityA and IdentityB, respectively, with both fixed
   ports and purpose bound. AAD is empty. Use the provider's default
   asymmetric roles. Feed the exact six ASCII digits including leading zeros
   to x/crypto/scrypt with the offer salt, N=32768, r=8, p=1, output 32 bytes.
   Pass the output directly to backkem/spake2-go v0.0.1, which applies
   its own SHA-256 password conversion. No caller-selectable parameters.
3. After that charge B sends PB, A sends CA and B sends CB. Each frame has exactly
   one named byte field, encoded with padded standard base64. The provider
   verifies both confirmations. B then sends Commit, A sends NA and B sends
   NB in the same form, for the [check value](#check-value). An error closes
   the connection. On success Host returns the verified Mac and leaves the
   connection to the Windows consent controller. No further client application
   bytes are expected.
4. The Host monitors disconnect and invalidates the exact ticket on
   cancellation, unexpected bytes, expiry or session change. A verified Mac
   gets its grant at once, [under the conditions below](#grant-without-a-click).
   Only after durable storage of the key and fresh grant
   may the Host call Complete once. Wait and Complete both close the connection.
   No new timeout extends the original deadline. A completion marker or
   loss after confirmation permits only a pinned SSH authentication check.
   Never infer a grant from the marker, replay a code or retry a grant.

### Grant without a click

Until [D-008](changes.md#subsequent-decisions) the user approved each Mac on the
PC. That click guarded more than the choice of the Mac. The Host keeps the rest:

1. **Open deliberately.** One action in the verified panel opens one code. Never
   start, renew or repeat one automatically.
2. **Show code and authority together.** Both are visible without scrolling, at
   the smallest window height and with large text. Use the
   [administrator text](#account-selection) where it applies.
3. **A code that nobody sees is closed.** Hiding, minimizing or closing the
   window, leaving the page, locking the session or losing the panel cancels it.
4. **One code gives at most one grant.** Take it out of every view before the
   grant. If the ledger write fails, do not retry and accept no other Mac with it.
5. **Check again inside the ledger transaction** that stores the grant: panel
   attached, same unlocked session and account, no pause since the code opened,
   deadline not reached, Mac still connected. Cancellation and the release of the
   panel must reach that write, so give it a context that lives as long as the
   panel, never a background context. Hold no UI lock meanwhile.
6. **Cancel has one outcome.** Either no grant exists, or the PC shows the Mac
   that got in. Never report a cancellation next to a stored grant.
7. **Call a Mac connected only after its first verified login.** Until then it is
   still connecting. A grant that lapses there was never used. Do not ask for a
   new pairing, because that Mac may still work with its earlier key.
8. **Keep one notice per grant** until the user dismisses it, also across a
   service restart, and bring back a hidden window for it. Another code neither
   dismisses nor replaces it, or a Mac that used the first code goes unnoticed.
   A Mac can log in between two polls of the window.
9. **Disconnect the exact generation**, also before its first login, and refuse
   further work on open connections. The question in the list says that programs
   which already run may go on, or that an administrator's Mac may keep control.
10. **Store when each grant was made** and show it in the list. A Mac that pairs
    again has the same names as its older entry, and the user is asked to remove
    that one. A grant without a date is older than any with one.

The grant follows only when `enroll.Host` returns without an error. Hiding the
code from screen capture is a useful addition, not a condition.

### Check value

Binding version 2. **Neither side shows this value** since
[D-008](changes.md#subsequent-decisions). Its frames stay until the next binding
version, so that the reviewed bytes don't change. Do not remove, reorder or
skip them, and keep the checks below. Comments in the exchange that mention a
comparison or an approval describe the time before that decision.

It was made for one case: somebody saw or guessed the code and runs a separate
exchange with each side. A short hash of the keys would let them search offline
for keys that match. A commitment prevents it.

1. After CB, B draws a random 32-byte NB and sends
   `Commit = SHA-256("winrei.enroll.v2.commit" || 0x00 || IdentityA || IdentityB || NB)`.
   The identities are the full prefixed request and offer.
2. A sends its random 32-byte NA. Only then B reveals NB. A checks Commit
   before it goes on.
3. Both take `SHA-256("winrei.enroll.v2.check" || 0x00 || IdentityA || IdentityB || NA || NB)`,
   read the first eight bytes as a big-endian integer and emit six base-20
   digits, least significant first, as `XXX-XXX` in the letters
   `BCDFGHJKLMNPQRSTVWXZ` ([RFC 8628](https://www.rfc-editor.org/rfc/rfc8628#section-6.1)).
   Without digits it does not look like the code.

Without the comparison, that peer succeeds. The code alone keeps others out:
one guess on Mac, five on Windows, out of a million, for two minutes.

Never store, log or send the value. The ten-second limit for the peer
includes these frames, on Mac too except while the Host serializes attempts
before PB. Host returns ErrVerified when these frames fail after a valid CA.
That attempt consumes the code and grants nothing. A version 1 peer fails on
the first frame it reads, before an attempt is charged. There is no fallback.

### Review status

[D-008](changes.md#subsequent-decisions) removed the letters and the approval
on the PC. The two halves need a matching build on both devices. The earlier
reviews of pairing with letters do not cover that change.

[Windows #30](https://github.com/skt-t1-byungi/winrei/pull/30) records separate
AI reviews of the grant path and window at `87ffd0a` and `222f3f4`, with a
further window check at `172e4ef`. The last timing adjustments at `7fe6742`
followed those reviews. A program under the same Windows account can dismiss
the notice. A long operation can also delay the controls. The paired check
and human review remain open.

The Mac half had its AI review on 2026-12-24, at `10983a5` and again at
`85e6351`. It found no way to trust, store or use a key without a verified
exchange, and no replacement of a PC that was not shown. It found that the Mac no
longer said when another PC took a stored one's place, when the PC kept an older
key, or when a cancel came too late. The Mac now says so. The reviewer
accepted this for private builds, and the
[conditions for the Host](#grant-without-a-click) with two additions that are in.
It only read the Windows code. Minor fixes after `85e6351` had no further review.

A separate AI review of version 2 at `8e67aba` on 2026-12-22 found the
commitment sound and accepted it with conditions. It showed a fake PC paired
before the user could compare. The confirmation on Mac, ErrVerified and tests
for each reported gap followed. The same reviewer accepted `092e2dd` once the
CLI ignored type-ahead, which it now does. That is not a formal audit either.

Two separate AI reviews of the
version 1 profile at `426f885` on 2026-12-22 accepted it
with conditions. They are not a formal audit. On 2026-12-22 the owner accepted
these reviews for private use ([D-006](changes.md#subsequent-decisions)).
The review by a person is still open. The owner released the alpha without it
([D-020](changes.md#subsequent-decisions)). The exchange bytes matched a second
implementation and the RFC vectors. Keep the provider and its dependencies
at their exact pins and keep the [reference peer](../internal/transport/enroll/reference_test.go)
passing on both platforms.

Activation also required uniform random codes, grants bound to the account,
one owner for the ledger, listener and panel, connection caps, a verified
helper image before it gets the consent panel, a check of the launch pipe's
owner, and native evidence. A third separate AI review, at `35ea45e` on
2026-12-22, found these in place for private use and no way to a grant without
approval on the PC. It ran the consent logic with substitutes for Windows
storage and accounts, so only the native tests and the
[real pair](first-pair.md#evidence) cover those. The
native tests at `ec5d179` pass, each condition included, except that no test
fails if the launch pipe's owner is not checked at all.
The earlier review noted that a pause just after approval could leave a
grant on the PC with no key saved on the Mac. If the first status reply
says paused, the Mac now asks the PC to revoke just the new grant on that
same connection. The Windows notice stays. If the connection or the reply
is lost, the Mac still warns the user to check the PC. Pairings already
stored on the Mac keep their access across a pause.

Code that already runs as the approved Windows account could imitate the
click that opens a code.

Pairing again with a stored PC ([D-007](changes.md#subsequent-decisions)) had
its own AI review on 2026-12-23. It found no way to trust a new key without the
code, the letters and approval. It did find that a stored PC could be replaced
without a way to tell which, and that a key could go while the PC still accepted
it. Now the prompt shows the ID, default and projects of the PC to be replaced,
and a key goes only after the PC refused or revoked it. Synthetic PCs cover both,
no run on the real pair does yet. Discovery can miss a stored PC, for example on
a VPN or when somebody floods the network. Then the PC that answers takes the place, and the user is told so before the code.

The [hex fixture](../internal/transport/enroll/testdata/identity.hex) holds
a synthetic offer, request, completion, Commit, NA and NB. The [tests](../internal/transport/enroll/exchange_test.go)
also compare the password input with an independent synthetic scrypt vector.
Run `go test -mod=readonly -count=1 ./internal/transport/enroll` on both
platforms. These tests use in-memory pipes. They cannot prove installation,
authorization, foreground execution or a real transfer.

## Control channel

The [Go records and operation table](../internal/contract/v1/frame.go) and
[exact examples](../testdata/phase1/control.jsonl) define the bytes. Send
one request at a time. Prefix **each** compact UTF-8 JSON object with its
byte length as four unsigned big-endian bytes (1 through 16 MiB). No newline
on the wire. The fixture uses LF between objects in place of the prefix.
Use the shared encoder with fields in declaration order, including zero
values, empty arrays, padded standard base64 for bytes and null for absent
pointers. Elapsed is an integer number of nanoseconds. Reject unknown,
duplicate, omitted, malformed, noncanonical or trailing data. Close on bad
framing, truncation, wrong version, out-of-order or unmatched response.
Never use a truncated response as evidence of failure before submission.

- Mac sends Version 1, Seq 1, Op hello, Reply false, Fault empty. Increment
  Seq once per request, never wrap. Host echoes Version, Seq, Op, sets Reply
  true and returns exactly the requested DeviceID and ordered capabilities
  or a fault. No implicit downgrade. Old peers stop before content or launch.
  A newly connected channel negotiates again. Use [Accept, CheckRequest,
  Match and CheckResult](../internal/contract/v1/check.go) with the original
  validated request. For restart lookup supply receipt Key and InputID,
  Dir dot, Program redacted and no Args to CheckResult. Do not persist the
  command to perform validation. Decoding only checks shape. Each adapter must also
  validate arguments, current policy, resources, operation state and replies.
- Status and revoke need only hello. A lookup without live reports a running
  process as unknown. Mac asks for live, so it can still cancel a foreground
  run after its connection was lost. That run itself still ends as unknown.
  Start needs workspace and foreground. Live requires foreground, desktop and
  force require live, replace requires desktop and workspace. Label, name,
  console and account stand alone. Pull and adopt need workspace. Logs needs
  logs. Tail needs foreground or logs. Unknown or duplicate features fail. A Host
  from before tail, adopt, name or account answers unsupported. Mac then connects again
  without tail, account or name. Without adopt it changes nothing and asks to
  update that PC.
- Console returns the OEM code page of the PC, from 1 to 65535. Mac asks for it
  on a connection of its own, and only if output is not UTF-8. Streams stay raw
  on the wire and in the log. An older Host answers unsupported, and Mac then
  shows the output without converting it.
- Account returns the Windows account as Remote Desktop asks for it: the address
  of a Microsoft account (Microsoft true), else the user name on that PC. It
  follows the rules of a PC name. The Host answers unavailable for an account of
  a domain or an organization. Mac asks together with the name, keeps the answer
  in its private settings and leaves it out of CLI output. An unavailable or
  unsupported account clears it, and so does removing the PC. Without any answer
  it stays, also if the Host can't look it up and answers unknown. Mac hands it
  to Windows App only right after the PC has answered with its pinned key.
- Signin needs account too. It opens the sign-in options in Windows Settings on
  the unlocked desktop, takes no argument and changes nothing. A locked or
  missing desktop is unavailable. If Windows opens nothing, the answer is
  unknown. Neither side asks for, sends or stores the password.
- Derive the principal from the authenticated key and grant generation.
  Authorize every request, object open, read, write, commit and launch,
  including on reused channels. Pause persists, invalidates pending transfers
  and blocks new work. Existing jobs continue. Allow status and self-revocation
  while paused. Revoke invalidates this generation's channels and objects.
  A successful revoke confirms durable invalidation before disconnect.
- Fault is empty on success. A protocol fault has an empty object body.
  Unsupported feature → unsupported. Access → denied or paused. Contention →
  busy. Changed input or ownership → conflict. Bad argument or quota →
  invalid or limit. Incomplete object → transfer-failed. Missing, expired or
  inaccessible resource → not-found, stale or unavailable. Uncertain outcome
  → unknown. These are lowercase tokens as listed in the codec. Never send
  arbitrary error text. Use bounded discovery or reconnect (three total
  attempts, delays 250 ms then 1 s). Retry content only from a newly inspected
  snapshot. Never retry approval, start, cancel or replacement automatically.
  A fault after possible submission requires lookup. Only a revocation may
  repeat until the PC confirms it. It names one key and one generation, so a
  late or second request can't touch a newer grant.
- A direct exit can precede the end of its console host or descendants. Until
  then an acquire is busy and starts nothing. A client may repeat only that
  acquire, every 100 ms for at most 2 seconds, then reports busy.
- Status Access is allowed, paused, denied or unknown. Desktop and RDP are
  independent (ready, locked, disconnected, unavailable, unsupported, disabled,
  unknown). Use unknown without evidence. For RDP the Host knows only the
  setting: ready means turned on, unsupported an edition without it. Mac
  shows ready only after TCP 3389 answered it. Development readiness requires a
  real successful command and a disposable file write, exact readback and
  cleanup under the same grant. Reserve a fresh random probe workspace.
  Retire its file with an empty manifest, verify deletion and close. A failed
  cleanup is a failed check. A locked desktop cannot reverse an exit.

### Mac name

CON-02/03 · [D-005](changes.md#subsequent-decisions). Before approval only the
generated `Mac XXXX` crosses the network. After a pairing whose first check
succeeded, Mac sends the computer name from its own settings once with
`label`, over the pinned SSH connection. A failure changes nothing.

ValidName allows 1 to 64 printable characters on one line, without surrounding
spaces, blank fillers, joiners or direction overrides. Any approved Mac can
choose any name, so it is a hint. Keep the generated name visible next to it, keep equal names
distinguishable and never use it to decide or authorize anything. A name typed
by the owner on the PC wins and is not overwritten. Store it with that grant,
delete it with that grant and never log it. Label is refused while paused.

### PC name

CON-01/04 · [D-009](changes.md#subsequent-decisions). The Host announces the
computer name only on a network that Windows labels Private, and only in ASCII
letters, digits, spaces and hyphens. Otherwise it announces `Windows PC ` and the
first four characters of its DeviceID. It decides whenever it opens the approved
network, so a rename in Windows takes effect without setup.
An approved Mac asks for the computer name with `name` after a pairing and on
each explicit check. A failure changes nothing.

The rules of ValidName and of the [Mac name](#mac-name) apply in this direction
too: a hint for display, never logged, refused while paused. A name typed by the
user on the Mac wins. To find a PC after an address change, Mac first asks the
PCs whose announced name fits a name that it knows, then every PC of that
architecture. Only [the pinned key](#route-and-enrollment) decides.

## Workspace transaction

WS-01–06, AT-09–12. Mac owns local selection, exceptions and source rechecks.
The Host owns the private execution copy. All IDs are opaque, case-sensitive
and nonempty unless stated. Mint random, unguessable tokens. Scope all
records by device, authenticated Mac credential and enrollment generation
before indexing workspace or request. Never accept a caller-supplied principal.

| Request | Required effect before success |
|---|---|
| acquire | Bind one exclusive lease to the control channel and workspace. Reject a second writer. A non-null Replace is a reservation for the exact incumbent described below. |
| inspect | Validate every proposed file. Save the ordered list and return a fresh immutable snapshot of all owned paths and actual fingerprints for owned and proposed destinations. Missing files are absent. Invalidate previous snapshots and unused slots. |
| stage | Issue one write-only SFTP slot for the exact changed file in that snapshot. Verify its closed private bytes by size and SHA-256 before commit. Reject duplicate, extra or missing uploads. |
| commit | Match the snapshot and entire InputID. Reinspect before applying the delta. Journal, commit, verify bytes and ownership, then return the verified InputID. No launch. |
| inspect / read | Inspect again including retired paths, then check the complete current and owned inventories. Read issues a read-only slot for the exact current fingerprint. Mac rechecks source, permissions and InputID before start. |
| current | For exec, verify the accepted inventory under a fresh lease without writing or transferring. Refuse an absent or stale input. |
| start | Recheck the lease, grant, full input and working directory atomically at admission. Transfer that same lock to the supervisor without a release/reacquire gap. |
| close | Invalidate remaining lease objects and discard private stages. After handoff release only the observer. Job ownership survives until the last descendant exits. |

- Preserve original UTF-8 slash-relative paths and manifest order. Hash
  [the ordered lines](contracts.md#phase-1-interoperability-proposal) exactly.
  Directory enumeration order can differ from flat sorted transfer order.
  Identify each payload by its path. Reject invalid Windows names, aliases
  under uppercase(NFC) at every prefix, duplicates, file/directory overlap,
  links, reparse points, alternate streams and ambiguous native identity.
  Check against previously owned names too. Never silently rename or normalize.
- Limit a manifest to 50,000 files, each path to 4,096 UTF-8 bytes and 128
  components, each file to 8 GiB and total input to 64 GiB. Frame limit also
  applies to inventories. Before any mutation or incumbent close, run
  `Inspect.Preflight` on the proposed manifest and previously owned records.
  The union (desired wins on exact overlap) and both encoded verification
  frames must fit. Snapshot IDs are 22 ASCII base64url characters. Return
  limit on overflow. No paging in v1. These are interoperability limits, not performance targets.
- A slot names exactly one SFTP v3 object at `/objects/<Token>` using
  unpadded base64url random tokens (128 bits of randomness). Bind
  direction, connection, grant, operation, digest and size. Host pre-creates
  the object. One OPEN with only WRITE for upload or READ for download.
  Sequential offsets from zero, no gaps, read to EOF, require successful
  CLOSE even for an empty object. No listing, link, path traversal or metadata operations.
  Consume downloads before the next control request. No stage means reuse
  only after verification. An empty change needs an explicit empty
  slot or a negotiated [inline stage](#small-live-replacements).
  Issue a fresh slot on a new transaction. Expire idle pre-admission leases
  and slots after 120 seconds without control or object progress. Disconnect
  discards uncommitted stages. Reconcile a partial journal under lock before
  reuse. An uncertain handoff remains fenced until positively reconciled.
- Derive sends and deletions from the inspected manifest and the recorded
  snapshot. Delete only retired owned paths. Preserve unrelated Windows files
  even if contents match. UseMac lists unique exact conflicts approved against
  that snapshot's owned, desired and current versions, including absence.
  Reject stale approvals. An unowned path needs `adopt` and stays refused
  without it, so that an older Mac can't take one. The PC version of a conflict
  is not a separate request: Mac first writes it locally and then approves the
  path with equal bytes, which only records ownership. Reinspect after
  recovery. Pull issues a read slot for a selected safe artifact under lease.

## Live sync

WS-07, Mac originals only. The `winrei_sync` [build tag](development.md#build-tags) gates it. Existing v1
records and golden frames stay byte-compatible. The optional `sync-v1`
capability requires `workspace`. It has two uses.

1. **Grant at launch.** Add it to the usual capabilities for a background,
   GUI, control or input launch. On this channel an ordinary `acquire`
   plus a successful transaction and `start` grants live writes to that job.
   No foreground launch or `current`. Capabilities for desktop inspection and
   input stay independent. A peer lacking support refuses before transfer.
2. **Update.** On a dedicated update channel request `workspace` and `sync-v1`. Send
   `sync` with the [Sync record](../internal/contract/v1/frame.go) and
   receive a Lease. Example request body with synthetic identities

   ```json
   {"Target":{"Key":{"DeviceID":"pc","WorkspaceID":"ws","RequestID":"req"},"RunID":"job"}}
   ```

The Host reserves the writer. Check the authenticated principal, generation,
registry entry, full key, run and direct process before admitting writes,
including each move batch. A surviving descendant grants nothing. Keep the
job's workspace lock. Reuse `inspect`, zero or more `stage` uploads, `commit`,
`inspect` and `close`. No `start`, `current`, `pull`, `read`, adoption or
replacement through this lease. UseMac can only record convergence of
previously owned content already identical on both sides. A live inspection
may retry verified backup cleanup for an already committed `retired`
journal. It cannot roll back or recover an unfinished transfer. If an app
keeps the backup locked, finish that job before retrying. After commit the
accepted input may advance while lookup still identifies the launch input.

A competing writer returns busy. An absent grant or dead job returns stale.
Pause or revocation blocks writes and a new access generation cannot revive
an old grant. A lost commit response can mean files already moved. Start
a new transaction on the same target, inspect both sides and reconcile.
Do not replay a commit or infer that an application observed the update.

On an explicit full live commit conflict the Mac can issue one more
`inspect` on the same lease to obtain a conflict review. If inspection
cannot establish a conflict, keep the original failure. This never
authorizes a second commit. During rollback, a Windows edit can displace
a private backup. Preserve the visible edit and retain the verified
pre-update file outside the working directory without replacing a
previous recovery copy. Keep the previous ownership record.

### Compact live inspections

On a sync channel a client may also request `sync-delta-v1` with
`workspace` and `sync-v1`. If the hello returns unsupported, retry **only
the hello** without the extra capability before acquiring any lease.
This extension grants no access. Only a live update lease accepts
[`inspect-delta`](../internal/contract/v1/delta.go).

- The Mac retains the ordered manifest of the last verified checkpoint
  in memory. With exactly the same ordered paths and at most 256 changed
  files, send the lease ID, base and proposed input IDs, and those updated
  file records. On attachment or after a commit, probe the expected inventory
  with equal IDs and no updates. Structural changes and larger edits use
  ordinary inspection.
- Invalidate any old snapshot and uploads. Expand from the last accepted
  manifest, validate both IDs, paths, file and byte limits, and observe the
  complete managed set. Return a new snapshot ID and both IDs only if the
  ownership record and fresh Windows observations **each** equal the base.
  Apply the usual checks again at commit. File selection and transfer of
  changed bytes are unchanged.
- An unavailable or mismatching base or divergent inventory returns an
  all-empty record. Use ordinary `inspect` under the same lease, including
  the usual conflict handling. Read failures other than absence, malformed
  replies and transport faults fail the inspection. Never infer a successful
  commit from a missing reply.

For 256 or more paths, the Windows Host can use up to four readers during
live inspection and pre/post-move checks. Each pass shares a single byte
budget. Join the readers before processing results in order. Keep move
batches, journal transitions, final handle pinning and authorization serial.

### Scoped live inspections

A watch may request `sync-changes-v1` in addition to `workspace` and
`sync-v1`. It normally also asks for `sync-delta-v1` for full checks.
An unsupported hello allows a fresh hello without the optional capability.
Keep `inspect-delta` and ordinary inspection semantics unchanged.

1. Arm a recursive Windows directory notification before observing the
   complete live input. Bind the result to the job, directory identity
   and accepted input. Keep only a short-lived in-memory observation.
2. For a nonempty set of up to 256 existing paths, send `inspect-changes`
   with the same fields as `inspect-delta`. The client must recheck selection
   and read each candidate. No addition, removal, adoption, unchanged entry
   or conflict approval is allowed. Expand the proposal using the previously
   accepted ordered files. Validate both input IDs, quotas and ownership.
3. Check the Windows preimages against ownership. An invalid watch, stale
   input or unexpected managed event can return an all-empty response.
   Close the lease and reconcile in full before staging in that case.
   A success binds a fresh snapshot to the base and proposed IDs. Only the
   declared replacements can be staged.
4. Stage each changed file, then issue a single `commit`. Recheck target bytes, use the existing
   journal and move protections, and verify the installed replacements
   under pinned handles before publishing the accepted manifest. The
   commit reply attests only to the replacements and the ownership record.
   Check the edited Mac files again and close the lease. A fault never
   permits replay. After a lost response, start with full reconciliation.
   A scoped commit can also return conflict if observation fails during
   upload. Reconcile once on a fresh lease to distinguish this from actual
   divergence. The Host checks watch age on admission, never as a timeout
   for a transfer already in progress. Once live moves begin, notification
   loss alone invalidates the next scoped inspection. It cannot undo a move.
   Recheck every target, the job and access generation through publication.

Notifications can arrive late. Never use them as proof of content or as
authority to remove a file. Reconcile the whole tree periodically even if
every edit succeeds. Use a full inspection on attachment, on explicit
one-time sync and when path identity or coverage becomes uncertain.

### Small live replacements

An attached watcher can request `sync-inline-v1` with the prerequisites
for `sync-changes-v1` and that capability itself. When the scoped
inspection names exactly one changed file of 0 to 8,192 bytes, the Mac can
send `stage-inline` with the normal `Transfer` record and `Data` (base64).
Use an empty string for an empty file. Require an exact lease, snapshot,
path, length and digest match. Verify the same private upload as for SFTP.
An empty success body only acknowledges staging. Never mix slot and inline
uploads in a snapshot. Check the live lease and grant at the pre-upload
status request and again before staging. Recheck before the separate commit.
Retain SFTP for multiple files, larger inputs, full transfers and older peers.

After a successful `close` acknowledgement a watcher may retain the
authenticated channel for the same job for up to 90 idle seconds.
There is no writer between updates. Re-resolve the original selector,
approval and pinned credentials and probe live access. Request a fresh
lease and snapshot each time. A lost connection or uncertain commit
requires a fresh full check. Never replay a stage on another transport.

### Background verification

A watcher may open an independent channel with `workspace`, `sync-v1`,
`sync-changes-v1` and `sync-audit-v1`. Send `audit` with an
[Audit](../internal/contract/v1/frame.go) containing only the exact
target. No lease may be open on that channel. Allow one pass per job.
A successful reply carries `StartID` and `EndID`, the accepted input IDs
at the two boundaries. Both empty means the client must reconcile.
Reject partial replies. An unsupported peer, fault or timeout falls back
to the ordinary full operation. Audit has no writer reservation, snapshot,
file transfer, journal recovery, commit, receipt or process side effects.

1. Check the original access generation and running job through the pass.
   Require the same directory observation throughout. Compare the accepted
   manifest and ownership records at both boundaries. Read every managed
   file under the existing size and path limits. An unexpected change,
   missing observation or mismatch invalidates coverage.
2. Yield to live commits between batches of up to 256 files or 8 MiB.
   Stream larger files through one pinned handle. Drop the handle and
   restart its hash after an interruption by a writer. Count discarded
   reads toward the pass budget. Keep the writer exclusive through
   verification, publication and any rollback. A verified replacement
   advances the expected version even if that file was already scanned.
3. An intact registration normally allows new scoped inspections for
   35 seconds. An audit admitted during that window has up to five extra
   seconds of overlap. Only a complete successful pass refreshes the
   deadline, measured from the start of that pass. After a full writer
   reconciliation the Mac schedules from its final full inspection
   request, before the Host registers the observation. If reconciliation
   has already consumed that period, let one period elapse from completion
   instead. This does not renew the Host registration or defer file events.
4. The Mac scans the source in parallel. Check that both returned IDs
   occurred in order in this watch's verified history since the scan began.
   Compare the source against the latest verified manifest. Re-read differing
   paths under the normal selection and preimage checks unless a newer
   verified replacement already did so after the Mac scan ended. Require
   ordinary reconciliation for changed structure, policy, ambiguous
   history or lost coverage. Cancel and join the reader before discarding
   its checkpoint. Never restore an older input from its result.

## Jobs and evidence

RUN-01–05, UI-01–03, AT-13–17, AT-20. The sole command entry is start.
Public RunID is 1–128 ASCII letters, digits, dots, underscores or hyphens,
never starting with a hyphen. Never interpret an ID as a path.
Preserve literal argv (including empty arguments), relative Dir or dot,
Program and optional Architecture (empty, x64, arm64). Reject embedded NULs,
unsafe paths, incompatible architecture and unsupported modes before dispatch.
Foreground waits for direct exit. Background requires live. GUI also requires
desktop and the approved interactive session. Wire modes are lowercase
`foreground`, `background`, `gui`.

1. Durably reserve the full Key with InputID before creating a process.
   Keep private recovery identity separate from observed RunID. A duplicate
   cannot start another process. A proven launch failure has no public RunID.
   Recover even if interrupted between saving failure and removing the fence.
2. Start and lookup carry the [foreground outcome rules](contracts.md#phase-0-go-draft).
   Use the original key, verified input and any already observed RunID on
   lookup. No record cannot prove non-execution. After dispatch, revoked or
   paused access suppresses output. Use unknown with the original IDs and
   Reason denied or paused when an observation can be returned. Otherwise
   retain the same uncertainty locally. Never convert that to pre-launch denial.
3. Live adds running, cancelled and interrupted with the confirmed RunID,
   verified input and no exit. Running needs positive direct-process evidence.
   A request to cancel is not proof. Cancel requests graceful termination of
   the exact instance only and never forces. Never reverse a
   terminal outcome. A direct exit can coexist with a busy descendant lease.
   Stop ([D-005](changes.md#subsequent-decisions)) is the user's separate,
   explicit request to force. It repeats the checks of cancel, asks for a
   graceful close first and then ends only that run's own job object, never a
   PID or a program name. If the direct process has already exited, stop ends
   its remaining children and keeps the recorded exit. Reply exited with the
   observed exit only once the job is empty and its workspace can be acquired
   again. Otherwise reply unknown. Never repeat a stop automatically.
4. Preserve unsigned 32-bit exit, 64 KiB per raw stream excerpt and separate
   incomplete/truncated flags. Optional logs are bounded to 4 MiB per stream
   and the last eight owned pairs per workspace. With `tail` both keep their end
   and truncated means that the start is missing. Without it they keep their
   start, as before. The Host keeps up to that much of both ends, because it
   doesn't know who will ask. A log from before `tail` has no end: it comes back
   incomplete. Launch-failed carries one Reason: `batch-file`,
   `program-not-found` or `not-started`. An older Host sends a sentence.
   NoRetain omits logs and LogRef. Receipts retain no raw output. Missing logs
   return not-found.
5. Before GUI replacement, reserve only the verified incumbent in the same
   workspace. Supply the intended program and directory on acquire.
   Bind them to the reservation and require a matching GUI start with a new
   request ID. Stage privately, revalidate program, directory, ownership and
   input before requesting graceful close at commit. Keep competing writers
   excluded through the transfer. On refusal leave the live tree alone.
   Reverify after close. A later failure can leave the old app closed.
6. Windows returns stable opaque window IDs across non-destructive lists
   and new connections. Scope by grant generation, full Key, confirmed live
   run, desktop generation and native window lifetime. Invalidate on helper
   restart, lost continuity, closure or session change. Revalidate on every
   place and capture. Never substitute a window by PID, handle, title or
   geometry. Rectangles use physical desktop pixels, signed origin and
   positive dimensions. A capture returns the exact selection and a verified
   PNG read slot. The rectangle includes the invisible border for resizing, the
   PNG doesn't, so it can be smaller. A sleeping display and a new window can
   delay the reply by a few seconds. On locked, minimized or unavailable targets
   report a blocker independently of the command result. Never fall back to a
   display capture.

## Interaction (UIA-2)

The `winrei_uia` [build tag](development.md#build-tags) gates capability `control-v2`, which requires
`desktop`. Reject the earlier experimental `control` capability to avoid
missing toggle verification or misreading omitted fields. The ordinary v1 records and golden transcript stay unchanged.
Only `Start.Mode = "control"` or `"input"` grants a managed GUI run this capability.
Do not downgrade the mode or attach to an existing app on refusal.

- `interact` takes an [Interaction](../internal/contract/v1/interaction.go).
  Its Observation echoes the full selection and action ID. The status
  request omits the window. All other requests require a live window.
- `elements` issues new opaque references. Scope by run, grant, window
  lifetime and UIA identity. Bound the walk to 256 nodes, depth 32 and
  128 returned controls. Skip password subtrees and offscreen controls.
  Omit a malformed field, a name or value over 4096 UTF-8 bytes or an
  AutomationId over 256 bytes. Set `Omitted` on its element. Never offer
  a shortened selector. No coordinate, keyboard or other-process fallback.
- `value`, `checked` and `invoke` require a fresh action ID, one selector
  and optionally a watched reference plus a deadline. Reserve the ID
  before dispatch. Reject duplicates without executing them. Store only
  delivery state, up to 4096 IDs per live run. Never evict an earlier ID
  to make room. Loss of the job or worker also ends this authority.
- `status` queries the same live job. A missing receipt cannot prove
  non-delivery. `unknown` includes in-flight calls. `dispatched` means the
  pattern returned successfully. `unchanged` means no toggle was needed.
  A refused call can be recorded as `rejected`. Only a watched change
  returns an updated element. Observation failure preserves delivery.
  After a single toggle, report `mismatch` for a different state and
  `unavailable` for a failed check, even without a watch. Retry only reads
  of the original watched element within the deadline. Never replay input.
- Check the launch pause generation and the session's last input tick
  before dispatch and while waiting. An observed input conflict stops
  control for this run. A pause invalidates the grant even after resume.
  An already issued provider call may finish. The worker bounds its wait
  independently of access checks and refuses overlapping operations.
  A hung provider can keep the desktop slot busy until it returns.

## Physical input (Input-1)

The same tag gates `input-v1`, which requires `control-v2`.
Only `Start.Mode = "input"` permits physical actions. Never upgrade an
existing launch. A negotiated capability alone grants no authority.

- `snapshot` takes a [Selection and optional Region](../internal/contract/v1/input.go)
  on either controlled launch. Its Shot contains one download slot, a
  capture ID, physical screen bounds and the monitor scale in percent.
  An empty region means the full visible window. A crop uses offsets from
  that image. Its own upper left is the new origin for subsequent actions.
  Screen origins can be negative. Do not rescale the pixels.
- Bind at most one visual reference per run to the selected window, the
  geometry, scale and full rendered image. Retain a digest for up to 60
  seconds. A replacement snapshot or intervening mutation can invalidate it.
  Reject stale, out-of-range and expired references before moving the pointer.
- Physical `interact` actions share the existing action and delivery records.
  `click`, `hover` and `scroll` use one element or one capture and point.
  `drag` takes two distinct offsets in one capture. `press` takes a supported
  key including a bounded chord. `type` takes a focused writable edit and
  1–256 UTF-8 bytes without control characters. No secret fields, clipboard,
  arbitrary key sequences or cross-request holds.
- Require the live foreground target, input desktop and current grant.
  Check newly observed input against marked native events. Unexpected
  activity stops control. Keep state and timestamps only. Do not record
  external key values. A physical `dispatched` receipt describes insertion
  into the input stream. Check the application effect independently.
  An interrupted dispatch may have partial effects. Stop without replay.
