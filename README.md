# WinRei

[한국어](README.ko.md) · [Install](docs/install.md) · [Commands](docs/cli.md) · [Troubleshooting](docs/troubleshooting.md)

**Build for Windows without leaving your Mac.**

WinRei connects your Mac to your own Windows PC. Claude Code or Codex builds
and runs your latest edit there, looks at the window that opens and fixes what
looks wrong. You stay in the same chat at the same desk. The commands are the
same when you type them yourself.

## Your agent can't see Windows

On your Mac, an agent can finish the job. It builds, runs the app, reads the
error and tries again. Once Windows is involved, it stops at "this should work
on Windows too", and finding out is up to you.

```diff
- Commit "wip", push, walk to the PC, pull, build. The Save button is cut off.
- Take a screenshot, send it to the Mac, paste it into the chat.
- Commit "wip 2", push, walk to the PC…
+ "The Save button is cut off on Windows. Fix it and show me."
```

With WinRei, the agent does the finding out. It sees the cut-off button in the
picture, changes the code and looks again. You get to see the fixed window
instead of making the trips in between.

## What happens after you ask

```sh
winrei run -- dotnet build -o out          # send your edits, build on the PC
winrei run --gui -- '.\out\App.exe'        # open the app on the PC's desktop
winrei screenshot --out app.png ID         # bring back a picture of its window
```

WinRei prints the `ID` when the app opens. Your project already says how it is
built, so the agent uses that. WinRei takes care of everything between the two
machines.

## Made to feel like one computer

**The edit you just made is already there.** `winrei run` takes your folder as
it is now, uncommitted changes included. There is nothing to commit, push or
wait for in CI. After the first time, only the files that changed travel.

**Your commands stay your commands.** If you test with `dotnet test`, you test
on Windows with `winrei run -- dotnet test`. Your project needs no WinRei file
and no init step. It doesn't even have to be a Git repository.

**It's the real PC you already have.** Your SDKs, your graphics card and an x64
processor are all there. Apps open on its actual desktop, so the picture shows
what you would see sitting in front of it. Even a project that only builds on
Windows can live on your Mac.

**You connect once.** Type six digits from the PC into the Mac. There are no
SSH keys, ports or accounts to set up. Claude Code and Codex get a short skill,
so from then on "show me on Windows" is enough.

**The answers are short and honest.** An agent acts on what it is told, so a
passing build is reported as a passing build, not as a working window. If the
PC is locked, you hear that there is no picture. If the connection drops, the
command keeps running on the PC, and you fetch its result instead of running it
twice. From a long log you get the end, where the reason usually is, and the
rest when someone asks for it.

## Get started

**There is no download yet.** The first release waits for a security review by
a person. Until then you can [build both apps from source](CONTRIBUTING.md#build).
So far they have run on [one real Mac and PC](docs/first-pair.md).

1. **On the PC**, open `WinRei-Setup.exe` and approve the question from Windows.
2. **On the Mac**, open WinRei and install the command and the skill for your
   agent.
3. **Connect them.** Choose **Connect a Mac** on the PC and type its six digits
   on the Mac.

Then go to your project folder and ask:

> Build this app on my Windows PC and show me its first window.

The [installation guide](docs/install.md) covers every step, and how to remove
WinRei again.

You need an Apple Silicon Mac with macOS 14 or later and a Windows 11 x64 PC on
the same network, with your project's tools on the PC. The Windows setup file
is not signed, so Windows may warn about it or block it. Agents can open, move
and capture windows, but not click or type in them yet.

## Before you connect

A connected Mac can run any command on the PC as the Windows account that you
installed WinRei with. For an administrator, that means the whole PC. Connect
only Macs you trust. You can pause or disconnect them on the PC.

- Files and commands go straight from one machine to the other. There is no
  WinRei account, cloud service or usage tracking. What your agent reads,
  pictures included, goes to its AI service as usual.
- Files that look like secrets, such as `.env`, stay on the Mac. WinRei can't
  recognize every secret.
- A file that was changed on the PC is not overwritten unless you say so.

[Security](SECURITY.md) has the details and the way to report a problem.

## Contribute

[Build, test and send a pull request](CONTRIBUTING.md) ·
[How WinRei behaves](docs/README.md) · [MIT license](LICENSE) ·
[Font attribution](docs/design/README.md#artwork-and-attribution)

Licenses of bundled parts are in `Contents/Resources/Notices.txt` inside
WinRei.app and in `NOTICES.txt` next to the Windows setup file.
