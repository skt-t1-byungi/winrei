# First physical Mac and Windows connection

[Joint task #14](https://github.com/skt-t1-byungi/winrei/issues/14) · [Ownership and integration](development.md) · [Wire v1](wire-v1.md) · [Acceptance](acceptance.md)

**Start from the latest private `origin/main`.** The next milestone is a
real command and byte-verified file round trip on the intended Windows 11
x64 PC from an Apple Silicon Mac. New registration is disabled. Both
applications still need work before that trial.

## Resume on each machine

Read [AGENTS.md](../AGENTS.md) and the latest comments on #14. Start a
clean worktree on each machine. Use a fresh branch and directory if the
example names are already in use.

```sh
git fetch origin
git worktree add -b codex/first-pair-mac ../winrei-pair-mac origin/main
git -C ../winrei-pair-mac rev-parse HEAD
```

```powershell
git fetch origin
git worktree add -b codex/first-pair-windows ../winrei-pair-windows origin/main
git -C ../winrei-pair-windows rev-parse HEAD
```

Run the remaining checks from the new checkout. Post role, base SHA,
planned paths and blockers on #14. The Mac integrator owns the shared
module, fixtures and protocol. Windows owns the Host, worker and EXE.
Use separate test profiles. Preserve the Host serving any active session.

## Work that can start in parallel

**Windows · PKG-02, CON-01–05.** Follow the [EXE build](../packaging/windows/README.md#build).
Run the read-only check from the intended interactive session.

```powershell
& $exe --pair-check | Out-String
```

Read `Ready` and `Blockers` even on exit 0. The [baseline probe](../cmd/winrei-host/preflight_windows.go)
always reports unsupported enrollment. The last run found a desktop but
no standard login (since [no longer required](wire-v1.md#account-selection)), approved route or installed service. Recheck
locally. A network needs [setup approval](wire-v1.md#approved-network), not a Private label. Confirm the intended
account and trusted route with the owner. The signed-in
account is the [default](wire-v1.md#account-selection), including an administrator. Obtain local approval
before installation or firewall changes. Never reclassify a public network
to make a test pass.

Implement trusted service startup, protected machine identity and grants,
and transfer of the original worker process handle across the service and
user accounts. Verify rights for both tokens, restart, worker drain and
rollback. Bind discovery and firewall scope to the approved route. Keep
execution under the approved user. Do not replace personal SSH settings.

**Mac · PKG-01, CON-01–03.** Repeat the [local adapter checks](development.md#local-adapter-checks).
Arrange independent review of the [open checklist in merged PR #13](https://github.com/skt-t1-byungi/winrei/pull/13).
Record the reviewer’s disposition and exact SHA for the provider, password
parameters and bootstrap bytes on #14. Both sides must agree on the
reviewed revision before activation. Keep enrollment unsupported until
the [review conditions](wire-v1.md#enrollment-review) are met. Test grants,
imported keys and personal SSH are never a setup path.

After review, connect the product enrollment paths on both sides. Show
the Mac fingerprint locally, obtain Windows consent and prove the pinned
Host identity before persisting the device. Use the same signed CLI binary
throughout the first trial. Separate ad hoc signatures do not establish
shared GUI and CLI Keychain access. Test that separately. Cleanup recovery
identifies the original Keychain by path and cannot distinguish replacement
of the entire file at that path.

## First success and remaining checks

1. Start with workspace and foreground capabilities. Discover the PC,
   pair with local approval and confirm the intended target. Verify that
   [inspect](cli.md) runs its disposable command and file round trip.
   Repeat after reconnect. Record the first success as partial AT-04.
2. Confirm exact bytes for empty, binary and Korean-named files, exit 0,
   exit 7 and a missing executable on a [disposable project](../testdata/projects/README.md).
   Record partial AT-13. Confirm direct entry without discovery and failure
   for an address without a Host. Exercise refusal, expiry, changed identity,
   pause and revocation. Track untested combinations in AT-03–07.
3. Continue AT-08–15 with interruption, conflict preservation and lookup
   without replay. Then check actual windows, fresh PNGs, unavailable
   desktops, both agents and a separate Host build under AT-16–18 and AT-20.
   Keep the full [release gates](acceptance.md#release-gates) separate.

Post both heads, combined SHA and tree, contract revision, OS, architecture,
session state, commands and each AT result on #14. Use pass, fail, blocked
or skipped. Redact account names, addresses, codes, keys and private logs.
Windows hands off by PR. Follow [development §5](development.md#5-integrate-on-mac)
for subsequent coupled changes.

## Evidence at the private merge

On 2026-12-22 the owner deferred physical testing for #13, #11 and #12
only. The [merged code](https://github.com/skt-t1-byungi/winrei/commit/0cd8fa39aafa6395c7d795c4d6e118ccc5208737)
and [combined candidate](https://github.com/skt-t1-byungi/winrei/commit/5297d7c4fb42e09de3c4b393a65c069aeb78fc0e)
share tree `f3e7bab841abfc8bf28273dc7789621512568166`. The old integration
branch is historical. [#5](https://github.com/skt-t1-byungi/winrei/issues/5)
archives the checks. No physical acceptance or release was approved.

| Revision | Evidence | Limit |
|---|---|---|
| [Control v1](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7917675913) `7a9e832` and [enrollment](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7919648263) `95ef946` | Shared fixtures and functional compatibility. [AI review with conditions](wire-v1.md#enrollment-review) of the exchange at `426f885`, unchanged since `95ef946` | Not a formal audit. Owner acceptance and activation remain open |
| [Mac #11](https://github.com/skt-t1-byungi/winrei/pull/11) `2ebe8df` | [158 top-level race passes on the candidate](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7919876162), repeated on `0cd8fa3` with Bonjour and mounted DMG resources | Local SSH, disposable credentials and isolated packaging |
| [Windows #12](https://github.com/skt-t1-byungi/winrei/pull/12) `f056d04` | [220 targeted native passes on the candidate](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7919950369), five isolated rounds of seven consent and three execution cases | 22 TCP listener checks excluded, service creation simulated, [37 earlier Mac-side failures](../packaging/windows/review.md#whole-repository-on-windows) tracked separately |
