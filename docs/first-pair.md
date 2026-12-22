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
the check value on both screens, obtain Windows consent and prove the pinned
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

## Evidence from the physical pair

On 2026-12-22 an Apple Silicon Mac on macOS 27.3 paired with a Windows 11
x64 PC over the owner's Wi-Fi. The network kept its Public label. The PC ran
the installed Host from `43e09d4` under the signed-in account. The Mac ran
the CLI from the trial commit `195b211`. Enrollment is active only on the
`codex/first-pair-trial` branches, never on main. The owner entered the
code, compared the full fingerprint and approved on the PC.

| Check | Result |
|---|---|
| Pair by direct address, reach SSH with the pinned Host key (AT-04, partial) | Pass |
| `inspect` at normal speed | **Fail**, 12 of 12. The Host kept the workspace for about 0.2 s after its probe command and refused the next acquire as busy |
| `inspect` with the same CLI slowed by pausing its process | Pass once. The device became ready |
| Output, exit 0, exit 7 and a missing program (AT-13, partial) | Pass in two rounds |
| Exact bytes of an empty, a 300 KB binary and a Korean-named file, there and back | Pass in two rounds. Windows hashed the binary |
| Mac edit read on Windows, file made on Windows pulled to the Mac | Pass in two rounds |
| Eight commands in a row without a pause | Pass |
| CLI killed during a command, then lookup by request ID (AT-08, partial) | Pass. The command ended once with its exit 5 and its file came back. No replay |

The two rounds left 0.5 s between CLI calls. A rebuilt ad hoc CLI cannot read
the paired key, so the fixes needed a new pairing.

Later that day the same pair moved to the Host from `a16202a` and the CLI from
trial commit `0c4bd0c`, with the [six-letter check value](wire-v1.md). The
owner entered the code, compared the letters on both screens and allowed the
Mac on the PC.

| Check | Result |
|---|---|
| Old pairing after a PC restart, with the service started by hand | Pass with the slowed old CLI. The normal-speed failure above repeated until then |
| Revoke from the Mac while connected | Pass in 0.3 s. Both lists were empty, no job or connection remained. The execution copies stay on the PC by design |
| Remove `43e09d4`, install `a16202a` | Pass, reported by Windows. The installed file had the expected hash |
| Allowed on the PC, but not confirmed on the Mac within 2 minutes | The Mac refused and stored nothing. The PC dropped the lapsed approval and later listed one Mac only |
| `inspect` at normal speed | Pass, 12 of 12 |
| Commands, exit codes and the file checks above, at normal speed | Pass |
| 15 edits, each followed at once by a run that reads it | Pass, 15 of 15 |
| CLI killed after 3 s, then a new connection | Pass. The command finished and its file came back |
| Discovery | Nothing while the Host was paused. Found with a usable IPv4 address after resume |
| Background job: state, exit 5, logs after it ended | Pass. No logs are available while it runs |
| Pause on the PC for about 30 s, then resume (AT-07, partial) | Pass. Status and a new command were refused as paused, and that command never ran. Both worked after resume without a new pairing |
| Cancel a background console program | **Not stopped.** It has no window to close, and the CLI cannot request an approved forced stop. The job stayed `running`, blocked its workspace as busy and ended by itself |

The third round used the Host from `7be83a5` and the CLI from trial commit
`3a741c7`, with the [forced stop and the Mac name](changes.md#subsequent-decisions).

| Check | Result |
|---|---|
| Update `a16202a` to `7be83a5` in place | Pass at the first try, reported by Windows. Expected hash, same firewall rules, window and worker reopened, no copies left in the program folder. The way back after a failed start was tested only in a temporary folder |
| Old pairing after that update | Pass. Ready 3 of 3, commands and file checks at normal speed |
| Revoke, then a new pairing with the new CLI | Pass. Both lists were empty in between |
| Notice on the PC to confirm on the Mac, after Allow | Seen, gone after the confirmation. Reported by Windows |
| Mac name in the PC list, generated name under it | Seen, one Mac. Reported by Windows |
| `inspect`, commands, exit codes and file checks at normal speed | Pass, ready 6 of 6 |
| `cancel --force` on a console program that a plain cancel left running (AT-15, partial) | Pass. The next command in that workspace ran at once and a run in another workspace stayed alive |
| `cancel --force` after the command returned 6 and left a child | Pass. The workspace was busy before and free after. The recorded exit stayed 6 |
| Foreground run whose CLI was killed | Pass. Reported as `running`, then ended by `cancel --force` |
| CLI killed after 3 s, then a new connection | Pass. The command finished and its file came back |

A pause during a running job or across a Host restart, changed identity, GUI
programs including their graceful close, two Macs, the Mac app and a Mac
restart were not tried on this pair.
