# Install and remove WinRei

[README](../README.md) · [Troubleshooting](troubleshooting.md) · [Commands](cli.md) · [Security](../SECURITY.md)

Check [Releases](https://github.com/skt-t1-byungi/winrei/releases) for an
alpha. Download `WinRei.dmg`, `WinRei-Setup.exe`, `SHA256SUMS` and
`NOTICES.txt` from **the same release**. On the Mac, compare the output of
`shasum -a 256 WinRei.dmg` with the DMG entry in `SHA256SUMS`. Check Windows
as described below. Stop on a mismatch. Use the Developer ID pairing path
for the published Mac app.

If there is no release, [build both apps from source](../CONTRIBUTING.md#build)
at the same commit. To pair in the Mac app and use
that connection from your agent, follow the [Mac signing guide](../packaging/macos/README.md).
With the default ad hoc build, pair in your own terminal in [step 3](#3-connect-them).

You can [ask Codex or Claude Code to set up WinRei](../README.md#set-up-with-ai)
and keep working in the same chat. The [agent guide](../site/install.md) also
shows how to install individual Mac tools from a terminal. Approve Windows
setup yourself and enter the code privately on the Mac.

## What you need

- An Apple Silicon Mac with macOS 14 or later.
- A Windows 11 x64 PC, with the tools that your project needs to build and run.
  Windows Home has not been tested yet.
- Both on the same network. Use one where you trust the other people, because
  whoever sees the connection code there can use it.

## 1. Set up the PC

Sign in to Windows with the account that should run your commands, and join the
network that you share with the Mac. Setup uses exactly this account and this
network. To change either later, remove WinRei Host and install it again.

1. Double-click `WinRei-Setup.exe` in File Explorer. Don't use
   "Run as administrator".
2. Accept the Windows admin prompt. Setup asks nothing else.
3. Wait until the small window with the progress closes. WinRei Host opens.

Setup adds only this:

| What | Why |
|---|---|
| `C:\Program Files\WinRei` | The program |
| The service `WinReiHost` | Starts with Windows and accepts your Macs |
| A startup entry | Opens the tray icon when you sign in |
| Two firewall rules, TCP 49731 and 49732 | Let your Mac in, from this network only |

OpenSSH, your SSH keys and the Remote Desktop settings stay as they are. To
read the full list before you install, open PowerShell in the folder with the
setup file. This changes nothing:

```powershell
.\WinRei-Setup.exe --machine-plan | Out-String
```

**The setup file is not signed.** Windows may warn about it or block it. Compare
it with `SHA256SUMS`, which the build writes next to it:

```powershell
Get-FileHash .\WinRei-Setup.exe -Algorithm SHA256
```

A match means that the file arrived unchanged. It doesn't prove who made it. If
your organization blocks unsigned programs, follow its rules.

## 2. Set up the Mac

1. Open `WinRei.dmg`, drag WinRei to Applications and open it from there.
2. Under **Install tools**, choose the `winrei` command and the agents that you
   use. Then select **Install selected**.
3. Allow access to the local network when macOS asks. WinRei uses it to find
   your PC.

| Choice | Installed at |
|---|---|
| `winrei` command | `~/.local/bin/winrei` |
| Skill for Claude Code | `~/.claude/skills/winrei/` |
| Skill for Codex | `~/.agents/skills/winrei/` |

WinRei doesn't edit your shell profile or the instruction files of your
projects. If the terminal can't find `winrei`, see
[Troubleshooting](troubleshooting.md#the-terminal-cant-find-winrei).

## 3. Connect them

1. **On the PC**, open WinRei Host from its tray icon and choose
   **Connect a Mac**. A six-digit connection code appears for two minutes. Leave
   the window open, because hiding it cancels the code.
2. **On the Mac**, use the method for your build.
   - **Developer ID** — Choose the PC under **Nearby PCs** in the app or enter
     its address. Type the code and choose **Connect**.
   - **Ad hoc** — For agent or terminal use, skip pairing in the app. Run this
     in your own zsh terminal. Enter the PC address and then the code at the
     prompts. If the command is off PATH, replace `winrei` below with
     `"$HOME/.local/bin/winrei"`. The code stays out of the command history.

     ```zsh
     (
       read -r 'pc_address?PC address: ' || exit 1
       read -rs 'pair_code?Connection code: ' || exit 1
       printf '\n' >&2
       printf '%s\n' "$pair_code" | winrei pair --code-stdin "$pc_address"
     )
     ```

     Use that same CLI for agent commands, inspection and disconnection.
     The ad hoc app cannot use the CLI's key.
3. **On the PC**, check the name of the Mac that connected. Choose **Close** if it
   is yours. Choose **Disconnect** if you don't know it.

The code is the only confirmation. Whoever enters it first gets access, so keep
it out of chats and shared screens. Connect only your own Macs, because a
connected Mac can [run any command](../SECURITY.md#what-a-connected-mac-can-do)
as your Windows account.

Run `winrei inspect` from the paired CLI to check the connection. The first
PC becomes the default. Use `winrei list` to see your PCs.

## 4. Try it

Go to a project on the Mac. See how many files would be sent and which
are left out, without sending anything. Add `--json` to list them all:

```sh
winrei preview
```

Then run a command that your project already has, for example:

```sh
winrei run -- dotnet test
```

Or ask your agent:

> Build this app on my Windows PC and show me its first window.

The first run sends eligible files. Git exclusions, project rules and
[secret checks](troubleshooting.md#a-file-is-missing-on-the-pc) still apply.
Later runs send only what changed.
Everything else that `winrei` can do is in the [command guide](cli.md).

## Update

Update both sides together. An older Mac app may not find a newer PC again after
its address changes.

- **PC.** Open the new `WinRei-Setup.exe` and accept the prompt like the first
  time. Let running commands finish first. Setup asks before updating if
  work is running or it cannot check, for example when another account
  approves the update. Connected Macs, the pause state
  and your workspaces stay. If the new version fails to start, setup tries to
  restore the previous one. See [update recovery](../packaging/windows/README.md#machine-setup-for-the-first-trial)
  if setup reports a failure.
- **Mac.** Replace WinRei in Applications and open it. **Install tools** then
  offers the new command and skill.

Before replacing an ad hoc build, keep the original CLI and
[remove its grant](../packaging/macos/README.md#existing-ad-hoc-pairings).
A new signature cannot read the original key.

## Remove

For a full uninstall, start on the Mac with all paired PCs online.

1. **Disconnect every PC.** In **Devices**, select a PC and choose
   **Disconnect…**, then **Disconnect**. For CLI pairings use `winrei list`
   and `winrei revoke NAME` with the original CLI. Check each PC's list too.
   A PC can disappear from the Mac before the PC confirms removal.

   If any removal is pending, keep the original binaries, tool links and
   `~/Library/Application Support/WinRei`. When the PC is back, run
   `winrei inspect` with the same build. If the original key is unavailable,
   [remove that Mac on the PC](../packaging/macos/README.md#existing-ad-hoc-pairings).
   Resolve outstanding removals before continuing.
2. Remove the command and both skills:

   ```sh
   winrei unlink --cli --codex --claude
   ```

3. Quit WinRei and move it to the Trash. The support folder retains settings,
   cached tools and past jobs. Keep it if you might need those records.
4. **On the PC**, quit WinRei Host from its tray icon. Then open PowerShell in
   the folder with the setup file, run this and confirm:

   ```powershell
   .\WinRei-Setup.exe --machine-remove
   ```

This ends the access of every Mac and removes the program, the service, the
startup entry and the firewall rules. The copies of your projects stay in
`%LOCALAPPDATA%\WinReiWorker`. Check them for results that you still need before
you delete that folder.

Don't delete `C:\Program Files\WinRei` by hand. Setup keeps its records there
and needs them to remove the rest.

## Licenses

The licenses of the parts that WinRei includes are in
`Contents/Resources/Notices.txt` inside WinRei.app and in `NOTICES.txt` next to
the Windows setup file.
