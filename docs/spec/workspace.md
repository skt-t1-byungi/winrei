# Source and workspace ownership

[Specification map](../README.md) · [Release plan](../roadmap.md) · [Checks](../acceptance.md)

The Mac owns the alpha source tree. Windows receives an isolated, reusable execution copy. The user's checkout and staging area stay intact.

## WS-01

**Open any project** · Alpha

Run from a new folder without Git, an initial commit, a push, a WinRei init
command or a configuration file. Resolve the intended project root before
sending anything. Reuse a dedicated workspace for the approved source and
target. Distinct checkouts, worktrees, Macs and devices must not overwrite
each other. Ask only for genuine ambiguity, unusual scope or sensitive inputs.

An optional winrei.yaml can describe transfer exclusions or desired architecture.
Keep mappings, credentials and remote paths in local user settings. No build,
test or run recipes in project configuration. Reading configuration has no
remote side effects. Respect explicit user requests without creating a second
repository trust system.

## WS-02

**Select the source set** · Alpha

Proposed defaults for the Q66 and Q68 scope checks follow. Validate them with
real projects before freezing the selection rules.

In Git projects include tracked working files and eligible new files, including
uncommitted edits. Use Git ignore policy for untracked paths. Exclude Git
metadata, platform dependencies, generated outputs and local secrets by default.
Use safe defaults and explicit exclusions for non-Git projects. A tracked secret
still needs protection. Expose why a path was excluded. Do not assume every
directory named build or bin is disposable.

Never follow an escaping link, junction or traversal into an unrelated path.
Detect names that collide or cannot be represented on Windows before replacing
files. Preserve source bytes. Flag missing prerequisites instead of silently
testing a different tree.

## WS-03

**Handle sensitive inputs** · Alpha

Default to withholding local environment files, private keys and secret
material. If the command then fails, name the withheld files with its result. Let users supply configuration on Windows, permit a specific required
input once or remember a narrowly scoped project/device exception. Never prompt
with secret values or send them through model context. Keep authentication
material outside source transfer. Explicit permission cannot silently expand
to a new device.

## WS-04

**Sync before execution** · Alpha

By default, one run request resolves the target, locks the workspace, prepares
and verifies the input, executes and returns the result. Send only needed file
contents on repeat runs. Correctness must cover rapid, same-size edits. Size
and timestamp alone are insufficient evidence.

On interruption, partial transfer or detected source mutation during transfer,
reconcile and verify before launch or report a clear failure. Do not build a
known mixed or stale tree. Preserve the accepted input identity with the run.
No requirement to make a complete fresh copy on every invocation.

## WS-05

**Protect Windows changes** · Alpha

Track ownership of transferred sources. Retire deleted source files only when
the remote copy belongs to WinRei and has no conflicting edits. Preserve
Windows-only files, SDK installations, dependencies and build caches. Never
blindly mirror-delete a shared tree.

When Windows edits a managed source, stop before overwriting. Send and run
nothing. Name every file and where it changed. The user then keeps the Mac or
the PC version of each file, in the app or with **winrei resolve**. No implicit
two-way merge, and no default choice.

- Nothing changes until every file has a choice. Apply all of them at once. If
  either side changed since the conflict was reported, stop and report it again.
- Put every version that would disappear, from either side, into one folder in
  the Trash of this Mac first. If that fails, replace nothing. Say where it is.
- A file that is missing on one side is created again or deleted on the other.
  Files that are not text or larger than 256 KiB get the same two choices, with
  their sizes instead of a comparison.
- A file that WinRei did not send stays protected from every automatic change.
  Only an explicit choice for exactly that reviewed file may replace one.
- After the choice the next run accepts the file. Never rerun the command.

A missing managed workspace may be recreated after checking identity and scope.

## WS-06

**Prevent competing writes** · Alpha

Serialize conflicting work within a workspace. Allow independent projects
and isolated copies to run concurrently. Do not infer lock safety by parsing
build-system semantics. Long-lived apps need explicit lifecycle control so
their continued existence does not silently authorize an overwrite.

## WS-07

**Watch mode and remote originals** · [Next release](../roadmap.md#next-release-after-v010-alpha4) live sync · Later Windows originals

**Mac originals.** A person or agent may grant a
background or GUI job permission to receive source updates. Bind that
permission to the direct process, launch, pairing and access generation.
Only an explicit [sync request](../cli.md#live-sync) uses it. One request
can check once or keep watching. Stopping the watcher leaves the job alone.
Keep the launch input ID immutable. Report each verified update separately.

Keep WS-01–06 in force. Reserve a single writer while the job retains its
lock. Recheck source selection, hashes, permissions and the PC inventory.
Never infer deletion from a missed event. Stop on conflicting PC edits,
an excluded managed path, an attempt to retire the whole input or a changed
project selection policy. Preserve both copies for review. A missing reply
requires fresh inspection. Never launch, replace or restart as part of sync.

After a full checkpoint an attached watcher may verify replacements
at known paths. Check each preimage and installed version by content,
preserve the complete ownership ledger and label the verified paths.
This scoped result cannot authorize a launch or certify other paths.
Treat notifications as hints. Inspect the whole managed set periodically,
on explicit one-time sync and after loss of coverage. An unrelated edit
missed by the watcher can be detected at that next full check.

During periodic verification, let ordinary replacements proceed between
read batches. Give a waiting commit priority and retain a single writer.
Keep the check bound to one job, grant and uninterrupted observation.
A concurrent commit can advance the expected version only after its own
content and ownership checks. Recheck differences against the latest
input. An older scan never supplies upload bytes, restores a checkpoint
or grants permission to delete. On uncertainty, reconcile under the writer
reservation before relying on the observation again.

The application may see intermediate states during moves or rollback.
Use a program that tolerates this and checks for stable input. Transfer
completion alone does not establish readiness or successful hot reload.

**Windows originals, deferred.** A Windows-original project uses the
same execution and collection paths without Mac mirroring, ownership cleanup
or forced Git setup. Keep it explicitly distinct from managed copies.
