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
material. Let users supply configuration on Windows, permit a specific required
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

When Windows edits a managed source, stop before overwriting. Offer a diff,
bring back the selected changes or use the Mac version by explicit choice.
Protect newer Mac edits on retrieval. No implicit two-way merge. A missing
managed workspace may be recreated after checking identity and scope.

## WS-06

**Prevent competing writes** · Alpha

Serialize conflicting work within a workspace. Allow independent projects
and isolated copies to run concurrently. Do not infer lock safety by parsing
build-system semantics. Long-lived apps need explicit lifecycle control so
their continued existence does not silently authorize an overwrite.

## WS-07

**Watch mode and remote originals** · Later

Offer opt-in live transfer for watchers and hot reload. Transfer completion
does not prove application readiness. A Windows-original project uses the
same execution and collection paths without Mac mirroring, ownership cleanup
or forced Git setup. Keep it explicitly distinct from managed copies.
