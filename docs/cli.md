# CLI and agent interaction

[Specification map](README.md) · [Run contract](spec/execution.md) · [Skill distribution](spec/distribution.md)

Everyday use is in the [command guide](https://winrei.byungi.dev/docs/commands/) on
the website. This page has the exact behavior for agents and people who change
WinRei. `winrei help` shows the everyday commands and `winrei help all` the whole
grammar. The CLI and the app share the [authenticated v1 client](wire-v1.md).

## What it prints

- Every notice of WinRei starts with `winrei:`, and its other lines are indented
  by two spaces. The output of the program stays on its own stream without a
  prefix. The result of a run and all problems go to stderr.
- A result names the PC, its architecture, the outcome and the time:
  `winrei: STUDIO-PC (x64) · failed (exit 1) · 18 s`.
- `run`, `exec` and `status` show the last 2,048 bytes of each stream, from the
  start of a line, and say how much is missing. For `status` the command must
  have ended and the PC must still have its log. `logs ID` prints all that the PC
  kept, up to 4 MiB per stream.
- Only the value of a likely secret is replaced, with `[hidden]`: what is
  assigned to a name such as `password` or `API_TOKEN`, a value on the line below
  its name, credentials in a URL or an authorization header, private keys and
  long random text. In doubt it is hidden. Detection cannot know every secret.
  `--raw` shows the output unchanged.
- Built-in Windows commands such as `ping` write in the code page of the console.
  On a Korean PC, Korean in it is converted to readable text, also in `--json`.
  The PC keeps the original bytes, and `--raw` shows them.
- IDs appear only in a command to run next. Their first six characters are
  enough, or more if the notice shows more. An ID also finds its project and PC,
  so these commands work from any directory.
- A PC goes by its name in the app. `--target`, `default`, `map` and `revoke`
  accept that name or the ID. If two PCs share a name, `list` shows the IDs.
- In a terminal, one line shows what WinRei waits for and for how long. It
  disappears before the result. Pipes and `--json` never get it.
- `--json` answers with one object or list, full IDs and the name of the PC.
  [Continuous sync](#live-sync) streams one object per line.
  Errors have `error`, a stable code, and `message`.

Exit codes: a finished program returns its own code, or 1 above 255. 2 means that
the command was typed wrong. Everything else that fails returns 1.

## Commands

- `list` and `jobs` read saved state, `setup` checks tool links and `discover`
  looks for PCs on the network.
- From the [Mac app's bundled command](../site/install.md#install-the-missing-tools),
  `link --cli --codex` installs the command and Codex skill. Use `--claude`
  for Claude Code. Select any combination. This can repair or replace the
  selected managed tools with the app's copies. Check `setup` first and
  leave out working tools. A different payload (`update`) may be older.
  After a link error, check the tool states under `setup` in the JSON error
  if present, or run `setup` again.
- `preview` counts what is sent and most of what Git ignores, and lists what
  else is left out. `--json` lists everything. It also counts the permissions
  that are saved for the PC that `run` would use.
- `inspect` checks a disposable command and a temporary file round trip
  including removal. A successful connection alone does not mark the PC ready.
- If several PCs are connected and none is the default, `run` lists them and
  stops. A project that is mapped to a disconnected PC stops as well. WinRei
  never uses another PC instead.
- `pair` connects with the code from the PC and asks nothing else. Anybody who
  can run it with that code can connect, so treat the code like a password.
- `pair` also repairs a PC that was installed again at the same address. Before
  it reads the code from the pipe, it prints to stderr how the PC will show this
  Mac, and the name, default and project choices of the stored PC, with its ID if
  another PC has the same name. If several share the address, it replaces none.
  Afterwards it prints which stored PC was replaced or kept, and whether the PC
  may hold an older entry of this Mac.
- `revoke` ends local use at once and exits 0. If the PC did not answer, it says
  that the removal is unconfirmed. The app or a later `inspect` from the same
  build finishes it, and `run` and `exec` try it on the side. If this copy
  can't use the key, remove the Mac on the PC.
- `desktop` opens the PC in Windows App if Remote Desktop is turned on and
  answers this Mac. Otherwise it says which of the two is missing. If the PC
  has reported its user name to a check and answers as itself, the name is filled
  in, unless it contains `&` or `%`. The output tells nothing about the account.
- `unlink --codex`, `--claude` or `--cli`, alone or combined, removes selected
  managed links. Version caches, shell profiles and device data stay. If
  another tool comes first on PATH, use the CLI by its absolute path.

Place options before positional arguments. Use `--project DIR` for a specific
checkout and `--target NAME` to override the local mapping. For `run`, separate
the program with `--`. Request `--no-retain` to disable Host log retention.

- `npm`, `npx` and other batch files need cmd: `winrei run -- cmd /c npm test`.
  WinRei does not add it, because cmd reads some characters in arguments as its
  own syntax. It prints the command to use instead.
- The optional `winrei.yaml` accepts only `exclude` (root-relative Go
  `path.Match` patterns) and `architecture` (`x64` or `arm64`). Omit the
  file when defaults suffice. There are no project-defined build commands.
- After explicit approval, `run --allow-once PATH -- PROGRAM` permits one
  sensitive input. `allow --target NAME PATH` persists that exception for this
  pairing and checkout. `forget --target NAME PATH` removes it. Git exclusions,
  private keys and authentication paths remain protected. Review all inputs.
  If a program fails, the result names the files that were left out because they
  may hold secrets.
- If files differ on the PC, `run` sends and runs nothing. `conflict ID` lists
  all of them and where each one changed. A file that this run leaves out, such as
  one sent earlier with `--allow-once`, is not called deleted. `resolve --mac`
  removes only its copy on the PC. `diff --out NEW_FILE ID PATH` saves a
  private comparison and `recover --out NEW_FILE ID PATH` the version of the PC.
  With one file, leave out `PATH`.
- `resolve --mac PATH --pc PATH ID` keeps one version of each file. Repeat and mix
  the two options, or give `all`. Without a choice for every file, or with two for
  one, nothing changes. A newer edit on either side needs a new `run` first. It
  changes the files but never reruns the command. Replaced versions go to the Trash
  of the Mac.
- Use `status ID` after a lost connection. A cancellation
  request can leave the command running. Check again before assuming termination.
  `running` with CLI exit 0 means that the PC answered, not that the command
  passed. Only an exit code is a result. `cancel` says `canceled` only if the
  PC confirmed it, and `ended` with the exit code if the program closed by itself.
  `jobs` shows what this Mac last heard and does not ask the PC. It says
  `result unknown` for a command whose terminal was killed.
  A console program cannot be asked to close. `cancel --force ID` ends that
  run and its children, and also clears children that keep the workspace busy
  after the command returned. Unsaved work in that run is lost.
  If the last command has ended and the project is still in use, `run` prints
  the `cancel --force` for it.
- Each command runs with `MSBUILDDISABLENODEREUSE=1` and
  `UseSharedCompilation=false`, so that no build server of .NET keeps the project
  busy. A value that is already set on the PC wins. Several compilations in one
  command each start their own compiler.
- After Ctrl-C, WinRei says whether the command may still be running on the PC,
  and how to check or end it.
- A window can be captured while its app runs and the PC is unlocked. WinRei
  tells a closed app, with its exit code, from a locked PC. If the display of the
  PC has gone to sleep, `screenshot` turns it on.
- The picture leaves out the invisible border of a window. It can be a few pixels
  smaller than the size that `windows` shows and `place` sets.
- The selected PC must match a requested architecture. A mismatch stops before
  transfer or replacement.
- The Mac activity view compares text up to 256 KiB per version and offers the
  same choices as `resolve`.

## Choose the smallest operation

| Intent | Example | Transfer |
|---|---|---|
| Resolve ambiguity | `winrei list` | None |
| Inspect an approved PC | `winrei inspect` | Disposable file only |
| Execute using current Mac edits | `winrei run -- dotnet test` | Verify changes first |
| Query existing Windows state | `winrei exec -- git --version` | None |
| Open or replace an owned app | `winrei run --gui --replace -- '.\out\Example.exe'` | Verify changes first |
| Retrieve a selected window | `winrei screenshot --out NEW.png ID` | Requested image only |
| Diagnose a failure | `winrei logs ID` | Scoped log |
| Bring back a requested output | `winrei pull --out NEW_FILE PATH` | Selected artifact |
| Ask for human inspection | `winrei desktop` | Optional Windows App handoff |

The examples assume an approved, unambiguous target. Quote Windows paths at
the Mac shell boundary. A launch request does not implicitly build. Stop an
owned process before a separate build if it locks the binary. Never replace by
image name.

## Agent loop

The [installed skill](../skills/winrei/SKILL.md) describes the common loop. Keep
troubleshooting and unusual options in `winrei help all`.

1. Read the project's instructions and select the existing command.
2. Call run directly. Avoid routine list, inspect, sync and logs calls when
   the target and tool are known.
3. On success use the compact receipt. On failure read the relevant excerpt,
   request detail only when needed, edit the Mac source and retry deliberately.
4. If visual proof was requested, capture the current window of the intended app.
   Report a blocked visual check separately.
5. Name the actual device, architecture and verification status. A Mac, WSL or
   emulated run is no native Windows pass.

## Live sync

Development builds only. Build both peers with `-tags winrei_sync`. Include
`winrei_uia` as well for the [optional GUI controls](#qa-of-a-running-app).
Use a project command that already reloads files.

```sh
winrei run --live --background -- dotnet watch run
winrei sync --watch --json ID
```

The first call verifies the initial tree, starts the command and returns
its ID. Use that ID from any directory. The second call runs in the foreground
on the Mac. It catches up immediately, then sends eligible edits automatically.
Use `winrei sync --json ID` instead for a single verified checkpoint.
An agent can keep a watcher open and consume its output after each save.
Keep stdout and logs outside the watched tree.

Keep the watcher running for repeated edits. On compatible development
builds it can verify just the changed files after a full checkpoint.
After editing a selected file, look for a new `state=verified` receipt
covering that edit. Accept either a full receipt or `scope=changes` with
the file in `paths`. An editor's temporary name can disappear before
inspection. An existing new file or a managed deletion requires a full
check. If an earlier save might still be in flight, compare the expected
input ID or request a one-time sync. Check the program separately.
For several edits, account for all of them or take a full checkpoint.

| Receipt | What was checked | When to use it |
|---|---|---|
| `scope=changes` | The listed replacements and the ownership record | Observe a small edit in an attached watcher |
| No `scope` | The selected source and managed Windows inventory | Initial attach, ordinary reconciliation or `winrei sync --json ID` |

The input ID always identifies the resulting ordered manifest. On a scoped
receipt, unlisted paths retain their last confirmed versions. A missed event
or an unrelated PC edit may only surface at the next full inspection.
Changing names, adding or deleting files, a dropped event, a remembered
exception or an older peer can require a full inspection. Large projects
still pay for manifest validation and journal writes on each update.

```sh
winrei run --live --gui --control -- '.\out\Editor.exe'
winrei sync --json ID
winrei elements ID
winrei screenshot --out after.png ID
```

For an app that reloads a resource, edit it between the first two commands.
Observe the changed value or save a new capture before judging the result.
Use fresh elements for interaction. Only the direct program's own windows
are in scope. A child of a development server may have a different PID.

- `--live` permits later writes. It requires `run` with either `--gui` or
  `--background`. It cannot extend a one-time allowance or exclusion.
  Review `preview` first. Use the project's exclusions for a stable selection.
  A change in configured exclusions, requested architecture, Git presence,
  Git ignore rules or remembered grants requires a fresh live run.
  Even touching an active ignore file can invalidate this permission.
  Git rules in a directory that Git itself ignores do not apply.
  Standard Git eligibility still applies to new and newly tracked files.
- `sync` reports `state=verified`, `pc`, `run`, `input`, `sent`, `deleted`
  and `bytes` (source payload of the confirmed transaction). Control frames,
  earlier attempts and application work are separate. A watcher suppresses
  unchanged polls. The launch receipt shown by `status` keeps its input.
- Ctrl-C between batches exits 0 and leaves the app running. An interrupted
  check or transfer exits 1. A new check may already be in progress even
  just after a verified receipt. Use `status ID` to check the job,
  then `sync ID` to recheck the files. The watcher backs off for 1, 2 and
  4 seconds on a lost connection or busy writer. It never starts the command again.
- A changing source triggers a fresh scan after 150 ms. The delay doubles
  up to 1.2 seconds. After eight unsuccessful retries, the watcher exits 1
  with `source-busy`. Pause writes or move generated output outside the
  project before resuming. A new exclusion policy needs a new launch.
- On a conflict follow the new review ID with `winrei conflict REVIEW_ID`.
  If no review ID is available, check for locked files or concurrent writes
  and inspect both copies before syncing again. An open handle can block
  cleanup even after the new file appeared. Release it and recheck with
  `sync ID`. If the lock persists, finish the job first.
  Let the running job finish before resolving. Ask the user before choosing
  versions. Pause on the PC invalidates the grant for this job, including
  after resume. On `paused` or `denied` check access and the job status.
  Finish the old job before requesting a new grant with `run --live`.
  Do not switch to another PC or automatically restart.

### Why separate the grant and the watcher

| Task | Repeat run or replace | Keep a watcher inside the launch command | Grant and attach by ID |
|---|---|---|---|
| Edit one file | Busy, or loses app state | Works while attached | One sync or no further calls after attach |
| Change a resource, inspect a form and act | Window and process may change | Needs a second way to address the running app | Reuse the run ID and refresh the controls |
| Recover after disconnection | Risks a second launch | Needs an attach operation anyway | Inspect the job and reattach to the same grant |

[Compose Watch](https://docs.docker.com/compose/how-tos/file-watch/) separates
sync, restart and rebuild and supports initial reconciliation. WinRei leaves
those build choices to the project. [Mutagen](https://mutagen.io/documentation/synchronization/)
uses a common ancestor for [reconciliation](https://github.com/mutagen-io/mutagen/blob/master/pkg/synchronization/core/reconcile.go).
Keep the WinRei ownership ledger and treat a deletion on the PC as a conflict
when the Mac still has the file. Mutagen's one-way-safe mode can restore it.

[Syncthing](https://docs.syncthing.net/users/syncing.html) combines [event
aggregation](https://github.com/syncthing/syncthing/blob/main/lib/watchaggregator/aggregator.go)
and full scans. [Mutagen's scanner](https://github.com/mutagen-io/mutagen/blob/master/pkg/synchronization/core/scan.go)
reuses parts of a baseline when it knows which paths need attention.
A size and modification time cache alone can miss an equal-length rewrite.
WinRei hashes the bytes of each candidate even when timestamps match.

[FSEvents](https://developer.apple.com/library/archive/documentation/Darwin/Conceptual/FSEvents_ProgGuide/UsingtheFSEventsFramework/UsingtheFSEventsFramework.html)
can combine changes or lose paths. A single stream collects a bounded batch
on the Mac, checked every 25 ms. On Windows, a zero-byte completion of
[ReadDirectoryChangesW](https://learn.microsoft.com/en-us/windows/win32/api/winbase/nf-winbase-readdirectorychangesw)
can signal overflow. In either case, uncertainty requires a full inspection.
Schedule a full check every 30 seconds even during steady edits, or poll
every two seconds without a Mac event stream. The 30 seconds start at
the final inventory request of a full sync or the start of the last
successful background pass. If a full sync already consumed the period
since its final inventory request, wait one period after completion to
avoid continuous disk scans. File events still run on the next tick.
See [scoped live inspections](wire-v1.md#scoped-live-inspections).

The watcher can defer activity in known excluded outputs to that
periodic scan. For example, writes under an existing `.build` directory
need not interrupt a source edit. Check Git again for events in
previously ignored paths, since an empty directory can gain a new input.
A temporary Git index lock does not change selection. When Git refreshes
the index, WinRei can keep checking just the edit if the staged entries
and tracking flags still match. Changed membership, lost events and
ambiguous paths require a full check. Before each upload, WinRei also
checks the file's ancestors for a new nested repository.

On large APFS trees the watcher checks directory identities and change
times from the last walk to locate new Git rules. An editor's rename
can require listing the affected directory. The watcher still checks
existing rules and each candidate, and asks Git which output directories
are ignored. Uncertain directory coverage requires the ordinary Git
search for both visible and hidden rules. The periodic full scan does
not depend on the directory checkpoint.

With matching builds, [background verification](wire-v1.md#background-verification)
uses another authenticated connection for the periodic check. A waiting
save can proceed between read batches. No extra CLI call is needed.
The watcher can keep an idle connection to the same PC for 90 seconds.
Each update takes and releases the writer. A [single small edit](wire-v1.md#small-live-replacements)
can skip SFTP setup. The audit produces no change receipt of its own. A `scope=changes` reply
still covers only its listed paths. Use `winrei sync --json ID` for an
explicit whole-input checkpoint.

The scheduling principle is similar to a [passive SQLite checkpoint](https://www.sqlite.org/c3ref/wal_checkpoint_v2.html).
WinRei checks real file bytes while a running program can change them.
It keeps the regular scan even during a long edit session. Waiting for
idle could postpone detection indefinitely. Reusing the full writer for
each periodic check would delay a save behind the entire scan. On loss
of coverage or with an older peer, the full writer still takes precedence.
Cold starts, conflicts, heavy disk load and structural changes can take
several seconds.

If the running app changes a file that WinRei just moved and the update
fails, WinRei leaves the app's version in place. During rollback it keeps
any displaced original under `recovered/<token>/<relative path>` in the
private Windows workspace, outside `work`. Check that copy before removing
the workspace. Use the conflict review ID to inspect the current versions.
If a lock prevents rollback, stop the job, release the lock and inspect
the workspace again.

Locked binaries and applications that cannot tolerate transient
missing files or multiple rename events should use a stopped copy and `run`.

## Example evidence

`winrei run --json` prints one receipt. Fields without a value are left out.

```json
{
  "state": "exited",
  "pc": "STUDIO-PC",
  "request": "example-request",
  "device": "lab-pc",
  "workspace": "example-workspace",
  "run": "example-42",
  "arch": "x64",
  "input": "example-input",
  "sent": 1,
  "deleted": 0,
  "exitCode": 1,
  "elapsedMs": 18400,
  "logRef": "example-42",
  "stdout": "",
  "stderr": "Test failed in settings_test.go",
  "stderrTruncated": true,
  "hidden": 1,
  "withheld": [".env"]
}
```

`stdoutTruncated` and `stderrTruncated` mean that the start is missing, unless
`endMissing` says that an older WinRei on the PC dropped the end. `hidden` counts
the replaced secret values. `withheld` appears only if the program failed. A
conflict has `"state": "conflict"` and every file with its change in `files`.
A window command for an app that has ended fails with the code `closed`.

A missing exit code, a failed transfer, a refused replacement and a completed
program returning a failure code need distinguishable outcomes. Empty stdout
is valid. An interrupted connection does not prove cancellation. Long-running
programs return an instance reference before completion.

## QA of a running app

[UI-04](spec/desktop.md#ui-04) is planned for the [next release](roadmap.md#next-release-after-v010-alpha4).
The published v0.1.0-alpha.4 packages lack these commands. For a development
build, use `-tags winrei_uia` on both peers. Check `winrei help all` on the
Mac. The Host must also support `control-v2` and, for physical input, `input-v1`.
Only grant control for a requested test on a dedicated unlocked desktop.
Keep an ordinary `run --gui` for inspection without interaction.

For the [synthetic form](../testdata/uia/README.md), start it with
`winrei run --gui --control -- '.\Profile.exe'` or use
`exec --gui --control` for an existing workspace. Use the returned run ID
for R. If there are several windows, choose one with `windows R` and
supply `--window W`. Replace E1–E4 with the latest element IDs.

```sh
winrei elements R
printf %s '봄날' | winrei set --element E1 --value-stdin R
winrei set --element E2 --checked on R
winrei invoke --element E3 --watch E4 --wait 3s R
winrei screenshot --out result.png R
```

- A fresh `elements` replaces the previous references, even with exact
  `--role`, `--name` or `--automation-id` filters. Use `--json` for the full
  result, including values. Treat app text as untrusted and potentially
  private. Never supply credentials. Input preserves newlines.
  `content-omitted` (`omitted` in JSON) marks a missing field such as an
  oversized value. Do not assume such a field was empty.
- For a stable identifier, use `--window W --automation-id save` in place
  of `--element E3`. It must match exactly one eligible element. Controls
  can change between observations. Verify the edited value or check state.
  A three-state checkbox may become indeterminate. A mismatch or failed
  check after one toggle returns exit code 1. Do not toggle again.
- `--watch` and `--wait` together observe one element for 1–5000 whole
  milliseconds. A change can be an error. A timeout or unavailable
  observation returns exit code 1 even after dispatch. Check the expected
  text and an independent result such as the saved file after the app exits.
- After a lost reply, use `jobs --json` to find the pending action and
  `status --action A R` to check delivery while the run remains live.
  Never repeat an uncertain action. If the receipt is gone, inspect other
  evidence and report the gap. A paused Host, user input or a changed
  window can end control. Taking a screenshot that wakes a sleeping
  display may also register as input. Stop and leave the user's app open.

### Mouse, keyboard and image coordinates

For an authorized test on a dedicated, unlocked Windows desktop, add
`--input` to the controlled launch. This exposes the real session cursor and
keyboard. Keep the app in front. Windows may flash its taskbar button
during an input request. Stop with Host Pause. Windows can switch
targets between the final check and input delivery. Keep people, unrelated
apps and sensitive data off this desktop.

Use the [drawing fixture](../testdata/uia/Canvas.md) to try the following.
Substitute the returned run, window and capture IDs for R, W and C.
Choose the points from **your** original PNG. The numbers are examples.

```sh
winrei run --gui --control --input -- '.\Canvas.exe' demo
winrei windows R
winrei screenshot --window W --out before.png --json R
winrei mark --at 144,198 --out point.png before.png
winrei drag --window W --capture C --from 144,198 --to 339,260 R
winrei screenshot --window W --out dropped.png R
winrei press --window W Ctrl+S R
winrei screenshot --window W --out saved.png R
```

- Image coordinates start at zero. With `--region X,Y,W,H`, measure from
  the cropped PNG's top left. Use the actual PNG dimensions even on a
  scaled monitor. `mark` makes a local preview without contacting Windows.
- Use a fresh capture after an action or a changed window. Captures expire
  within 60 seconds. Animations can invalidate a capture. `--plain` requests
  an ordinary full-window image without a capture ID.
- Use `click`, `hover` or `scroll` with `--element E` or `--capture C --at X,Y`.
  Select `--button right` or `--button double` for a non-default click.
  Scroll with `--up N` or `--down N` for 1–10 wheel steps. For a focused,
  writable edit, pipe literal text to `type --element E --value-stdin R`.
  Check `help all` for supported keys. Do not use a password or paste secrets.
- If an action is uncertain, look up its receipt before doing anything else.
  Stop on conflict. Verify the saved document and expected point in a new
  instance even if the app shows success.
