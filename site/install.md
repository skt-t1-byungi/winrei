# Set up WinRei with Codex or Claude Code

Set up WinRei on the user's Apple Silicon Mac (macOS 14 or later).
Reuse working tools and connections. Explain what the user needs to do on
Windows, or tell them when there's nothing left to do there. Leave Windows
approval and code entry to the user. Never ask for the code in chat.

For the website's setup request, stop after checking the connection. Only
transfer files or run the user's project if they ask. They can ask in the
same chat. See [Install WinRei](https://github.com/skt-t1-byungi/winrei/blob/main/docs/install.md)
for manual setup.

## Start with what is there

Use a trusted copy of WinRei. Check for the Mac app, usually
`/Applications/WinRei.app`. Never run an unknown program just because it is
called `winrei`. If the user already has a working CLI, keep it and its PCs.

<!-- distribution -->
**No download is available yet.** For a missing app or Host, use the
[WinRei source build instructions](https://github.com/skt-t1-byungi/winrei/blob/main/CONTRIBUTING.md#build). Build both apps
from the same commit on their respective systems. If you lack repository or
Windows access, give the user the exact remaining step. Don't ask for a token,
fetch a third-party installer or run a script from a web page. Explain any
extra dependencies or signing steps and get approval first. Let the user
handle system prompts. Never bypass a protection.
<!-- /distribution -->

For a new Mac install, verify the locally built DMG, open it and copy
WinRei.app to Applications without replacing an existing app. Use the copy
outside the mounted image. Keep the original app and CLI for an existing
[ad hoc pairing](https://github.com/skt-t1-byungi/winrei/blob/main/packaging/macos/README.md#existing-ad-hoc-pairings).

## Install only the missing tools

Use the trusted app's actual path. Its bundled command works before anything
is on PATH. Start with the read-only check.

```sh
bundle="/Applications/WinRei.app/Contents/Resources/winrei"
"$bundle" setup --json
```

Check `CLIState` and the current agent's `CodexState` or `ClaudeState`.
Explain which user links will change. Include only flags for `missing`
tools in the requested setup. For example, on a new profile choose **one**
of these commands.

| Current agent | Command | Installed instructions |
|---|---|---|
| Codex | `"$bundle" link --cli --codex --json` | `~/.agents/skills/winrei/SKILL.md` |
| Claude Code | `"$bundle" link --cli --claude --json` | `~/.claude/skills/winrei/SKILL.md` |

- Reuse `installed` tools. `update` means the app has different bytes. Keep
  the working copy. Ask before a repair or replacement.
- For `blocked`, leave the existing entry alone. Explain the conflict.
  Other tools can be selected separately. Never execute a conflicting CLI
  or read an unverified skill.
- If the app predates `link`, use **Install tools** in the app. If only the
  trusted CLI remains, use its `setup --json` to check existing tools.
- Check the returned states even on failure. A sandbox may allow the CLI
  and deny the skill. Look at `setup` in the error or repeat the read-only
  check. Report what worked. Use normal permission prompts or have the user
  select just the missing tools under **Install tools** in WinRei.app.
  Never disable a sandbox or try another write path.
- Use the short command below only when `OnPath` is true. If the managed
  CLI is installed but off PATH, use `"$HOME/.local/bin/winrei"` instead,
  including in instructions for the user. If `CLIState` is `blocked`,
  proceed only with an independently verified existing CLI by absolute
  path. Without a trusted working CLI, stop before connecting. Leave shell
  profiles and project files alone.
- If the agent hasn't picked up its installed skill, read the managed file
  in the table and continue here. If only the skill link failed, read
  `Contents/Resources/skill/SKILL.md` in the trusted app when permitted.
  Distinguish this one-session use from installation or automatic discovery.

## Connect once

A restricted session may need permission to reach the PC on the local
network and [save WinRei state](https://github.com/skt-t1-byungi/winrei/blob/main/docs/troubleshooting.md#the-agent-cant-save-a-job-record).
Use the agent's normal approval flow for the specific command.

Run `winrei list --json`. Use the intended connected PC. If the choice is
unclear, ask and use `--target NAME` for that PC. Never switch on a failure.
Skip installation and pairing for a working connection.

If a new connection is needed, have the user do the following privately.
A paired Mac can run **any command as the Windows user**, including outside
the project. Never ask for the code in chat, read it from a screen, put it
in a command or collect it in a log.

1. On a trusted network shared with the Mac, sign in to Windows 11 x64 as
   the intended user. If Host is missing, [open the unsigned setup file and
   approve the Windows prompt](https://github.com/skt-t1-byungi/winrei/blob/main/docs/install.md#1-set-up-the-pc).
2. Choose **Connect a Mac** in WinRei Host. Keep the window open. Enter the
   code directly in the Mac app for a matching Developer ID build. For an
   ad hoc build, use the [private terminal steps](https://github.com/skt-t1-byungi/winrei/blob/main/docs/install.md#3-connect-them)
   with the installed CLI instead. Verify the Mac name on the PC.

Ask only for confirmation that the connection is complete. Resume in this
chat. Run `winrei inspect --json` to check the selected PC,
command execution, temporary file round trip and desktop state. Report any
blocker before attempting the project. A locked desktop can still allow a build.

## When the user asks to run a project

Work from the project root. Check the project's own build instructions and `winrei preview` before the
first transfer. Use Git on the Mac for a Git checkout. Keep secrets excluded.
Check only project prerequisites that matter on this PC. Explain a missing
SDK, the proposed version and changes, then ask before installing anything.

Use `winrei run -- PROGRAM ARG...` for the project's build or tests. If the
result is unclear, check `winrei status ID` before considering another run.
For a GUI, launch with `winrei run --gui -- PROGRAM ARG...`, select the app's
window with `winrei windows ID` and capture it with
`winrei screenshot --window WINDOW --out NEW.png ID`. Use the launch ID and
a new local filename. Inspect the image and show it to the user. If Windows
locked after launch, retry just that capture after unlock while the same
window exists. For a console project, report its actual output and exit code.

Name the PC and architecture, what ran, what was verified and what remains.
Report build, launch and capture separately. See [troubleshooting](https://github.com/skt-t1-byungi/winrei/blob/main/docs/troubleshooting.md)
for a blocked step and [CLI help](https://github.com/skt-t1-byungi/winrei/blob/main/docs/cli.md) for details.
