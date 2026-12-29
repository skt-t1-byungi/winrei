# WinRei

[한국어](README.ko.md) · [Specification](docs/README.md) · [Architecture](docs/architecture.md) · [Alpha checks](docs/acceptance.md)

Develop on a Mac. Build, run and inspect the result on your own Windows PC.

WinRei gives Claude Code, Codex and people at a terminal the same way to send
local edits to Windows, run the project's own commands and retrieve evidence.
The project decides how to build. WinRei handles the connection, files and
processes.

> **Private preview.** On a [real Mac and Windows PC](docs/first-pair.md),
> we paired with a six-digit code, built a Go app and captured its window
> before and after an edit. Pairing has had AI review only. Human security
> review and [release checks](docs/acceptance.md) remain open.

## Connect a PC

Use matching [v1](docs/wire-v1.md) builds. The initial target is an Apple
Silicon Mac on macOS 14 or later and a Windows 11 x64 PC. Install the tools
your project needs on the PC.

1. **Windows.** For a new [machine installation](packaging/windows/README.md),
   run `.\WinRei-Setup.exe --machine-install` from the setup folder in
   PowerShell. Review the service, sign-in and firewall changes before
   approving them. The EXE is **unsigned**. If Windows blocks it, follow
   your device policy. For an existing Host, see the update instructions.
2. **Mac.** Open [WinRei.dmg](docs/development.md#mac-preview), copy WinRei
   to Applications and open it. Select the CLI and desired agent integrations.
   Use [Developer ID builds](packaging/macos/README.md) to keep access across
   rebuilds. The private DMG is unsigned and unnotarized.
3. **Pair.** Resume access on Windows if paused. Select the PC in the Mac app.
   On Windows choose **Connect a new Mac** and keep that window visible.
   Enter the code in the Mac app within two minutes. The code grants access
   immediately. Keep it out of chat and check the Mac name on Windows.
4. **Check.** With one PC paired, run `winrei inspect` on the Mac to verify
   command execution and a temporary file round trip.

## One development loop

Edit locally. One `winrei run` transfers eligible changes and runs the
project's own command on Windows. For example, from a project that includes
`build.ps1` and produces `out\Example.exe`, build and then launch the app.

```sh
winrei run -- powershell.exe -NoProfile -File build.ps1
winrei run --gui -- '.\out\Example.exe'
```

Use the [CLI guide](docs/cli.md) to list the run's windows and capture the
one you want. The [sample projects](testdata/projects/README.md) show the
complete loop. Windows App handoff requires a compatible RDP setup.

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

The core LAN workflow needs no WinRei account or cloud service.
The repository stays private during internal validation.

[MIT license](LICENSE) · [Font attribution](docs/design/README.md#artwork-and-attribution)

For bundled licenses, see `Contents/Resources/Notices.txt` inside WinRei.app
and `NOTICES.txt` beside the Windows installer.
