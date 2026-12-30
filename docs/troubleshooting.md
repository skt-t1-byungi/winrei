# Troubleshooting

[README](../README.md) · [Install and remove](install.md) · [Commands](cli.md) · [Security](../SECURITY.md)

Find what you see. WinRei usually prints the next command to run, with the `ID`
that it needs. `winrei jobs` lists recent commands with their IDs.

- **Setup:** [Windows blocks the setup file](#windows-blocks-the-setup-file) ·
  [Setup stops](#setup-stops-on-the-pc)
- **Connection:** [The Mac doesn't find the PC](#the-mac-doesnt-find-the-pc) ·
  [The code doesn't work](#the-code-doesnt-work) ·
  [WinRei Host is gone](#the-winrei-host-window-is-gone) ·
  [The PC refuses or doesn't answer](#the-pc-refuses-or-doesnt-answer)
- **Mac tools:** [No `winrei` in the terminal](#the-terminal-cant-find-winrei) ·
  [The agent doesn't use WinRei](#the-agent-doesnt-use-winrei) ·
  [Job record error](#the-agent-cant-save-a-job-record)
- **Commands:** [npm and yarn](#npm-npx-yarn-or-pnpm-doesnt-start) ·
  [A file is missing](#a-file-is-missing-on-the-pc) ·
  [File conflict](#winrei-reports-a-conflict) ·
  [Output is cut off](#the-output-is-cut-off-or-says-hidden) ·
  [Lost connection](#the-connection-dropped-during-a-command) ·
  [A command doesn't stop](#a-command-doesnt-stop) ·
  [The project stays in use](#another-command-still-uses-this-project) ·
  [Several PCs](#winrei-asks-which-pc-to-use)
- **Windows on the screen:** [No screenshot](#there-is-no-screenshot-of-the-window) ·
  [Windows App password](#windows-app-doesnt-accept-the-password)

## Windows blocks the setup file

`WinRei-Setup.exe` is not signed yet, so Windows shows an unknown publisher and
may block it. Check the [SHA-256](install.md#1-set-up-the-pc) first. If a policy
of your organization blocks the file, WinRei can't be used on that PC for now.

## Setup stops on the PC

The message says what to do and ends with an error number, such as
`Error number 25-10048`. The first part tells you where it stopped:

| Number | What to do |
|---|---|
| 23 | Check that the PC is on the same network as the Mac. Ask your administrator if a VPN is required. |
| 25 | Check what uses port 49731 or 49732. Only retry once the port is available. |
| 26 | Windows Firewall blocks incoming connections. Check with your administrator before changing network policy. |
| 27 | A policy of this PC ignores local firewall rules. An administrator of the PC has to decide this. |
| 36 | The account, the network or the setup file changed meanwhile. Start setup again. |
| 38 | Open the setup file with a double-click, not with "Run as administrator". |

For every other number, restart the PC, sign in with the account that you
installed with and start setup again. If items are left over, don't delete them
by hand. Remove WinRei Host with [the command](install.md#remove) or follow
[Manual cleanup](../packaging/windows/README.md#manual-cleanup). All numbers are
in the [Windows guide](../packaging/windows/README.md#failures-and-error-numbers).

## The Mac doesn't find the PC

1. Open WinRei Host on the PC and choose **Connect a Mac**. If access is paused
   and a Mac is already connected, choose **Resume access** first. A paused PC
   doesn't show up on the network.
2. Check that both are on the same network, and that the PC is on the one that
   you installed WinRei Host on. It accepts Macs only there.
3. On the Mac, allow WinRei under **System Settings > Privacy & Security >
   Local Network**.
4. Enter the address yourself. WinRei Host shows it next to the code. Some
   networks, public ones above all, don't let devices find each other.

## The code doesn't work

A code lasts two minutes, works once and allows five attempts. Hiding or closing
the window, locking the PC and pausing access cancel it. Choose
**Connect a Mac** again and leave the window open until the Mac is connected.

If the PC says that a Mac connected and it isn't yours, choose **Disconnect**
there.

## The WinRei Host window is gone

Locking the PC or switching users closes the window. Macs that are already
connected keep working. After you unlock the PC, only the tray icon comes back.
Click it to open the window. If there is no icon, double-click
`C:\Program Files\WinRei\WinReiHost.exe`. Don't use "Run as administrator".

## The PC refuses or doesn't answer

| `winrei` says | What to do |
|---|---|
| Access is paused | Choose **Resume access** in WinRei Host on the PC. |
| The PC did not answer | Check that it is on, awake and on the same network as the Mac. |
| The PC does not accept this Mac | The PC no longer knows this Mac. [Connect it again](install.md#3-connect-them). |
| Another PC answered | Nothing was sent. If you installed WinRei Host again, connect with a new code. Your projects stay set up. If you didn't, find out which PC has this address now. |
| This copy of WinRei cannot use its key | Check for a changed signature. Follow the [key recovery instructions](../packaging/macos/README.md#existing-ad-hoc-pairings) before pairing again. |
| WinRei on the PC is too old | [Update the PC](install.md#update) to the version of the Mac. |

`winrei inspect` checks the connection with a real command and a small file.

## The terminal can't find `winrei`

Use `"$HOME/.local/bin/winrei"` in this session. To use the shorter name in
future terminals, you can add this line to `~/.zshrc` and open a new terminal:

```sh
export PATH="$HOME/.local/bin:$PATH"
```

## The agent doesn't use WinRei

1. Open WinRei on the Mac and check under **Install tools** that the skill for
   your agent is installed.
2. Ask the agent to use WinRei. If the skill hasn't appeared, it can
   [read the installed skill](../site/install.md#install-only-the-missing-tools)
   and continue in the same conversation. For automatic discovery, try a
   new session with user skills enabled.
3. If the agent could install only the command, select just its missing
   skill in the app. Leave any conflicting files in place.

## The agent can't save a job record

An agent may need approval to save state outside the project. Keep its
sandbox enabled and check the specific command and path.

- If `inspect` reports a permission error for `devices.lock`, it couldn't
  save the check in `~/Library/Application Support/WinRei/`. This alone
  is no reason to pair again.
- If WinRei couldn't save a job record **and nothing ran**, check disk
  space and write access to the `activity` folder inside that directory.
- If a command may have started, check `winrei jobs` and `winrei status ID`
  before doing anything else.

## npm, npx, yarn or pnpm doesn't start

On Windows these are batch files, and they need `cmd`. WinRei prints the command
to use instead:

```sh
winrei run -- cmd /c npm test
```

## A file is missing on the PC

WinRei leaves out what Git ignores, dependencies such as `node_modules`, and
files that look like secrets, such as `.env`. If your program fails, the result
names the possible secrets that were not sent. This lists everything without
sending it:

```sh
winrei preview
```

Install dependencies on the PC with your project's own command, for example
`winrei run -- cmd /c npm ci`.

For a secret that must stay on the PC, use your project's usual local secret
store. To locate the working folder after a run, use this command.

```sh
winrei exec -- cmd /c cd
```

You can also send a file such as `.env` for a single run, unless Git ignores it.
Private keys and login files stay on the Mac even then.

```sh
winrei run --allow-once .env -- dotnet test
```

## WinRei reports a conflict

Files were changed on the PC, so WinRei sent nothing and didn't run your
command. Choose which version to keep for each file.

- **In the app.** Open **Activity** on the Mac and choose **Resolve** next to the
  job. Compare the files, choose the Mac or the PC version for each and
  apply.
- **In the terminal.** List the files, then settle them. `--mac` and `--pc` take
  a path or `all`:

  ```sh
  winrei conflict ID
  winrei resolve --mac src/main.cs --pc appsettings.json ID
  ```

Every version that is replaced goes to the Trash of the Mac first. Then run your
command again. WinRei doesn't do that for you.

## The output is cut off or says `[hidden]`

`winrei run` shows the end of a long output. This prints all that the PC kept:

```sh
winrei logs ID
```

`[hidden]` takes the place of a value that may be a secret. If WinRei hid
something harmless, you can inspect `winrei logs --raw ID` privately. This can
expose secrets. Keep raw logs out of bug reports and chats.

## The connection dropped during a command

The command may still be running on the PC. Check the original request before
you run anything again.

```sh
winrei status ID
```

Only an exit code is a result. `winrei jobs` shows what the Mac heard last and
doesn't ask the PC.

## A command doesn't stop

`winrei cancel` asks a program to close, as if you closed its window. A program
without a window can't be asked. This ends the run and everything it started.
Unsaved work in it is lost:

```sh
winrei cancel --force ID
```

## Another command still uses this project

A project runs one command at a time. Find the other one with `winrei jobs`, then
wait for it or cancel it. If your command has already returned, something that it
started is still running. `winrei cancel --force ID` ends that too.

**The PC restarted or lost power during a command.** Run your next command as
usual. After a restart nothing of the old command can still be running, so
WinRei frees the project. It doesn't repeat the old command, whose result stays
unknown.

**WinRei Host failed during a command.** Programs of that command may still be
running, and `cancel` can't find out. Only a restart of the PC frees the project.
Save open work there first and choose **Restart**. **Shut down** may not be
enough, because Windows can bring back part of its earlier state.

If the project is still in use after a restart, update WinRei Host. As a last
resort, disconnect the PC on the Mac and connect it again. The project then goes
to a new folder on the PC. Dependencies and files that exist only on the PC stay
in the old one.

## WinRei asks which PC to use

The first PC that you connect becomes the default. If you disconnect it and several
remain, WinRei doesn't guess. Choose one by its name from `winrei list`:

```sh
winrei default STUDIO-PC                      # use it for all projects
winrei map STUDIO-PC                          # always use it for this project
winrei run --target STUDIO-PC -- dotnet test  # use it once
```

## There is no screenshot of the window

- **The PC is locked.** Unlock it and capture again. Your app keeps running.
- **The app has closed.** WinRei says so and names the exit code.
  `winrei logs ID` may show why.
- **The app has several windows.** List them, then name one:

  ```sh
  winrei windows ID
  winrei screenshot --window WINDOW --out app.png ID
  ```

- **You started it with `winrei run` alone.** Only apps started with
  `winrei run --gui` open on the desktop.

## Windows App doesn't accept the password

Remote Desktop takes the password of the Windows account, never the PIN. WinRei
fills in the user name and says which password it is. If the name is missing,
update both apps and choose **Check again** in WinRei on the Mac. WinRei doesn't
name an account of a domain or an organization. Sign in to such a PC the way
your administrator tells you. Type a name that contains `&` or `%` yourself.

After **Open**, choose **Set password…** in the same row:

- **Microsoft account.** The page to change it opens in the browser of the Mac.
  Then sign in once at the PC with the new password instead of the PIN. Until
  then the PC may accept only the old one. If it offers no password there, first
  turn off **only allow Windows Hello sign-in** in its sign-in options.
- **Account of that PC.** The sign-in options open on the screen of the PC.
  Unlock it first. An account without a password can't sign in remotely.

WinRei never asks for this password. Windows App can remember it.

## Still stuck?

[Report a bug](https://github.com/skt-t1-byungi/winrei/issues/new/choose).
Leave out connection codes, keys, addresses and raw logs. For a security
problem, follow [SECURITY.md](../SECURITY.md) instead.
