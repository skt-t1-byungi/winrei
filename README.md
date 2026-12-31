# WinRei

**English** · [한국어](README.ko.md) · [日本語](README.ja.md) · [简体中文](README.zh-Hans.md) · [繁體中文](README.zh-Hant.md)

[Install](https://winrei.byungi.dev/docs/) · [Commands](https://winrei.byungi.dev/docs/commands/) ·
[Troubleshooting](https://winrei.byungi.dev/docs/troubleshooting/) · [Security](https://winrei.byungi.dev/docs/security/)

**Remote Windows development from Claude Code or Codex, without the usual setup.**

WinRei lets the agent on your Mac build and run your app on a Windows PC on the
same network, and see the window that opens. You keep editing the code on your
Mac. Here is the setup that goes away, and what you do instead:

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

You do this once per PC. After that, you ask in the chat you already have open:

> Build this on my Windows PC and show me the window.

The agent sends your latest edits, builds on the PC and looks at a screenshot of
the window. If a button is cut off, it fixes the code and checks again.

[Set up with AI](#set-up-with-ai) · [Set up by hand](#set-up-by-hand)

## What you no longer do

**Set up SSH.** WinRei installs the service and sets up the firewall for you.
There are no keys or ports to configure.

**Commit just to move code.** WinRei sends your edits to the PC, uncommitted ones
included. Even a project that only builds on Windows can live on your Mac.

**Hunt for the window.** WinRei opens the app on the PC's real desktop and brings
a screenshot of it back to the Mac. It can't click or type in the window yet.

**Teach the agent.** The Mac app installs a short skill for Claude Code and
Codex. You add nothing to CLAUDE.md.

## Set up with AI

Open your project in Claude Code or Codex on your Mac and paste this into the chat.

```text
Install WinRei and tell me what to do on Windows.
https://winrei.byungi.dev/install.md
```

Your agent sets up the Mac and tells you what to do on the PC.

## Set up by hand

You need an Apple Silicon Mac with macOS 14 or later and a Windows 11 x64 PC on
the same network.

1. Download `WinRei.dmg` and `WinRei-Setup.exe` from the same
   [release](https://github.com/skt-t1-byungi/winrei/releases).
2. Double-click `WinRei-Setup.exe` on the PC. On the Mac, open `WinRei.dmg`, drag
   WinRei to Applications, open it and choose **Install selected**.
3. Choose **Connect a Mac** on the PC. On the Mac, pick that PC and type the six
   digits.

The [installation guide](https://winrei.byungi.dev/docs/) shows every step with pictures.

## Contribute

[Build, test and send a pull request](CONTRIBUTING.md) ·
[How WinRei behaves](docs/README.md) · [MIT license](LICENSE) ·
[Font attribution](docs/design/README.md#artwork-and-attribution)
