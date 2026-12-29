# WinRei

[한국어](README.ko.md) · [Install](docs/install.md) · [Commands](docs/cli.md) · [Troubleshooting](docs/troubleshooting.md)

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

WinRei is an early alpha without a download, so for now you
[build it from source](#get-started).

## What you no longer do

**Set up SSH.** WinRei installs its own service and firewall rules, so there are
no keys, ports or accounts for you to configure. If you already use OpenSSH, it
leaves that and your own keys alone.

**Commit just to move code.** `winrei run` sends the files of your project,
uncommitted edits included, and runs your command on the PC. After the first
time, it sends only what changed. Your project doesn't need a WinRei
config file, an init step or even Git.

**Hunt for the window.** WinRei opens the app on the PC's real desktop and brings
a screenshot of it back to the Mac. A successful build never counts as proof that
the window looks right. If the PC is locked, WinRei says that it couldn't take a
screenshot.

**Teach the agent.** The Mac app installs a short skill for Claude Code and
Codex. You add nothing to CLAUDE.md or AGENTS.md, and the agent uses the build
and test commands your project already has.

**Start over when the connection drops.** The command keeps running on the PC,
and the agent picks up the result later. From a long log it gets the end first,
and the rest if it asks.

## What the agent runs

```sh
winrei run -- dotnet build -o out          # send your edits, build on the PC
winrei run --gui -- '.\out\App.exe'        # open the app on the PC's desktop
winrei screenshot --out app.png ID         # bring back a screenshot of its window
```

WinRei prints the `ID` when the app opens. You can run the same commands yourself,
without an agent. Agents can open, move and capture windows, but they can't click
or type in them yet.

Everything runs on the PC you already own, so you can use its SDKs and graphics
card. Even a project that only builds on Windows can live on your Mac.

## Get started

**There is no download yet.** So far only AI has reviewed WinRei's security, and
the first release waits for a human review. Until then, you can
[build both apps from source](CONTRIBUTING.md#build), which gives you the two
files below. WinRei has only been tested on
[one Mac and one PC](docs/first-pair.md) so far.

You need an Apple Silicon Mac with macOS 14 or later and a Windows 11 x64 PC on
the same network, with your project's build tools installed on the PC.

1. **On the PC**, open `WinRei-Setup.exe` and accept the Windows admin prompt.
2. **On the Mac**, open `WinRei.dmg`, start WinRei and install the `winrei`
   command and the skill for your agent.
3. **Connect them.** Press **Connect a Mac** on the PC and type its six-digit code
   on the Mac.

The setup file isn't signed yet, so Windows may warn about it or block it. The
[installation guide](docs/install.md) covers every step and how to remove WinRei.

## Before you connect

A connected Mac can run any command as the Windows account you installed WinRei
under. If that account is an administrator, the Mac has full control of the PC.
Connect only Macs you trust. On the PC, you can pause access or disconnect a Mac
at any time.

- Files and commands go directly between the two machines over an encrypted SSH
  connection. There is no WinRei account, cloud service or usage tracking. What
  the agent reads, screenshots included, goes to its AI service as usual.
- Files that look like secrets, such as `.env`, stay on the Mac. WinRei won't
  catch every secret, so check the list that `winrei preview` prints.
- If a file was changed on the PC, WinRei stops and lets you choose which version
  to keep.

[Security](SECURITY.md) has the details and explains how to report a problem.

## Contribute

[Build, test and send a pull request](CONTRIBUTING.md) ·
[How WinRei behaves](docs/README.md) · [MIT license](LICENSE) ·
[Font attribution](docs/design/README.md#artwork-and-attribution)

Licenses of bundled parts are in `Contents/Resources/Notices.txt` inside
WinRei.app and in `NOTICES.txt` next to the Windows setup file.
