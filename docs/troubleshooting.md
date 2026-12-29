# Troubleshooting

[README](../README.md) · [Install and remove](install.md) · [Commands](cli.md) · [Security](../SECURITY.md)

Find what you see. Run follow-up commands such as `winrei status` from the same
project folder as the first one.

- **Setup:** [Windows blocks the setup file](#windows-blocks-the-setup-file) ·
  [Setup stops](#setup-stops-on-the-pc)
- **Connection:** [The Mac doesn't find the PC](#the-mac-doesnt-find-the-pc) ·
  [The code doesn't work](#the-code-doesnt-work) ·
  [WinRei Host is gone](#the-winrei-host-window-is-gone) ·
  [Paused, denied or another PC](#paused-access-denied-or-another-pc-answered)
- **Mac tools:** [No `winrei` in the terminal](#the-terminal-cant-find-winrei) ·
  [The agent doesn't use WinRei](#the-agent-doesnt-use-winrei)
- **Commands:** [npm and yarn](#npm-npx-yarn-or-pnpm-doesnt-start) ·
  [A file is missing](#a-file-is-missing-on-the-pc) ·
  [File conflict](#winrei-reports-a-conflict) ·
  [Output is cut off](#the-output-is-cut-off-or-says-redacted) ·
  [Lost connection](#the-connection-dropped-during-a-command) ·
  [A command doesn't stop](#a-command-doesnt-stop) ·
  [Several PCs](#winrei-asks-which-pc-to-use)
- **Windows on the screen:** [No picture](#there-is-no-picture-of-the-window)

## Windows blocks the setup file

`WinRei-Setup.exe` is not signed yet, so Windows shows an unknown publisher and
may block it. Check the [SHA-256](install.md#1-set-up-the-pc) first. If a policy
of your organization blocks the file, WinRei can't be used on that PC for now.

## Setup stops on the PC

| Message | What to do |
|---|---|
| Another program uses port 49731 or 49732 | Close that program and start setup again. |
| Windows Firewall is set to block all incoming connections | WinRei doesn't change this. Allow incoming connections for this network first. |
| This PC's policy ignores local firewall rules | An administrator of the PC has to decide this. |
| The account, network or program changed | Start setup again with the account and network that you want to use. |
| Something was left in place | Don't run setup again and don't delete anything by hand. Follow [Manual cleanup](../packaging/windows/README.md#manual-cleanup). |

If WinRei Host is installed but doesn't start, note the step number in the
message. The [list of steps](../packaging/windows/README.md#machine-setup-for-the-first-trial)
says which part failed.

## The Mac doesn't find the PC

1. Open WinRei Host on the PC. If access is paused, choose **Resume access**. A
   paused PC doesn't show up on the network.
2. Check that both are on the same network, and that the PC is on the one that
   you installed WinRei Host on. It accepts Macs only there.
3. On the Mac, allow WinRei under **System Settings > Privacy & Security >
   Local Network**.
4. Enter the address yourself. WinRei Host shows it next to the code. Some
   networks, public ones above all, don't let devices find each other.

## The code doesn't work

A code lasts two minutes, works once and allows five attempts. Hiding or closing
the window, locking the PC and pausing access cancel it. Choose
**Connect a new Mac** again and leave the window open until the Mac is
connected.

If the PC says that a Mac connected and it isn't yours, choose **Disconnect**
there.

## The WinRei Host window is gone

Locking the PC or switching users closes the window and its tray icon. Macs that
are already connected keep working. To open it again, double-click
`C:\Program Files\WinRei\WinReiHost.exe`. Don't use "Run as administrator".

## Paused, access denied or another PC answered

| `winrei` says | Meaning |
|---|---|
| `paused` | Somebody paused access. Choose **Resume access** on the PC. |
| `denied` | The PC no longer knows this Mac. [Connect it again](install.md#3-connect-them). |
| `identity-changed` | A different PC answers at this address, or WinRei Host was installed again. If you installed it again, connect with a new code. The new connection takes the place of the old one. |
| `offline` | The PC is off, asleep or on another network. |

`winrei inspect` checks the connection with a real command and a small file.

## The terminal can't find `winrei`

The command is at `~/.local/bin/winrei`. If your shell doesn't look there, add
this line to `~/.zshrc` and open a new terminal:

```sh
export PATH="$HOME/.local/bin:$PATH"
```

## The agent doesn't use WinRei

1. Open WinRei on the Mac and check under **Install tools** that the skill for
   your agent is installed.
2. Start a new session, so that the agent reads the skill.
3. Name the tool once: "Use WinRei to run the tests on my Windows PC."

## npm, npx, yarn or pnpm doesn't start

On Windows these are batch files, and they need `cmd`:

```sh
winrei run -- cmd /c npm test
```

## A file is missing on the PC

WinRei leaves out what Git ignores, dependencies such as `node_modules`, and
files that look like secrets, such as `.env`. This shows the choice without
sending anything:

```sh
winrei preview
```

Install dependencies on the PC with your project's own command, for example
`winrei run -- cmd /c npm ci`.

If the program needs a secret file, create it in the project folder on the PC.
WinRei keeps files that exist only there. After the first run, this prints the
folder:

```sh
winrei exec -- cmd /c cd
```

You can also send a file such as `.env` for a single run, unless Git ignores it.
Private keys and login files stay on the Mac even then.

```sh
winrei run --allow-once .env -- dotnet test
```

## WinRei reports a conflict

A file that WinRei sent earlier was changed on the PC. WinRei stopped before it
replaced anything, and it didn't run your command.

Open WinRei on the Mac, then **Activity**, and choose **Review conflicts**. You
can compare the versions, save a copy of the one from the PC and choose which
files the Mac version may replace. Then run your command again. The
[command guide](cli.md) has the same steps for the terminal.

## The output is cut off or says `[redacted]`

`winrei run` shows a short excerpt and hides lines that may hold a secret. This
prints all that the PC kept, unfiltered:

```sh
winrei logs --raw RUN_ID
```

Read it before you paste it anywhere, because it can contain secrets.

## The connection dropped during a command

The command keeps running on the PC. Don't start it again. Look up its ID, then
ask for the result:

```sh
winrei jobs
winrei status REQUEST_ID
```

`running` means that it hasn't finished. Only an exit code is a result.

## A command doesn't stop

`winrei cancel` asks a program to close, as if you closed its window. A program
without a window can't be asked. This ends the run and everything it started.
Unsaved work in it is lost:

```sh
winrei cancel --force RUN_ID
```

Do the same if WinRei says that the workspace is busy, although the command has
returned. Something that it started is then still running.

## WinRei asks which PC to use

With several connected PCs, WinRei doesn't guess. Open the PC in WinRei on the
Mac and choose **Set default**, or use its ID from `winrei list`:

```sh
winrei map DEVICE_ID                           # always use it for this project
winrei run --target DEVICE_ID -- dotnet test   # use it once
```

## There is no picture of the window

- **The PC is locked.** Unlock it and capture again. Your build isn't affected.
- **The app has closed.** WinRei gives the same answer as for a locked PC. Ask
  `winrei status RUN_ID` whether the app is still running.
- **The app has several windows.** List them, then name one:

  ```sh
  winrei windows RUN_ID
  winrei screenshot --window WINDOW_ID --out app.png RUN_ID
  ```

- **You started it with `winrei run` alone.** Only apps started with
  `winrei run --gui` open on the desktop.

## Still stuck?

[Report a bug](https://github.com/skt-t1-byungi/winrei/issues/new/choose).
Leave out connection codes, keys, addresses and raw logs. For a security
problem, follow [SECURITY.md](../SECURITY.md) instead.
