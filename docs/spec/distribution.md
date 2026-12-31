# Setup, agents and distribution

[Specification map](../README.md) · [Release plan](../roadmap.md) · [Checks](../acceptance.md)

Both applications are required. Settings windows can close. The core development path must not depend on a visible or continuously running Mac app.

## PKG-01

**Install on Mac** · Alpha

Distribute one DMG with the app, CLI, skill and required runtime components.
No Homebrew formula or tap. First launch offers CLI and detected agent setup,
checks that the command resolves, handles conflicts without overwriting user
content and explains permission recovery. Do not require manual shell edits on
the normal path. A compact menu bar surface covers devices, readiness, jobs,
Windows App handoff and settings. Closing it leaves the CLI usable.

Before a CLI is installed, a person or agent can use the app's bundled
command to inspect the same state and install explicitly selected tools.
Keep inspection read-only. Report partial results when permissions prevent
installation. Keep the app's existing setup and conflict protections.

## PKG-02

**Install on Windows** · Alpha

Deliver a self-contained EXE installer. Check OpenSSH, SFTP, PowerShell, Git
availability, architecture and RDP independently. Opening the EXE asks for the
approval of Windows, shows the progress and opens WinRei Host. That approval is
normally the only question. A dialog follows only for a failure, a Host that
did not open or an update where a command is running or Setup cannot tell. It says in the user's language what to do
and gives a short error number. The Host warns about an administrator account and
a public network [with each code](connection.md#con-02), where access is granted.

Only enable required services and scoped network access. Respect existing
configuration and privilege boundaries. Offer repeatable command-line setup. It
shows every change and asks before it makes one. Do not install every project's SDK.

Start required background components and enable desktop support on interactive
login, with the tray icon only. The window opens when a person starts WinRei Host
or when a new Mac waits to be seen. Settings can close. Record owned changes for selective removal or repair
including managed credentials, services, tasks, firewall rules and workspace
cleanup. Protect pre-existing tools, user edits and personal SSH configuration.

Register WinRei Host in Windows Settings under **Apps → Installed apps**.
An update adds a missing entry. Removal works without the downloaded EXE
and without quitting the tray app first. Ask before revoking all Macs, keep
project copies, and let a running command finish. Report uncertainty before
asking if activity cannot be determined. Never schedule deletion of a path
that a new installation can reuse.

## PKG-03

**One operational skill** · Alpha

Install a short shared English skill once per user. Link its directory into
the selected clients' discovery paths, preserve existing content, and repair
broken links on app moves or upgrades. Use stable installed locations outside
the mounted DMG.

| Client | User skill directory |
|---|---|
| Codex | `~/.agents/skills/winrei/` |
| Claude Code | `~/.claude/skills/winrei/` |

Support natural requests about Windows builds, tests, executables and screenshots.
Offer an [agent setup guide](../../site/install.md) that continues to the first
project in the same conversation. Leave system approvals and private code
entry to the user. Support reading the trusted skill directly when automatic
discovery is unavailable. Distinguish this from a persistent link. Keep rare
options in on-demand CLI help. Do not generate or change customer project
instruction files. The repository's own AGENTS.md serves contributors.

## PKG-04

**Language and packaging** · Alpha

Ship the GUI text, the website and its user documentation in English, Korean,
Japanese, Simplified Chinese and Traditional Chinese (Taiwan). Write each
language for its readers instead of translating line by line, with the terms of
macOS and Windows in that language. Both apps take the first of these languages
in the order that the user prefers in the operating system, or English if it has
none of them. They have no setting of their own. Use English CLI defaults, stable
language-independent error identifiers, English technical docs and a README in
each language. Deliver required WinRei runtimes with the installers.
Clearly identify OS and project prerequisites that require additional downloads.

## PKG-05

**Release trust** · Alpha

Plan macOS Developer ID signing and notarization via the owner's existing
membership. Check the app, bundled CLI, helpers and DMG. Never commit keys.

No paid Windows signing. Evaluate free publicly trusted signing when eligible.
Approval is not a launch prerequisite. If unsigned, disclose that Windows may
warn or block execution. Do not advise bypassing protective controls. Publish
verifiable provenance and integrity information. Installer trust and update
package verification are separate concerns.

Use MIT for WinRei. Audit bundled licenses and notices. Keep early work private.
Public alpha follows internal validation and an explicit publication decision.

## PKG-06

**Coordinated updates** · Later · mandatory whenever updating

From the Mac, offer update checks for app, CLI, skill and paired Windows Hosts.
Show compatible versions and outstanding approvals. User chooses installation.
Keep active jobs safe, defer disruptive updates and recover the last working
version on failure. Preserve compatible connections and report security limits.
Offline checks never block ordinary use.

From the first updater onward, require independent signed update metadata and
package verification, including Windows when its EXE lacks Authenticode.
Reject untrusted updates. No forced mid-job install.
