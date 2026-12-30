# WinRei

[한국어](README.ko.md) · [Install](docs/install.md) · [Commands](docs/cli.md) · [Troubleshooting](docs/troubleshooting.md) · [Security](SECURITY.md)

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

WinRei is an early alpha. [Ask your agent to set it up](#set-up-with-ai)
or [build it yourself](#manual-setup).

## What you no longer do

**Set up SSH.** WinRei installs the service and sets up the firewall for you.
There are no keys or ports to configure.

**Commit just to move code.** WinRei sends your edits to the PC, uncommitted ones
included. Even a project that only builds on Windows can live on your Mac.

**Hunt for the window.** WinRei opens the app on the PC's real desktop and brings
a screenshot of it back to the Mac. It can't click or type in the window yet.

**Teach the agent.** The Mac app installs a short skill for Claude Code and
Codex. You add nothing to CLAUDE.md.

## Get started

The first release comes after a human [security review](SECURITY.md#known-limits).
There’s no download yet. New installs require a source build and may need access
to the WinRei repository.

You need an Apple Silicon Mac with macOS 14 or later and a Windows 11 x64 PC on
the same network. Your project may need additional build tools on the PC.

### Set up with AI

Open your project in Claude Code or Codex on your Mac. Copy this prompt into
the chat to follow the [official setup guide](docs/agent-setup.md).

```text
Set up WinRei on this Mac for my current agent. Keep existing installs.
Follow the official guide below or docs/agent-setup.md in the WinRei checkout.
https://github.com/skt-t1-byungi/winrei/blob/main/docs/agent-setup.md
Guide me through Windows setup. I’ll approve installation on the PC and
enter the pairing code on my Mac. Keep the code out of chat.
Then build and run this project on my Windows PC. Show me a screenshot
of the actual window in this chat.
```

### Manual setup

[Build both apps from the same commit](CONTRIBUTING.md#build).

1. **On the PC**, open `WinRei-Setup.exe` and accept the Windows admin prompt.
2. **On the Mac**, open `WinRei.dmg`, drag WinRei to Applications and open
   it from there. Install the `winrei` command and the skill for your agent.
3. **Connect them.** Press **Connect a Mac** on the PC. Enter the six-digit
   code in the Developer ID signed app or, for the default ad hoc build,
   [pair with the CLI](docs/install.md#3-connect-them) so your agent can use it.

The setup file isn't signed yet, so Windows may warn about it or block it. The
[installation guide](docs/install.md) covers every step and how to remove WinRei.

## Contribute

[Build, test and send a pull request](CONTRIBUTING.md) ·
[How WinRei behaves](docs/README.md) · [MIT license](LICENSE) ·
[Font attribution](docs/design/README.md#artwork-and-attribution)
