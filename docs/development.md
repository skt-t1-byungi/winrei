# Parallel development

[Roadmap](roadmap.md) · [Shared contracts](contracts.md) · [Acceptance checks](acceptance.md)

Two agents can implement one behavior at the same time. Each machine has its
own clone, toolchain and short-lived task branch. Either Claude Code or Codex
can take either role. GitHub carries the handoff between sessions. **Only the
designated integrator working from the Mac merges into main.**

This workflow is for developing WinRei itself. End users do not have to push
their own projects to GitHub to run them on Windows.

## 1. Choose a task and owner

Use the [platform task template](../.github/ISSUE_TEMPLATE/platform-task.md).
Link sibling work through the same requirement IDs, contract revision and
checkpoint. A new owner should understand what remains without reading either
agent's chat. Assign one writer per file for the task.

| Owner | Responsibility | Planned paths |
|---|---|---|
| Mac client | CLI, Mac app, target selection, sync client, evidence retrieval, operational skill and DMG | `cmd/winrei/`, `cmd/winrei-app/`, `internal/client/`, `internal/devices/`, `internal/workspace/`, `internal/activity/`, `internal/setup/`, `internal/macui/`, `internal/localfs/`, `skills/`, `packaging/macos/` |
| Windows Host | Native execution, Host authorization, interactive session, capture and EXE | `cmd/winrei-host/`, `internal/host/`, `internal/platform/windows/`, `packaging/windows/` |
| Mac integrator | Shared types, transport conventions, design, fixtures, dependency files and cross-platform review | `internal/contract/`, `internal/transport/`, `internal/design/`, `testdata/`, `go.mod`, `go.sum` |

These paths describe planned ownership. Create directories only as needed.
Tests beside owned code follow that owner. Assign shared documentation edits
explicitly. For a new Windows dependency, send the module, version, reason and
compatibility findings to Mac for a small shared change. Keep local experiment
files out of the feature PR.

### Mac preview

Use Apple Silicon, Go 1.27.5, Xcode command-line tools, Python 3.11 or newer
and Git. The Python that comes with the tools is older. The app
bundles the CLI and the [operational skill](../skills/winrei/SKILL.md).
Build in a private directory outside your checkout.

```sh
packaging/macos/check.sh
go run ./cmd/winrei preview
out=$(mktemp -d)
packaging/macos/build.sh "$out/package"
packaging/macos/verify.sh "$out/package/WinRei.dmg"
open "$out/package/WinRei.dmg"
```

The local image defaults to ad hoc signatures. See the [Mac signing guide](../packaging/macos/README.md)
for Developer ID builds and the disposable Keychain test, and
[Prepare an alpha](../packaging/README.md) for signed and notarized installers.
Open the app for per-user setup. Review the
selected tools, then install them. Healthy installations show their status.
Reinstall is offered for missing or unusable managed components. Check
unexpected paths in Finder before deciding how to handle existing files.
The CLI link is `~/.local/bin/winrei`. If your
shell omits that directory from PATH, use the full path. The installer keeps
shell profiles intact. A GUI launched by Finder may have a different PATH.

- With the image mounted, set `WINREI_TEST_RESOURCES` to the absolute path
  of `WinRei.app/Contents/Resources` on the volume and run
  `go test -count=1 -v ./internal/setup` to check CLI and skill installation
  under a temporary home. The shell test supplies the install directory on PATH.
- Run `WINREI_TEST_BONJOUR=1 go test -count=1 -v ./internal/devices` for the
  local discovery check. The proposed Bonjour service is `_winrei._tcp`.
  Discovery alone gives no authority.
- Follow the [view QA guide](../internal/macui/README.md) for scenes in all five languages.
  The `e2e` tag uses synthetic data. The normal app reads local device
  and job metadata and asks a ready PC about running jobs. The rest of its
  menu reflects the last saved observations.
- `go test -v ./cmd/winrei` exercises the client against an in-process peer.
  The CLI and GUI share the [v1 client](../internal/client/remote.go). The
  production app contains no test credential, approval shortcut or simulated Host.
- The DMG verifier mounts a read-only local image, checks signatures, resources
  and architecture, and tests install, upgrade and selective unlink in temporary
  homes. If it reports a busy resource, retry with a fresh output directory
  under `/private/tmp`, outside any synced folder.

### Shared and transport checks

Go skips `testdata` in `./...`, so name the [three projects](../testdata/projects/README.md)
explicitly. The [Mac workflow](../.github/workflows/mac.yml) includes them. The
[Windows contract job](../.github/workflows/contract.yml) runs the contract and
transport packages, with the same [v1 transcript](../testdata/phase1/control.jsonl).

```sh
go test -mod=readonly -count=1 -v ./internal/contract/... ./internal/transport/...
go test -mod=readonly -count=1 -v ./testdata/projects
go test -race -count=3 -shuffle=on ./internal/transport/sshwire ./internal/devices ./internal/client ./cmd/winrei
go test -run '^$' -bench BenchmarkWorkspace -benchmem -benchtime 1x -count 5 ./internal/workspace
go test -run '^$' -bench BenchmarkLoopback -benchmem -count=5 ./internal/transport/sshwire
```

The SSH tests use disposable Ed25519 identities on loopback and a restricted
object peer. The client tests script control responses, lost replies, changed
approvals and scoped results. None of them replaces a native Host test, and a
loopback on one PC cannot close a paired acceptance check.

The workspace benchmark uses 1,000 synthetic 1 KiB files and a fresh filesystem
peer per trial. An unchanged repeat must send zero source payloads and one
same-size edit must send one. The transport benchmark reuses a connection.
Report both separately from the LAN targets in [acceptance](acceptance.md#performance-targets).

For a combined QA checkout, record both heads, preserve the original
manifest order for InputID and compare returned inventories by path. Use
both subsystems on one SSH connection and close each object explicitly.
Test positive and nonzero exits, launch failure, interrupted response and
request lookup. Verify no second launch. In an interactive session, list,
place and capture the exact window again after reconnect. Use a separate test
instance, never the active Host, and keep synthetic approvals out of
distribution builds.

### Build tags

Two features sit behind a tag. The packaging scripts set both for the Mac CLI, the
Mac app and the Host. A plain `go build` leaves them out.

| Tag | Adds | Native checks on Windows |
|---|---|---|
| `winrei_uia` | [Control of a running app](cli.md#qa-of-a-running-app), UI-04 | [Elements](../testdata/uia/README.md), [mouse and keyboard](../testdata/uia/Canvas.md) |
| `winrei_sync` | [Live sync](cli.md#live-sync), WS-07 | `TestLiveSync…` in `internal/host`, [live edits](acceptance.md#live-edits) |

Use both tags to build or test what the installers contain.

```sh
go vet -tags winrei_sync,winrei_uia ./... ./testdata/projects ./testdata/uia
go test -tags winrei_sync,winrei_uia ./... ./testdata/projects ./testdata/uia
go build -tags winrei_sync,winrei_uia -o "$(mktemp -d)/winrei" ./cmd/winrei
```

The Mac and Windows checks, also those of a release, test with the tags and vet
without them too. Checks that open a window or move the mouse of the PC need
a person who starts them.

### MyGo tooling

The [MyGo skill](../.claude/skills/mygo-skills/SKILL.md) guides WinRei
development. Keep it out of the [end-user skill](spec/distribution.md#pkg-03).
The separate [tool module](../tools/mygo/go.mod) pins the MyGo CLI so reading
its guides leaves the shared Go module untouched. Run from the repository root.

```sh
go -C tools/mygo tool mygo skills
go -C tools/mygo tool mygo skills get maintenance
```

Choose `maintenance` for UI development and upgrades, `native-modules` for
platform bridges or `automation` for inspecting a running WinRei app.
Exercise view state with `ui.NewTester`. Check the real menu bar, tray,
input methods and accessibility on their respective platforms.

The Mac integrator keeps the CLI and GUI dependency versions aligned.
When upgrading, update the tool module and run
`go -C tools/mygo tool mygo install-skills ../..` to refresh the official
loader. Check both agent paths and review the generated changes. Codex
uses the `.agents/skills` directory link. If a Windows checkout materializes
the link as text, follow the direct skill path in [AGENTS.md](../AGENTS.md).

## 2. Branch from the agreed base

Fetch before starting. Use a clean clone or separate worktree and preserve
any existing edits. Both examples run in the repository root. Choose one
branch per task and replace the example name.

```sh
git fetch origin
git status --short --branch
git switch --no-track -c feat/windows-run-result origin/main
git rev-parse HEAD
```

A Mac counterpart might use `feat/mac-run-result`. Use `docs/` or `fix/`
for smaller changes. Record the base SHA and shared revision. Avoid permanent
platform branches and never synchronize two live Git checkouts with WinRei.

## 3. Work independently

- Mac exercises the client against a fake Host. Windows feeds the same cases
  into its native implementation. Keep test doubles local to each side.
- Record the OS, architecture, session state and exact tested commit.
  Run the relevant Go package tests on the owning OS and
  include exact commands. Mark anything that could not run as blocked or skipped.
- If the interface is missing or ambiguous, follow [contract changes](contracts.md).
  Continue unrelated work while the integrator resolves the shared decision.
- When sharing one Windows PC, agree on separate test workspaces and schedule
  interactive checks so the agents do not take control of the same desktop.
  Never replace the Host maintaining the current development connection.

## 4. Hand off through a pull request

Review the diff and stage only the intended files. Once committed, publish the
task branch with `git push -u origin HEAD`. Open a PR targeting `main`. Use
the [PR template](../.github/pull_request_template.md) for both platforms.

Include the linked task, sibling PR, base and tested SHAs, shared revision,
native checks, limitations and a short way to reproduce the result. Use
synthetic inputs and redact artifacts. Windows stops after handoff or responds
to review on its own branch. Never push to main, merge PRs or enable auto-merge
from Windows.

## 5. Integrate on Mac

**Merge into `main` after review and automated checks. Verify the
merged build on real devices afterwards.** Keep pending device checks on
the linked issue so they survive the merge.

1. Review the implementation, dependencies and contract against current
   `main`. Check the relevant results on each affected platform. The
   [Mac and Windows workflows](../packaging/README.md#run) run only on demand.
   For coupled changes, test the combined source in an independent checkout.
   Record the tested heads and revision. Retest affected behavior if the
   base, code or contract changes. For docs only, check links, IDs, templates
   and scope.
2. Once the relevant checks pass, merge compatible PRs in dependency order.
   Keep each revision usable. If neither half is safe alone, merge one
   reviewed combined PR and link it from the superseded PRs. Verify the
   resulting `main` tree against the tested source.
3. For changes that need a [physical check](first-pair.md#open-checks), run the
   relevant [acceptance cases](acceptance.md) on the merged revision with
   the required device approvals. Record the build, environment, commands
   and results on the issue. Leave blocked or skipped checks open.
4. If a device check fails, record a redacted reproduction and open a
   follow-up PR linked to the issue. After merging the fix, repeat the
   affected check and record the result.

A merge alone closes no acceptance case or phase. A release needs the
[release gates](acceptance.md#release-gates) or a recorded gap, and the approval of
the owner.
