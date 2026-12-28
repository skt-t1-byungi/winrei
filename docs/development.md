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
| Mac client | CLI, Mac app, target selection, sync client, evidence retrieval, operational skill and DMG | `cmd/winrei/`, `cmd/winrei-app/`, `internal/client/`, `internal/devices/`, `internal/workspace/`, `internal/activity/`, `internal/setup/`, `internal/macui/`, `internal/projectpath/`, `skills/`, `packaging/macos/` |
| Windows Host | Native execution, Host authorization, interactive session, capture and EXE | `cmd/winrei-host/`, `internal/host/`, `internal/platform/windows/`, `packaging/windows/` |
| Mac integrator | Shared types, transport conventions, fixtures, dependency files and cross-platform review | `internal/contract/`, `internal/transport/`, `testdata/`, `go.mod`, `go.sum` |

These paths describe planned ownership. Create directories only as needed.
Tests beside owned code follow that owner. Assign shared documentation edits
explicitly. For a new Windows dependency, send the module, version, reason and
compatibility findings to Mac for a small shared change. Keep local experiment
files out of the feature PR.

### Mac preview

Use Apple Silicon, Go 1.27.5, Xcode command-line tools and Git. The DMG
builder also uses `rsvg-convert` from librsvg for the icon. These are build
dependencies. The app bundles the CLI and the [operational skill](../skills/winrei/SKILL.md).
Build in a private directory outside your checkout.

```sh
go mod verify
go vet ./...
go -C tools/mygo tool mygo vet ../../internal/macui
go test -race -shuffle=on ./...
go run ./cmd/winrei preview
out=$(mktemp -d)
packaging/macos/build.sh "$out/package"
packaging/macos/verify.sh "$out/package/WinRei.dmg"
open "$out/package/WinRei.dmg"
```

The local image uses ad hoc code signatures. Developer ID, notarization and
release validation remain open. Open the app for per-user setup. Review the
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
- Follow the [view QA guide](../internal/macui/README.md) for bilingual scenes.
  The preview tag uses synthetic data. The normal app reads local device
  and job metadata. Its menu reflects the last saved observations.
- `go test -v ./cmd/winrei` exercises the client against an in-process peer.
  The CLI and GUI share the [v1 client](../internal/client/remote.go).
  A fresh install cannot enroll yet. The production app contains no test
  credential bootstrap, approval shortcut or simulated Host.

### Phase 1 local checks

Run the [three projects](../testdata/projects/README.md) explicitly because
Go skips `testdata` in `./...`. The [Mac workflow](../.github/workflows/mac.yml)
includes the local project checks. Real-pair commands require a separately
approved test device and reviewed Host adapter.

```sh
go test -mod=readonly -count=1 -v ./internal/contract/...
go test -mod=readonly -count=1 -v ./testdata/projects
go test -mod=readonly -count=1 -v -run TestStreamRoundTrip ./cmd/winrei
go test -run '^$' -bench BenchmarkWorkspace -benchmem -benchtime 1x -count 5 ./internal/workspace
```

Run the first command unchanged on Windows too. The [Windows contract job](../.github/workflows/contract.yml)
and Mac preview job check the same [v1 transcript](../testdata/phase1/control.jsonl).
Record both tested heads in the [first physical connection task](first-pair.md).
These tests exercise the contract only. They do not enable transport or replace native Host tests.

The benchmark uses 1,000 synthetic 1 KiB files. The preview checks the Mac
selection. Each sync trial seeds a fresh filesystem peer before timing.
An unchanged repeat must send zero source payloads. One same-size edit
must send one. The timed path includes the peer's independent reads and the
Mac recheck. Report local timings separately from the LAN target in
[acceptance](acceptance.md#performance-targets).

The DMG verifier mounts a read-only local image, checks signatures, resources
and architecture, and tests install, upgrade and selective unlink in temporary
homes. Build into a fresh local directory outside a synced folder. If image
verification reports a busy resource, retry with a fresh output directory
under `/private/tmp`.

### Local adapter checks

The [agreed v1 revision](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7917675913)
is `7a9e832233e1ed9b9fd0131a55be77b452186094`. For CON-01–06, WS-04–06,
RUN-01–05 and UI-01–03, test the codec, transport and client separately.

```sh
go test -race -count=3 -shuffle=on ./internal/transport/sshwire ./internal/devices ./internal/client ./cmd/winrei
go test -run '^$' -bench BenchmarkLoopback -benchmem -count=5 ./internal/transport/sshwire
```

The SSH tests use disposable Ed25519 identities on loopback and a restricted
object peer. The client tests script control responses, lost replies, changed
approvals and scoped results. The transport benchmark reuses a connection.
Keep its figures separate from end-to-end latency and real LAN throughput.
The Windows job also runs the portable SSH tests. The production Mac client
requires the approved device, enrollment generation, complete pinned host
key and the matching Keychain item. Do not provision them by hand.

For a combined QA checkout, record both heads, preserve the original
manifest order for InputID and compare returned inventories by path. Use
both subsystems on one SSH connection and close each object explicitly.
Test positive and nonzero exits, launch failure, interrupted response and
request lookup. Verify no second launch. In an interactive session, list,
place and capture the exact window again after reconnect. Keep synthetic
approvals and platform-specific test overlays out of distribution builds.
A Windows-local loopback cannot close a paired acceptance check. Follow
[the enrollment boundary](wire-v1.md#route-and-enrollment) before attempting
a physical pair. Use a separate test instance, never the active Host.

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

The owner deferred physical testing for the [private merge of #13, #11
and #12](first-pair.md#evidence-at-the-private-merge) only. Apply the
following procedure to subsequent coupled changes.

1. Check the latest main and both PR heads against the expected contract.
   Review file ownership, dependencies and the native results.
2. For a coupled change, combine the reviewed heads in a disposable Mac
   integration worktree based on current main. Record the exact heads and
   candidate revision. Make the combined source available to Windows for the
   paired check. Use a temporary branch if needed. Keep it out of main.
3. Run the relevant [acceptance cases](acceptance.md) on the real Mac and
   Windows PC. Record what ran on each side. A compilation or a mock result
   cannot stand in for a real transfer or desktop session.
4. Return failures to the owning task with the failing fixture or command.
   If a head, shared contract or relevant base changes, retest the affected
   behavior. Never attribute earlier evidence to a different candidate.
5. Merge compatible changes in dependency order from Mac. Keep each main
   revision usable. If neither half is independently safe, merge one reviewed
   combined PR and close the superseded PRs with a link. Verify the resulting
   main revision and record the checkpoint before starting dependent work.

Small independent changes can merge as soon as their relevant checks pass.
For documentation-only changes, verify links, IDs, templates and scope instead
of requiring a running product. A merged PR does not complete a phase on its
own. Only the owner can approve a public release.
