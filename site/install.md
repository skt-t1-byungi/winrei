# Set up WinRei with Codex or Claude Code

WinRei lets you build and run a project on the user's Windows PC from their
Mac. Set up the Mac yourself, then tell the user what to do on the PC. They
approve Windows setup and type the connection code on their own. Never ask for
the code in chat.

If the user only asked for setup, finish with the connection check. Send files
or run their project once they ask. They can do that in the same chat.

WinRei needs an Apple Silicon Mac with macOS 14 or later and a Windows 11 x64
PC on the same network. The [website](https://winrei.byungi.dev/docs/) shows the
same steps with pictures.

## Get the Mac app

Look for `/Applications/WinRei.app` first. Keep an app that already works, along
with its PCs, and don't run an unknown program just because it is called `winrei`.

If the app is missing, take the files from the **{{version}}** release only.

- [WinRei.dmg](https://github.com/skt-t1-byungi/winrei/releases/download/{{version}}/WinRei.dmg) for the Mac, signed and notarized
- [WinRei-Setup.exe](https://github.com/skt-t1-byungi/winrei/releases/download/{{version}}/WinRei-Setup.exe) for the PC, not signed yet
- [SHA256SUMS](https://github.com/skt-t1-byungi/winrei/releases/download/{{version}}/SHA256SUMS) and [NOTICES.txt](https://github.com/skt-t1-byungi/winrei/releases/download/{{version}}/NOTICES.txt)

1. Download the DMG and compare `shasum -a 256 WinRei.dmg` with SHA256SUMS.
   If they differ, stop and tell the user.
2. Open the DMG, copy WinRei.app to Applications and eject the DMG. Ask before
   you replace an existing app.
3. Run `spctl --assess --type execute -v /Applications/WinRei.app`. If macOS
   rejects or blocks the app, stop and tell the user. Don't work around it.

## Install the missing tools

The command inside the app works before anything is on PATH. This only reads:

```sh
bundle="/Applications/WinRei.app/Contents/Resources/winrei"
"$bundle" setup --json
```

Look at `CLIState` and at `CodexState` or `ClaudeState`, whichever is yours.

| State | What to do |
|---|---|
| `missing` | Install it with the command below. |
| `installed` | Nothing. |
| `repair` | WinRei's own copy is incomplete. Ask, then install it again with the command below. |
| `update` | The app contains a different version from the installed one. Ask before you replace it. |
| `blocked` | Another file or program is already there. Leave it alone, don't run or read it, and tell the user. The other tools can still be installed. |

Tell the user which links you are about to add. Then run the line for your agent,
with only the flags that are `missing` or that the user agreed to repair or update.

| Agent | Command | Installed skill |
|---|---|---|
| Codex | `"$bundle" link --cli --codex --json` | `~/.agents/skills/winrei/SKILL.md` |
| Claude Code | `"$bundle" link --cli --claude --json` | `~/.claude/skills/winrei/SKILL.md` |

- Check the states again, even after an error. A sandbox may allow the command
  and refuse the skill. Say what worked. For the rest, use your normal permission
  prompt or ask the user to select it under **Install tools** in the app. Don't
  turn off the sandbox or write somewhere else.
- Type `winrei` only if `OnPath` is true. If it's false and `CLIState` is
  `installed` or `update`, use `"$HOME/.local/bin/winrei"`, also in what you tell
  the user. If `CLIState` is `blocked`, use `"$bundle"` instead. Leave shell
  profiles and project files alone.
- If your session hasn't loaded the new skill, read the installed file and carry
  on. If only the skill couldn't be installed, read
  `Contents/Resources/skill/SKILL.md` in the app for this session and say so.

## Connect once

Run `winrei list --json`. If the PC is already connected, go straight to the
check below. With several PCs, ask which one to use and add `--target NAME`.
Don't switch to another PC when one fails.

Otherwise give the user these steps:

1. Connect the PC to the same network as the Mac and sign in to Windows with the
   account used for development.
2. Download WinRei-Setup.exe, double-click it and choose Yes. The file isn't
   signed yet, so Windows shows an unknown publisher and may block it.
3. In WinRei Host, choose **Connect a Mac** and leave the window open.
4. On the Mac, open WinRei and choose **Continue**. If macOS asks, allow it to find
   devices on the local network. Pick the PC, or type the address shown with the
   code, then type the six digits.
5. When the PC shows the name of your Mac, choose **Close**.

Add that a connected Mac runs commands with their Windows account, so they should
connect only their own Macs. If Windows or a policy blocks the setup file, leave
that decision to them and don't suggest a way around it.

When they say it's connected, run `winrei inspect --json`. It checks the PC, a real
command, a small file in both directions and the desktop. Report what it finds.
Builds also work while the PC is locked.

Your session may need permission to reach the local network and to write to
`~/Library/Application Support/WinRei/`. Ask for it with your normal prompt. An
error about `devices.lock` or a job record that couldn't be saved comes from that
folder, so there's no need to connect again.

## When the user asks to run a project

Work from the project's folder and use its own build instructions. Run
`winrei preview` before the first transfer and keep secrets out of it. If the PC
lacks something the project needs, such as an SDK, say which version you would
install and ask first.

- **Build or test** with `winrei run -- PROGRAM ARG...`. If the result is
  unclear, check `winrei status ID` before you run anything again.
- **Open an app** with `winrei run --gui -- PROGRAM ARG...`. Find its window with
  `winrei windows ID`, capture it with
  `winrei screenshot --window WINDOW --out NEW.png ID`, look at the picture and
  show it to the user. If the PC was locked, capture again after it's unlocked.

Say which PC you used, what you ran, what you saw and what is left. Building,
opening and capturing are separate results. The website has more about
[commands](https://winrei.byungi.dev/docs/commands/) and
[problems](https://winrei.byungi.dev/docs/troubleshooting/).
