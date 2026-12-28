# First physical Mac and Windows connection

[Ownership and integration](development.md) · [Wire v1](wire-v1.md) · [Acceptance](acceptance.md)

**The first physical connection works.** On 2026-12-22 an Apple Silicon Mac
paired with the owner's Windows 11 x64 PC, ran commands and moved
byte-identical files in both directions. See the
[evidence](#evidence-from-the-physical-pair). On 2026-12-23, builds from
`main` paired the devices under [D-006](changes.md#subsequent-decisions). [#14](https://github.com/skt-t1-byungi/winrei/issues/14)
holds the history up to that point.

## Current state

**Last verified pairing.** On 2026-12-24 the Mac paired again with the Host that
was removed and installed again the day before. The Host is `aee471d`, the
candidate of [#27](https://github.com/skt-t1-byungi/winrei/pull/27), with setup
EXE SHA-256 `B9FED514…0FCC5B0D`. The Mac used the CLI from `b94a4e0`
([#28](https://github.com/skt-t1-byungi/winrei/pull/28)), which let the new
installation take the place of the stored one. The former key stays in the
Keychain, since no PC can confirm its removal and only the old CLI binary can
read it.

On 2026-12-29, `inspect` from that CLI reported the PC offline. Windows
confirmed that the service had stopped and the Host was not running. This
does not establish the state of the grant. Keep the paired CLI for the
existing installation.

**Merged, awaiting physical verification.** Private `main` at `7d36d05`
includes [code-only pairing and Mac signing](https://github.com/skt-t1-byungi/winrei/pull/31),
[Windows startup and recovery](https://github.com/skt-t1-byungi/winrei/pull/32)
and [unused grant cleanup](https://github.com/skt-t1-byungi/winrei/pull/33).
Its source tree matches `bf8aee9`. The last installed Host still asked for
letters that the newer Mac does not display. Use matching builds for the
[D-008](changes.md#subsequent-decisions) check and record the actual build
on each device.

- After a restart, the installed version requires starting the service
  `WinReiHost` and opening `C:\Program Files\WinRei\WinReiHost.exe`.
- Only the original ad hoc binary can read its existing key. Use that copy
  for the offline removal test. If it is unavailable, the owner has to
  remove the grant on Windows. For new pairings, see
  [Developer ID builds](../packaging/macos/README.md).
- Update the Host from a new setup EXE with `--machine-update`. Pairings stay.
  See the [Windows setup guide](../packaging/windows/README.md).
- Installation, updates, elevation, pairing codes and revocation belong to the
  owner, each time.

## Resume

Read [AGENTS.md](../AGENTS.md) and the issue of your task. Work in a clean
worktree on a new branch from `origin/main`.

```sh
git fetch origin
git worktree add -b codex/my-task ../winrei-my-task origin/main
```

Each side tests natively. Preserve the Host that serves the active pairing.

## Next work

Run these checks on the merged build. Keep the relevant issue open until
its required checks pass. Report failures there and verify each follow-up PR
on the affected devices after merge. A change to the pairing exchange or
its pins needs a new review.

1. **Check the old connection** with the original CLI and the running Host.
   With owner approval, update the Host in place and check it again. Keep
   the old binary and confirm the installed Go 1.27.5 build
   ([#23](https://github.com/skt-t1-byungi/winrei/issues/23)) before proceeding.
2. **Unpair while the PC is off** with the original CLI. When the PC returns,
   run `inspect` with that same CLI and confirm removal on Windows. Repeat
   with a signed pairing on the merged build to check the new cleanup
   timeout (AT-06, [#22](https://github.com/skt-t1-byungi/winrei/issues/22)).
   Unconfirmed removals are retried later.
3. **Pair with the code only** using a signed Mac build and the matching Host
   (CON-02, AT-04, AT-05). Check the grant notice on Windows. Repeat the
   command, file, reconnect and cancel checks, then verify the same pairing
   in the Mac app, CLI and a rebuild ([#18](https://github.com/skt-t1-byungi/winrei/issues/18)).
4. **Start at sign-in on Windows** and finish update recovery ([#19](https://github.com/skt-t1-byungi/winrei/issues/19)).
5. **Agent loop with a real window** ([#20](https://github.com/skt-t1-byungi/winrei/issues/20)).
6. **Remaining checks** below ([#21](https://github.com/skt-t1-byungi/winrei/issues/21)).
7. **Public alpha readiness** ([#24](https://github.com/skt-t1-byungi/winrei/issues/24)).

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

Record the merged SHA and tree, builds used on each device, contract revision,
OS, architecture, session state, commands and each AT result on the issue.
Use pass, fail, blocked or skipped. Redact account names, addresses, codes,
keys and private logs. Windows hands off by PR. Follow [development
§5](development.md#5-integrate-on-mac) for subsequent coupled changes.

## Evidence before the physical pair

[#5](https://github.com/skt-t1-byungi/winrei/issues/5) archives the checks of
the private merge on 2026-12-22, at the shared tree of
[`0cd8fa3`](https://github.com/skt-t1-byungi/winrei/commit/0cd8fa39aafa6395c7d795c4d6e118ccc5208737):
[Mac #11](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7919876162),
[Windows #12](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7919950369)
and the [enrollment exchange](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7919648263).
They used local peers and simulated service creation, and approved no physical
acceptance or release.

## Evidence from the physical pair

On 2026-12-22 an Apple Silicon Mac on macOS 27.3 paired with a Windows 11
x64 PC over the owner's Wi-Fi. The network kept its Public label. The PC ran
the installed Host from `43e09d4` under the signed-in account. The Mac ran
the CLI from the trial commit `195b211`. Enrollment was active only on the
trial branches then, not on `main`. The owner entered the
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

The fourth round, on 2026-12-23, used the Host and the CLI from `main` at
`0d08bf3`.

| Check | Result |
|---|---|
| Update `7be83a5` to `0d08bf3` in place | Pass at the first try, reported by Windows. Expected hash, same firewall rules, one Mac still listed |
| Old pairing after that update | **Not tested.** The PC listed no Mac any more before the check ran, most likely removed in the PC window |
| CLI from `main` against a PC that the Mac still stores | Refused with `identity-changed`, before the letters |
| Revoke from the Mac after the PC had already dropped the grant | Pass. `revoked`, nothing left pending |
| New pairing with six letters and approval on the PC | Pass. Ready 3 of 3 |
| Commands, exit codes, a missing program, exact bytes both ways, a Mac edit read on Windows, a file made on Windows | Pass, 11 of 11 |
| `cancel --force`: a program that ignores a plain cancel, a child left behind, a killed foreground CLI | Pass, 8 of 8. No process left |
| CLI killed after 3 s, then a new connection | Pass. The command finished and its file came back |

The fifth round, on 2026-12-24, used the Host from `aee471d`, removed and
installed again, and the CLI from `b94a4e0`.

| Check | Result |
|---|---|
| Pair again at the stored address (AT-05, partial) | Pass at the second code. The first was refused as a wrong or closed code. The CLI named the stored PC, and the new installation took its place in the list |
| Commands, exit codes, a missing program, exact bytes both ways, a Mac edit read on Windows, a file made on Windows | Pass, 11 of 11 |
| `cancel --force`: a program that ignores a plain cancel, a child left behind, a killed foreground CLI | Pass, 8 of 8. No process left |
| CLI killed after 3 s, then a new connection | Pass. The command finished and its file came back |
| Owner's impression | Three confirmations on two devices are too many. This led to [D-008](changes.md#subsequent-decisions) |
| Unpair while the PC is off (AT-06) | Not tested |

A pause during a running job or across a Host restart, a Host with a new
identity, GUI programs including their graceful close, two Macs, the Mac app
and a Mac restart were not tried on this pair. Neither was a PC restart with
the build from `main`.
