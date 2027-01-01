# Security

WinRei lets a Mac run commands on a Windows PC. This page says how to report a
problem, how the connection is protected and what a connected Mac can do. There is a
[shorter version](https://winrei.byungi.dev/docs/security/) on the website.

## Report a vulnerability

Open the **Security** tab of this repository on GitHub and choose
**Report a vulnerability**. Only the maintainers can read the report. If you
don't see that button, open an issue that asks for a private contact and says
nothing about the problem itself.

Helpful in a report:

- the version, and the versions of macOS and Windows
- what somebody could do, and what they need for it, such as the same network,
  a connected Mac or an account on the PC
- steps to reproduce it, with made-up names and data

Leave out connection codes, keys, real addresses and raw logs. Fixes come with the
next release.

## How the connection is protected

- **The code.** The PC shows six digits for two minutes. They work once and allow
  five attempts. They are used in a key exchange (SPAKE2, RFC 9382) and never sent.
  Keep them to yourself until your Mac is connected, because whoever enters
  them first gets in, and someone who knows them could pose as the PC.
- **The keys.** After that, each Mac has its own key in its Keychain, separate from
  your own SSH keys. It refuses a PC that answers with a different one.
- **The connection.** Files and commands travel over SSH, straight between the two
  computers. The PC accepts connections only on the network that you approved during
  setup.
- **The notice.** The PC names every new Mac and keeps the notice until you close it.

## What a connected Mac can do

- **Run commands** as the Windows account that WinRei Host was installed with, including
  outside the project folder. That folder only keeps files organized. It is not a
  sandbox.
- **Capture the windows** of apps that it started through WinRei. Programs it runs can
  see whatever that account can see.
- **Use those windows.** A launch with `--control` lets the Mac read and operate the
  controls of that app. With `--input` it can also move the real mouse and press keys
  while the window is in front. Neither is on by default, and the PC doesn't ask. Both
  stop when somebody uses the PC or pauses access.

Connect only your own Macs. If the account is an administrator, treat a connected Mac
as one with access to the whole PC. WinRei runs commands with the ordinary rights of
the account and never asks for elevated ones, but Windows doesn't treat its admin
prompt as a [security boundary](https://learn.microsoft.com/en-us/windows/win32/secauthz/user-account-control).
A standard Windows account sets a tighter limit.

**Pause access** on the PC blocks new commands, transfers and captures, even after a
restart. It also ends control of app windows. Programs that already run continue.
**Disconnect** ends the access of one Mac. Neither can stop a program that has already
gained more rights on the PC.

## Known limits

- The pairing, the Windows service and setup have been
  [reviewed by AI only](docs/wire-v1.md#review-status). A review by a person is still
  open. The library behind the key exchange,
  [`spake2-go`](https://github.com/backkem/spake2-go), has had no audit.
- The Windows setup file is not signed yet. A matching checksum shows that it is
  intact, not who made it.
- Secrets are recognized by pattern. WinRei leaves out files such as `.env` and private
  keys and hides values that look like secrets in the output, but it can miss some.
  Look at `winrei preview` before the first run of a project.
- On a network that Windows calls private, other devices can see the name of the PC
  while access isn't paused. On a public network WinRei uses a neutral name.
- Output and screenshots that your agent reads go to its AI service.
- Programs running under the same Windows account can read the code from the screen or close the
  notice about a new Mac.

The [Windows guide](packaging/windows/README.md#known-gaps) has further technical
notes on the Host. The [protocol](docs/wire-v1.md) describes every step of a connection.
