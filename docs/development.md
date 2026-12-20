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
| Mac client | CLI, Mac app, target selection, sync client, evidence retrieval, operational skill and DMG | `cmd/winrei/`, `cmd/winrei-app/`, `internal/client/`, `internal/platform/darwin/`, `skills/`, `packaging/macos/` |
| Windows Host | Native execution, Host authorization, interactive session, capture and EXE | `cmd/winrei-host/`, `internal/host/`, `internal/platform/windows/`, `packaging/windows/` |
| Mac integrator | Shared types, transport conventions, fixtures, dependency files and cross-platform review | `internal/contract/`, `internal/transport/`, `testdata/`, `go.mod`, `go.sum` |

These paths describe planned ownership. Create directories only as needed.
Tests beside owned code follow that owner. Assign shared documentation edits
explicitly. For a new Windows dependency, send the module, version, reason and
compatibility findings to Mac for a small shared change. Keep local experiment
files out of the feature PR.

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
