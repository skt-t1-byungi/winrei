# WinRei

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/direct-link-dark.svg">
  <img src="docs/images/direct-link.svg" width="836" alt="Your Mac and your Windows PC, linked directly to each other.">
</picture>

Claude Code or Codex on your Mac builds and runs your app on a real Windows PC,
then looks at the window.

[Install](#install) · [Docs](https://winrei.byungi.dev/docs/) · [Releases](https://github.com/skt-t1-byungi/winrei/releases) ·
**English** · [한국어](README.ko.md) · [日本語](README.ja.md) · [简体中文](README.zh-Hans.md) · [繁體中文](README.zh-Hant.md)

```console
> Build this on my Windows PC and check the window.

$ winrei run -- dotnet build
winrei: UNIT-00 (x64) · succeeded · 2.3 s

$ winrei run --gui -- '.\bin\Debug\net8.0-windows\Notes.exe'
winrei: UNIT-00 (x64) · app started
  Capture it: winrei screenshot --out NEW.png 4WDUDQ

$ winrei screenshot --out window.png 4WDUDQ
winrei: Saved window.png · Export notes · 404 × 228
```

The build passed, but the buttons are cut off. The agent sees that in the picture,
makes the window taller and checks again.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/window-check-dark.png">
  <img src="docs/images/window-check.png" width="836" alt="Two captures of the same Windows dialog. In the first one the Export and Cancel buttons are cut off, in the second one they are complete.">
</picture>

Your code stays on the Mac. WinRei sends the edits you haven't committed and runs
the build command you already use.

## Seven chores become two steps

```diff
- Install OpenSSH Server on Windows and set its service to start automatically.
- Create a key and add it on the PC. Admin accounts use a different file.
- Check that the firewall lets port 22 through.
- Write a script that copies your uncommitted edits to the PC.
- Start the app over SSH. It runs, but no window shows up on the PC.
- Write another script that opens it on the desktop and takes a screenshot.
- Explain all of that to the agent in CLAUDE.md.
+ Install WinRei on the Mac and the PC.
+ Type the six-digit code from the PC into the Mac.
```

You do this once per PC.

## Install

Open your project in Claude Code or Codex on your Mac and paste this into the chat.

```text
Install WinRei and tell me what to do on Windows.
https://winrei.byungi.dev/install.md
```

You need an Apple Silicon Mac with macOS 14 or later and a Windows 11 x64 PC on the
same network. To set it up yourself, get both installers from the same
[release](https://github.com/skt-t1-byungi/winrei/releases) and follow the
[guide with pictures](https://winrei.byungi.dev/docs/).

## Commands

Your agent knows these from a short skill that the Mac app installs. They work the
same in your terminal.

| Command | What it does |
|---|---|
| `winrei run -- dotnet test` | Sends your edits, then runs any command |
| `winrei run --gui -- App.exe` | Opens an app on the desktop of the PC |
| `winrei run --gui --control -- App.exe` | Opens it so that the agent can press buttons and type, too |
| `winrei screenshot --out window.png ID` | Captures its window |
| `winrei pull --out App.zip PATH` | Brings a file back to the Mac |

[All commands](https://winrei.byungi.dev/docs/commands/)

## Good to know

- Files and commands go straight between your two machines. There is no WinRei server.
- If a file was changed on the PC, WinRei stops before it overwrites it. You pick the
  version to keep.

## Contribute

[Build, test and send a pull request](CONTRIBUTING.md) ·
[How WinRei behaves](docs/README.md) · [Security](SECURITY.md) · [MIT license](LICENSE) ·
[Font attribution](docs/design/README.md#artwork-and-attribution)
