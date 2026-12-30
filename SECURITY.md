# Security

WinRei lets one computer run commands on another. Please read this before you
connect a Mac, and tell us privately if you find a way around it.

## Report a vulnerability

Open the **Security** tab of this repository on GitHub and choose
**Report a vulnerability**. Only the maintainers can read the report. If you
don't see that button, open an issue that asks for a private contact and says
nothing about the problem itself.

Helpful in a report:

- the commit or version, and the versions of macOS and Windows
- what somebody could do, and what they need for it, such as the same network,
  a connected Mac or an account on the PC
- steps to reproduce it, with made-up names and data

Never include a connection code, a key, a real address or a raw log. There is no
release yet, so fixes go to `main` only.

## What a connected Mac can do

- **Run any command** as the Windows account that WinRei Host was installed
  with. It can also reach files outside the project. The project folder on the
  PC keeps files in order. It is not a sandbox.
- **Possibly control the whole PC if that account is an administrator.** WinRei
  runs commands with the ordinary rights of the account and never asks for
  elevated ones. But Windows doesn't treat its admin prompt as a
  [security boundary](https://learn.microsoft.com/en-us/windows/win32/secauthz/user-account-control),
  so a hostile Mac may get around it. Pausing and disconnecting stop an honest
  Mac. They can't contain a hostile one that has already done that.
- **Capture the windows** of apps that it started through WinRei.

Install WinRei Host with a standard Windows account if you want to limit this.
Connect only Macs that you trust. **Pause access** on the PC blocks new
commands, transfers and captures, also after a restart. Programs that already
run continue. Disconnecting ends the access of one Mac only.

## How a connection is protected

The PC shows a six-digit code for two minutes. It works once and allows five
attempts. The code is the only confirmation, so whoever sees it on your network
in that time could connect first or pretend to be the PC. The PC names every new
Mac and keeps the notice until you close it.

The code is used in a key exchange (SPAKE2, RFC 9382) and is never sent. After
that, each Mac has its own key, and it refuses a PC that answers with a
different one. Files and commands travel over SSH. The key of the Mac is in its
Keychain and separate from your own SSH keys. WinRei Host accepts connections
only on the network that you approved during setup.

## Known limits

- **No outside audit.** The library behind the key exchange,
  [`spake2-go`](https://github.com/backkem/spake2-go), has never had one. So far
  only AI has reviewed the pairing, the Windows service and setup. A human review
  is [required before the first public release](docs/wire-v1.md#review-status).
- **The Windows setup file is not signed.** A matching checksum shows that a file
  is intact, not who made it.
- **Secrets are recognized by pattern.** WinRei leaves out files such as `.env`
  and private keys and hides values that look like secrets in the output. It will
  miss some. Check `winrei preview` before the first run of a project.
- **The PC has a name on the network.** On a network that Windows calls private,
  other devices can see the computer name while access isn't paused. On a public
  network WinRei uses a neutral name.
- **Your agent sees results.** Output and screenshots that it reads go to its AI
  service.
- **Programs of the same Windows account** can read the code from the screen or
  close the notice about a new Mac.

The [Windows guide](packaging/windows/README.md#known-gaps) lists further gaps of
the Host. The [protocol](docs/wire-v1.md) describes every step of a connection.
