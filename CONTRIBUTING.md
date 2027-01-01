# Contributing to WinRei

[README](README.md) · [How WinRei behaves](docs/README.md) · [Development workflow](docs/development.md) · [Security](SECURITY.md)

- **Something is broken.** [Report a bug](https://github.com/skt-t1-byungi/winrei/issues/new/choose).
- **You found a security problem.** Report it [privately](SECURITY.md#report-a-vulnerability).
- **A small fix, a typo or a broken link.** Send a pull request right away.
- **WinRei should behave differently.** Open a
  [spec change](.github/ISSUE_TEMPLATE/spec-change.md) first, so that nobody
  writes code for something we then decide against.

## Build

To use WinRei, take the [installers](https://github.com/skt-t1-byungi/winrei/releases).
To change it, you need Go 1.27.5 and Git. Build both apps from the same commit.

### Mac app, CLI and skill

Use an Apple Silicon Mac with the Xcode command-line tools and Python 3.11 or newer.
Choose how to sign before building.

- **Use the app and CLI together.** Set `WINREI_SIGN_IDENTITY` as described in the
  [Developer ID guide](packaging/macos/README.md). Keep it set for verification.
- **Try the CLI with an ad hoc build.** Leave that variable unset. The app and
  CLI cannot read each other's pairing keys, even in the same build.
  [Pair in the terminal](packaging/macos/README.md#pair-an-ad-hoc-build) and keep that CLI.

Run from the repository root.

```sh
out=$(mktemp -d)
packaging/macos/build.sh "$out/package"
packaging/macos/verify.sh "$out/package/WinRei.dmg"
open "$out/package/WinRei.dmg"
```

If you already use an ad hoc build, keep the original app and CLI. A new
signature cannot read its key. Follow the [signing guide](packaging/macos/README.md)
before replacing it.

### Windows Host

On Windows x64, use a clean checkout. If you changed a dependency locally,
commit that change locally first so the build records the revision you tested.
Run in PowerShell from the repository root.

```powershell
$out = Join-Path $env:TEMP ([guid]::NewGuid().ToString("N"))
./packaging/windows/build.ps1 $out
explorer $out
```

The [installation guide](https://winrei.byungi.dev/docs/#pc) takes it from there.

## Test

**Mac.** Run the client and sample tests from the repository root.

```sh
go vet ./...
go test ./... ./testdata/projects
```

Add `-tags winrei_sync,winrei_uia` to both commands after a change to live sync or
app control. The installers are [built with these tags](docs/development.md#build-tags).

These tests use a simulated PC. For larger changes, also run the
[Mac checks with the race detector](docs/development.md#mac-preview).

**Windows.** Follow the [native Host checks](packaging/windows/verification.md#run-the-native-checks).
The full Mac test command includes packages that depend on Mac permissions,
links and fonts.

**Both platforms.** For shared changes, run the
[contract and transport tests](docs/development.md#shared-and-transport-checks)
on each system. Report any checks you skipped.

## Send a pull request

1. Branch from the latest `main` and keep to one change.
2. For a behavior change, add a test that fails without it and update the
   relevant documents. For a documentation change, [check the links and scope](#check-documents).
3. Fill in the [PR template](.github/pull_request_template.md). Include the tested
   commit, the contract revision if applicable, and the results on each system.
4. After review and the relevant automated checks pass, the
   [Mac integrator](docs/development.md#5-integrate-on-mac) merges into
   `main`. Keep the linked issue open for any real-device checks on the merged
   build. Record the results there and send fixes as follow-up PRs.

Some changes need a word in an issue first:

- **The messages between Mac and Windows** follow a [shared contract](docs/contracts.md).
  Both sides have to change together.
- **Pairing, keys and the libraries behind them** need a
  [new security review](docs/wire-v1.md#review-status), even for a version bump.
- **The two apps** use MyGo. Read its [guide](docs/development.md#mygo-tooling)
  before you change a screen.

Use made-up names, addresses and data in code, tests and screenshots. Never
commit a connection code that is in use, a key or a private log.

Agents start with [AGENTS.md](AGENTS.md). Work that is planned for Mac and
Windows at the same time uses a
[platform task](.github/ISSUE_TEMPLATE/platform-task.md) and the
[parallel workflow](docs/development.md).

## Change how WinRei behaves

The [specification](docs/README.md) says what WinRei does, the
[release plan](docs/roadmap.md) says when, and the
[checks](docs/acceptance.md) show what really worked. The
[decision log](docs/changes.md) keeps the reasons.

1. Find the requirement and its AT check in the [map](docs/README.md). Describe
   what the user sees today and what should change. Cover permissions, data
   loss, agent calls and upkeep. An example alone is not a requirement.
2. After agreement, update the section in `docs/spec/` and keep its heading and
   ID. New behavior gets the next unused ID in its area. A retired ID points to
   its replacement. Never renumber the others.
3. In the same pull request, update the map, the checks and, if affected, the
   release plan, all five READMEs, the [website](site/README.md) and the agent instructions. Keep the
   original Korean questions, and link a replaced entry to the new decision.
4. Record the accepted change in [changes.md](docs/changes.md) with its date,
   reason and approval. Claim that something works only with evidence. A merge
   publishes nothing.

Reviewers ask:

- Does it solve a problem that is common and frequent, whatever the technology?
- Does it save an agent context or calls? Is WinRei more reliable at it than the
  agent or a tool that the project already has?
- What happens after a disconnect, a conflict, a cancellation, a locked desktop
  or a revoked access? Can it touch personal files or unrelated processes?
- Is it needed for the alpha? Which observation would speak against it?

For example, stopping an app by its name would affect
[RUN-04](docs/spec/execution.md#run-04) and AT-15. A reviewer would ask for proof
with a second, unrelated app of the same name. Today WinRei has to identify the
exact instance, so this needs a decision before any code.

## Check documents

- Follow the links and anchors from the READMEs, the map and AGENTS.md.
- Every active ID leads to a requirement and at least one check.
- Mark proposed examples and checks that nobody has run.
- Remove names, network addresses, codes, credentials and private logs.
