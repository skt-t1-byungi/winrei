# First physical Mac and Windows connection

[Joint task #14](https://github.com/skt-t1-byungi/winrei/issues/14) · [Ownership and integration](development.md) · [Wire v1](wire-v1.md) · [Acceptance](acceptance.md)

**The first physical connection works.** On 2026-12-22 an Apple Silicon Mac
paired with the owner's Windows 11 x64 PC, ran commands and moved
byte-identical files in both directions. See the
[evidence](#evidence-from-the-physical-pair). Registration of new PCs stays
disabled on `main`. Only the trial branches enable it.

## Current state

| Branch | Purpose |
|---|---|
| `main` | Both sides since [#17](https://github.com/skt-t1-byungi/winrei/pull/17) and [#16](https://github.com/skt-t1-byungi/winrei/pull/16). Enrollment off |
| `codex/first-pair-trial` | The Mac side, an early Windows candidate and one line in [store.go](../internal/devices/store.go) that enables enrollment on the Mac. **Never merge it** |
| `codex/first-pair-trial-windows` | Both sides together, as installed on the PC. **Never merge it** |

The PC runs the Host from `7be83a5`, setup EXE SHA-256 `66946B65…FFF416E8`.
The paired CLI comes from trial commit `3a741c7`. One pairing exists.

- After a PC restart, start the service `WinReiHost` and open
  `C:\Program Files\WinRei\WinReiHost.exe`. Neither starts with Windows.
- Only the exact CLI binary that paired can read its key. A rebuilt ad hoc
  CLI needs a new pairing. Revoke with the old binary first, or the grant
  has to be removed on the PC.
- Update the Host from a new setup EXE with `--machine-update`. Pairings stay.
  See the [Windows setup guide](../packaging/windows/README.md).
- Installation, updates, elevation, pairing codes, the letter comparison
  and revocation belong to the owner, each time.

## Resume

Read [AGENTS.md](../AGENTS.md), [#14](https://github.com/skt-t1-byungi/winrei/issues/14)
and the issue of your task. Work in a clean worktree on a new branch from
`origin/main`. Merge `main` into the trial branches, never the other way.

```sh
git fetch origin
git worktree add -b codex/my-task ../winrei-my-task origin/main
```

Each side tests natively. Preserve the Host that serves the active pairing.

## Next work

[#14](https://github.com/skt-t1-byungi/winrei/issues/14) keeps the order.

1. **Activate enrollment on `main`** (#14). The exchange and the check value
   have [AI reviews with conditions](wire-v1.md#enrollment-review) only. The
   owner decides whether that satisfies the independent review. Until then
   keep enrollment off.
2. **Keep pairings across Mac builds** ([#18](https://github.com/skt-t1-byungi/winrei/issues/18)).
3. **Start at sign-in on Windows** and finish update recovery ([#19](https://github.com/skt-t1-byungi/winrei/issues/19)).
4. **Agent loop with a real window** ([#20](https://github.com/skt-t1-byungi/winrei/issues/20)).
5. **Remaining checks** below ([#21](https://github.com/skt-t1-byungi/winrei/issues/21)).
6. **Go 1.27.5** on both sides together ([#23](https://github.com/skt-t1-byungi/winrei/issues/23)).
7. **A PC that was reinstalled or lost** needs an owner decision about CON-03
   ([#22](https://github.com/skt-t1-byungi/winrei/issues/22)).
8. **Public alpha readiness** ([#24](https://github.com/skt-t1-byungi/winrei/issues/24)).

## Remaining checks

No acceptance test is closed yet. The [evidence](#evidence-from-the-physical-pair)
covers parts of AT-04, 07, 08, 13 and 15.

1. AT-03–07: an address without a Host, a changed Host identity, two Macs, and
   pause during a running job or across a Host restart.
2. AT-08–15: interrupted transfers, conflict preservation and GUI programs,
   including their graceful close.
3. AT-16–18 and AT-20: actual windows, fresh PNGs, unavailable desktops, both
   agents, the Mac app and a separate Host build. Also a Mac restart.
4. Windows setup: the way back after a failed update on a real installation.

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
