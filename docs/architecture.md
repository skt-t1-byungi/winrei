# Architecture and engineering risks

[Map](README.md) · [Product contract](spec/product.md) · [Acceptance](acceptance.md)

**Design baseline.** The diagrams describe responsibilities and evidence flow.
The [v1 adapter contract](wire-v1.md) pins the control format for joint review.
Process layout and storage implementation remain platform concerns.

For source ownership and integration, see [parallel development](development.md).
For how the client and Host agree on observable outcomes, see
[shared contracts](contracts.md).

```mermaid
flowchart TB
  subgraph MAC["Mac · source of truth"]
    AI["Claude Code or Codex"] --> SK["One user skill"] --> CLI["winrei CLI"]
    Human["Developer"] --> CLI
    Human --> GUI["MyGo · menu bar and setup"]
    CLI --> Core["Shared Go core"]
    GUI --> Core
    Tree["Working files"] --> Core
  end
  subgraph PC["Paired Windows PC"]
    HostUI["MyGo · tray and settings"] --> Host["WinRei Host · enrollment and policy"]
    SSH["OpenSSH and SFTP"]
    Jobs["Managed execution and result records"]
    Files["Dedicated workspace"]
    Desk["Interactive session helper"]
    SSH --> Files
    SSH --> Jobs
    Host -. authorizes .-> Jobs
    Host -. authorizes .-> SSH
    Jobs --> Files
    Jobs --> Desk
  end
  Core <-->|paired identity| Host
  Core <-->|verified transfer and control| SSH
    Human --> RDP["Windows App"]
    RDP -. optional RDP .-> Desk
```

The RDP line denotes access to the user's desktop. Windows App connects to
the Windows RDP host. It does not provide a shell, a file-sync protocol or an
API for WinRei's desktop helper.

## Ownership

| Component | Owns | Delegates |
|---|---|---|
| Agent or developer | Tool choice, build order, tests and diagnosis | Execution and evidence to the CLI |
| Mac core | Target resolution, source selection, transfer, result retrieval | Presentation to CLI and GUI |
| Windows Host | Enrollment, local controls, recovery and instance ownership | Authentication transport to existing OS facilities where possible |
| Background execution | Run identity, streams, exit and cancellation records | Compilation and tests to project tools |
| Desktop helper | User-session launch, window identity and capture | Login, unlock and secure elevation to the user |

Prefer **Go** for the core, both GUIs, Host and CLI whenever user experience is
equivalent. Confine any platform-language code to a demonstrated capability gap.
Share behavior through a single repository and common core. Avoid separate CLI
and GUI business logic. No second model, remote build recipe engine or new
cloud control plane.

## MyGo Native UI

[Decision D-001](changes.md#subsequent-decisions) selects
[MyGo Native UI](https://mygo.run/docs/ui) for the Mac app and the Windows
Host interface. Build views in Go with `ui.View` and MyGo widgets. Use the
system menu bar and tray for desktop entry points. MyGo renders the views
itself. The [HTML boards](design/README.md) are design references only.

Keep MyGo in the presentation layer. On Mac the CLI and app call the same
core. On Windows the interactive UI presents Host state and requests actions.
The Host enforces authorization and pause even when settings are closed.
Keep background work and desktop capture independent of UI lifetime.
Projects running through WinRei remain free to use any framework (PRD-02).

## A request with a lost connection

```mermaid
sequenceDiagram
  participant A as Mac CLI
  participant W as Paired Windows Host
  participant P as Project command
  A->>W: Verify device and select workspace
  A->>W: Transfer eligible changes and verify input
  W-->>A: Workspace ready
  A->>W: Submit one identified execution
  W->>P: Launch under approved identity
  W-->>A: Accepted with run reference
  Note over A,W: Mac sleeps or network drops
  P-->>W: Output and exit status
  A->>W: Reconnect and query existing run
  W-->>A: Result or explicit uncertainty
```

If the acknowledgement itself is lost, reconcile by a stable request identity
before any resubmission. An inaccessible record is an unknown outcome. The
transport closing alone cannot own the Windows process lifetime. Keep ownership,
completion and cancellation observable independently of the foreground CLI.

## Decisions that constrain implementation

- **Authentication and pause.** Q60, Q63 and Q75 require an installed Host and
  easy pairing, separate Mac credentials and pause enforcement even over reused
  channels. Reusing personal SSH credentials as the sole WinRei identity could
  bypass a pause. A lost Host must not restore authority that a user withdrew.
- **File ownership.** Q67–69 require fast incremental transfers without destroying
  remote edits. A plain destination mirror cannot distinguish a generated output
  from a retired source. Demonstrate preservation before selecting the engine.
- **Desktop boundary.** Q74 and Q79–83 require user-session evidence. A successful
  SSH command cannot attest to the visible desktop. Distinguish login, lock,
  window availability, capture and RDP handoff.
- **Small interface.** Q39–50 keep one general execution path. Replacement is an
  option on run. Avoid project-specific subcommands and duplicate MCP definitions.

## Engineering questions to prove

The GUI framework is selected. Verify the following on the target platforms.

| Evaluation | Evidence needed |
|---|---|
| MyGo Native UI (PKG-01, PKG-02, PKG-04) | Check first run, menu bar and tray, window closure, Korean IME, English and Korean labels, keyboard navigation and screen readers on each OS. Verify installation and startup on clean profiles (AT-03). |
| Pairing implementation | Independent review of the established enrollment method, device binding, limited attempts, expiry, revocation and least privilege. Never use the six digits as a permanent credential. |
| SFTP with bundled rclone or another client | Validate host identity, rapid rewrites, spaces and Unicode, links, path collisions, transfer interruption and preservation of remote-only files. Compare installed size and license obligations. |
| Windows worker and session bridge | Demonstrate keep-running, cancellation and safe replacement with two same-name processes. Test locked and disconnected sessions separately. |
| App packaging and update trust | Prove signed Mac artifacts, permissions recovery, offline behavior, update rejection and rollback. Validate the exact Windows installer on clean profiles. |

## Primary references

- [Windows OpenSSH key management](https://learn.microsoft.com/en-us/windows-server/administration/openssh/openssh_keymanagement) and [server configuration](https://learn.microsoft.com/en-us/windows-server/administration/openssh/openssh_server_configuration) describe account and key boundaries.
- [Microsoft desktop test guidance](https://learn.microsoft.com/en-us/azure/devops/pipelines/test/ui-testing-considerations?view=azure-devops) and [window capture](https://blogs.windows.com/windowsdeveloper/2019/09/16/new-ways-to-do-screen-capture/) inform session testing.
- [rclone SFTP](https://rclone.org/sftp/) and [sync behavior](https://rclone.org/commands/rclone_sync/) inform transfer experiments.
- [Apple local network privacy](https://developer.apple.com/documentation/technotes/tn3179-understanding-local-network-privacy) is relevant when both discovery and manual LAN entry fail.
- [Claude Code skills](https://code.claude.com/docs/en/skills) and [Codex skills](https://developers.openai.com/codex/skills/) describe client discovery. Verify actual supported client versions before release.
