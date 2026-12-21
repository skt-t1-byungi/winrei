# Windows Host · private preview

[Windows v1 connection evidence](connection.md) · [Current Windows design](design.md) · [Local handoff](handoff.md) · [English and Korean quick start](guide.txt) · [Windows UI and Mac comparison](ux.md) · [Initial native evidence](verification.md) · [MyGo QA](../../internal/host/hostui/README.md) · [First physical connection](../../docs/first-pair.md)

The EXE installs a per-user tray and settings app. Mac pairing and network
access are unavailable. Local tests exercise the Windows job and desktop
workflows. This preview leaves OpenSSH, personal credentials, firewall
rules, services and RDP policy untouched.

## Build

Use a clean Windows x64 checkout with Go 1.27.3 and Git. Choose a fresh
private output directory outside the checkout.

```powershell
$out = Join-Path $env:TEMP ([guid]::NewGuid().ToString("N"))
./packaging/windows/build.ps1 $out
$exe = Join-Path $out 'WinRei-Setup.exe'
Get-FileHash -LiteralPath $exe -Algorithm SHA256
& $exe --inspect | Out-String
& $exe --self-check | Out-String
& $exe --pair-check | Out-String
```

The read-only `--pair-check` reports local prerequisites. Check `Ready`
and `Blockers`. A successful probe alone grants no access. See the
[Windows handoff](../../docs/first-pair.md#work-that-can-start-in-parallel).

The build runs a fixed local self-check against the packaged binary before
writing checksums. It uses a temporary policy, the two-file proposal from
Mac #9 and a child running only `--help`. It checks the v1 workspace lease,
verified readback, duplicate refusal, retirement, pause and revocation.
It makes no network connection.
`--inspect` reports the local session, service and account category with
suggested next checks. It neither starts a service nor authorizes access.

Keep the EXE with `NOTICES.txt`, `BUILD.txt`, `README.txt` and `SHA256SUMS`.
The checksum detects changes but cannot authenticate a publisher.
**Unsigned**. Windows may warn or block execution. Follow device policy.

## Per-user setup

Launch the EXE to review changes and choose the system language, English
or Korean. Install registers the current user's sign-in entry. Select Done
to leave the app in the tray or open settings. Expand PC environment details
to check the local tools and refresh their status. Missing tools require no
action in this preview. For explicit diagnostics before setup, use `--inspect`.
The installed path is `%LOCALAPPDATA%\WinRei\WinRei-Host.exe`. Click the
tray icon for a status summary and choose Open settings. Right-click for
pause, resume and quit. The panel omits names and credentials.

When the original receipt and binary match, Repair can restore a missing
sign-in entry. The same external build can restore a missing app file.
The external installer's `--install` option starts the tray and can restore
a missing executable or registration from the same build. Use PowerShell
`Start-Process -Wait -PassThru` to check the GUI installer's exit code.
A changed binary, conflicting sign-in entry or damaged receipt can block
setup. Preserve affected files and inspect ownership before proceeding.

Quit the Host before running the **external** installer with `--uninstall`.
Removal checks the binary digest and exact registration, removes only
owned entries and pauses retained policy. State, receipts, logs, workspaces
and unrelated files remain for review. A newer build requires deliberate
removal of the old build. No automatic rollback or migration is claimed.

## Local execution boundary

The harness accepts a principal and selected manifest. It reuses the
repository input calculation and foreground examples. The v1 adapter tests
use ephemeral SSH keys, approved synthetic identities and an isolated Windows worker.
Machine setup, real enrollment and trusted worker launch are still pending.
Approved programs run with the signed-in user's permissions. Workspaces are not a sandbox.

- Policy, accepted manifests, receipts and logs use per-user DPAPI. New
  operations check pause and revocation. The local enrollment controller
  allows five attempts in two minutes around an injected exchange.
- Reuse requires matching hashes and lengths. Windows edits need review
  before replacement. Artifact reads are limited to 64 MiB.
- Look up uncertain requests by original key. A direct process exit can
  coexist with a surviving descendant holding the workspace lease. Explicit
  force approval is required to stop the remaining owned family. A worker
  crash or blocked receipt write can leave a workspace locked for manual
  reconciliation. The local API can release a stale job's fence after a
  proven later boot with lower uptime and matching enrollment, receipt,
  input and run ID. It preserves the original outcome and replay refusal.
  Inconclusive cases remain blocked. Never resubmit automatically.
- Each stream returns up to 64 KiB. Retention keeps eight log pairs per
  workspace, up to 4 MiB per stream. Truncation and read failure are
  distinct. No-retain saves the outcome without raw output.
- Window evidence requires an eligible unlocked desktop and a live managed
  process. The renderer can time out. No whole-display fallback is used.
