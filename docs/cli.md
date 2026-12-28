# CLI and agent interaction

[Specification map](README.md) · [Run contract](spec/execution.md) · [Skill distribution](spec/distribution.md)

**Private Mac preview.** `winrei help` lists the implemented grammar. The CLI
and the app share the [authenticated v1 client](wire-v1.md), and the Mac app
installs both. Pairing has AI reviews only,
[accepted for private use](wire-v1.md#review-status). Never import a test key
or personal SSH identity.

- `list` and `jobs` read saved state, `setup` checks tool links and `discover`
  looks for Bonjour candidates.
- `preview` reviews the local directory without grants. Add `--target ID` to
  include that pairing's remembered permissions.
- `inspect` checks a disposable command and a temporary file round trip
  including removal. A successful connection alone does not mark the PC ready.
- `pair` connects with the code from the PC and asks nothing else. Anybody who
  can run it with that code can connect, so treat the code like a password.
- `pair` also repairs a PC that was installed again at the same address. Before
  it reads the code from the pipe, it prints to stderr how the PC will show this
  Mac, and the ID, default and project choices of the stored PC. If several share
  the address, it replaces none. Afterwards it prints which stored PC was
  replaced or kept, and whether the PC may hold an older entry of this Mac.
- `revoke` ends local use at once and exits 0. If the PC did not answer, it says
  that the removal is unconfirmed. The app or a later `inspect` from the same
  build finishes it, and `run` and `exec` try it on the side. If this copy
  can't use the key, remove the Mac on the PC.
- `unlink --codex`, `--claude` or `--cli`, alone or combined, removes selected
  managed links. Version caches, shell profiles and device data stay. If
  another tool comes first on PATH, use the CLI by its absolute path.

Place options before positional arguments. Use `--project DIR` for a specific
checkout and `--target ID` to override the local mapping. For `run`, separate
the program with `--`. Use `--json` for structure or `--raw` for potentially
sensitive unfiltered bytes. Request `--no-retain` to disable Host log retention.

- The optional `winrei.yaml` accepts only `exclude` (root-relative Go
  `path.Match` patterns) and `architecture` (`x64` or `arm64`). Omit the
  file when defaults suffice. There are no project-defined build commands.
- After explicit approval, `run --allow-once PATH -- PROGRAM` permits one
  sensitive input. `allow --target ID PATH` persists that exception for this
  pairing and checkout. `forget --target ID PATH` removes it. Git exclusions,
  private keys and authentication paths remain protected. Review all inputs.
  Pattern detection cannot identify every secret.
- List pending paths with `conflict --list REQUEST_ID`. Each choice, such
  as `REQUEST_ID:2`, identifies one reviewed version. A bare request ID
  selects only the first conflict. Use `conflict CHOICE` to inspect it,
  `diff --out NEW_FILE CHOICE` for a private comparison or
  `recover --out NEW_FILE CHOICE` for a PC copy outside the project.
  After explicit review, repeat `--resolve CHOICE` once per selected file.
  Unapproved PC edits block the commit. A new edit requires a fresh review.
- Use `status REQUEST_ID` after a lost acknowledgement. A cancellation
  request can return `running`. Check again before assuming termination.
  `running` with CLI exit 0 means that the PC answered, not that the command
  passed. Only `exited` with its exit code is a result.
  A console program cannot be asked to close. `cancel --force ID` ends that
  run and its children, and also clears children that keep the workspace busy
  after the command returned. Unsaved work in that run is lost.
  For v1, the selected PC must match a requested architecture. Choose the
  PC explicitly if necessary. A mismatch stops before transfer or replacement.
- The Mac activity view also supports comparing text up to 256 KiB per
  version, saving a PC copy and applying selected managed Mac files after
  confirmation. On v1, review all outstanding managed PC edits together or
  resolve them on the PC first. Applying a decision does not rerun the command.

## Choose the smallest operation

| Intent | Example | Transfer |
|---|---|---|
| Resolve ambiguity | `winrei list` | None |
| Inspect an approved PC | `winrei inspect` | Disposable file only |
| Execute using current Mac edits | `winrei run -- dotnet test` | Verify changes first |
| Query existing Windows state | `winrei exec -- git --version` | None |
| Open or replace an owned app | `winrei run --gui --replace -- '.\out\Example.exe'` | Verify changes first |
| Retrieve a selected window | `winrei screenshot --window ID --out NEW.png RUN_ID` | Requested image only |
| Diagnose a failure | `winrei logs <run-id>` | Scoped log |
| Bring back a requested output | `winrei pull --out NEW_FILE <remote-path>` | Selected artifact |
| Ask for human inspection | `winrei desktop` | Optional Windows App handoff |

The examples assume an approved, unambiguous target. Angle brackets are
placeholders. Quote Windows paths at the Mac shell boundary. A launch request
does not implicitly build. Stop an owned process before a separate build if
it locks the binary. Never replace by image name.

## Agent loop

The [installed skill](../skills/winrei/SKILL.md) describes the common loop. Keep
troubleshooting and unusual options in `winrei help`.

1. Read the project's instructions and select the existing command.
2. Call run directly. Avoid routine list, inspect, sync and logs calls when
   the target and tool are known.
3. On success use the compact receipt. On failure read the relevant excerpt,
   request detail only when needed, edit the Mac source and retry deliberately.
4. If visual proof was requested, capture the current window of the intended app.
   Report a blocked visual check separately.
5. Name the actual device, architecture and verification status. A Mac, WSL or
   emulated run is no native Windows pass.

## Example evidence

`winrei run --json` prints one receipt. Fields without a value are left out.

```json
{
  "state": "exited",
  "request": "example-request",
  "device": "lab-pc",
  "workspace": "example-workspace",
  "run": "example-42",
  "arch": "x64",
  "input": "example-input",
  "sent": 1,
  "deleted": 0,
  "exitCode": 1,
  "elapsedMs": 18400,
  "logRef": "example-42",
  "stdout": "",
  "stderr": "Test failed in settings_test.go",
  "stderrTruncated": true
}
```

A missing exit code, a failed transfer, a refused replacement and a completed
program returning a failure code need distinguishable outcomes. Empty stdout
is valid. An interrupted connection does not prove cancellation. Long-running
programs return an instance reference before completion.
