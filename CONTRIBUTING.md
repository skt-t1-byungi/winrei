# Contributing to WinRei

[README](README.md) · [How WinRei behaves](docs/README.md) · [Development workflow](docs/development.md) · [Security](SECURITY.md)

- **Something is broken.** [Report a bug](https://github.com/skt-t1-byungi/winrei/issues/new/choose).
- **You found a security problem.** Report it [privately](SECURITY.md#report-a-vulnerability).
- **A small fix, a typo or a broken link.** Send a pull request right away.
- **WinRei should behave differently.** Open a
  [spec change](.github/ISSUE_TEMPLATE/spec-change.md) first, so that nobody
  writes code for something we then decide against.

## Build

You need Go 1.27.5 and Git. Build both apps from the same commit.

**Mac app, CLI and skill.** On an Apple Silicon Mac with the Xcode command-line
tools and `rsvg-convert` (`brew install librsvg`), run from the repository root:

```sh
out=$(mktemp -d)
packaging/macos/build.sh "$out/package"
packaging/macos/verify.sh "$out/package/WinRei.dmg"
open "$out/package/WinRei.dmg"
```

Each build without a Developer ID certificate counts as a new app for the
Keychain, so you have to connect your PC again. The
[signing guide](packaging/macos/README.md) shows how to avoid that.

**Windows Host.** On Windows x64, run in PowerShell from a clean checkout:

```powershell
$out = Join-Path $env:TEMP ([guid]::NewGuid().ToString("N"))
./packaging/windows/build.ps1 $out
explorer $out
```

The [installation guide](docs/install.md) takes it from there.

## Test

Run this on the system that your change affects:

```sh
go vet ./...
go test ./... ./testdata/projects
```

The Mac tests talk to a simulated PC and never to one that you have connected.
Before a larger change, also run the
[checks that CI uses](docs/development.md#mac-preview), with the race detector.
A build for the other system doesn't replace a test on it, so say in the pull
request what you couldn't run.

## Send a pull request

1. Branch from the latest `main` and keep to one change.
2. Add a test that fails without your change. Update the documents that
   describe the behavior.
3. Fill in the [template](.github/pull_request_template.md): what changes for a
   developer, what you ran, and on which system. Leave out what doesn't apply
   to you, such as the phase or the contract revision.
4. A maintainer reviews it, tests it on real devices if needed, and merges it.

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
   release plan, both READMEs, the guides and the agent instructions. Keep the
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

- Follow the links and anchors from both READMEs, the map and AGENTS.md.
- Every active ID leads to a requirement and at least one check.
- Mark proposed examples and checks that nobody has run.
- Remove names, network addresses, codes, credentials and private logs.
