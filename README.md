# WinRei

[한국어](README.ko.md) · [Specification](docs/README.md) · [Architecture](docs/architecture.md) · [Alpha checks](docs/acceptance.md)

Develop on a Mac. Build, run and inspect the result on your own Windows PC.

WinRei gives Claude Code, Codex and people at a terminal the same way to send
local edits to Windows, run the project's own commands and retrieve evidence.
The project decides how to build. WinRei handles the connection, files and
processes.

> **Private integration build.** The Mac client and Windows Host share
> [v1](docs/wire-v1.md). Try `go run ./cmd/winrei preview` or build the
> [Mac app and DMG](docs/development.md#mac-preview). Earlier builds paired a real Mac
> and PC, ran commands and moved files. Pairing with just the code still needs
> a real-device check. Pairing has AI security reviews
> only, which the owner accepted for private use. See the
> [current state and next work](docs/first-pair.md).

## One development loop

1. Install the Mac app and Windows Host. Pick the nearby PC, enter its six-digit
   code. WinRei checks command execution and file transfer.
2. Edit locally. A single request transfers the changes, runs the Windows build
   and returns the result, including a reference to the full log.
3. Launch the app in a Windows desktop session. Retrieve a window screenshot or
   open Windows App to inspect it yourself.

```sh
# Illustrative commands for a project with a Windows build script
winrei run -- powershell.exe -NoProfile -File build.ps1
winrei run --gui --replace -- '.\out\Example.exe'
```

See the [CLI guide](docs/cli.md) for output, cancellation and replacement semantics.

## Find a decision

| I want to… | Start here |
|---|---|
| Understand the scope and exclusions | [Product contract](docs/spec/product.md) |
| See what ships first | [Release plan](docs/roadmap.md) |
| Work in parallel on Mac and Windows | [Development workflow](docs/development.md) · [Shared contracts](docs/contracts.md) |
| Work on a specific behavior | [Specification map](docs/README.md) |
| Look up the original decision | [Q1–Q105 in Korean](docs/decisions.md) |
| Propose a change | [Change process](CONTRIBUTING.md) |
| Start an agent task | [AGENTS.md](AGENTS.md) |

The initial target is Apple Silicon macOS 14+ with a Windows 11 x64 PC.
The core LAN workflow needs no WinRei account or cloud service.
The repository stays private during internal validation.

[MIT license](LICENSE)
