# CLI and agent interaction

[Specification map](README.md) · [Run contract](spec/execution.md) · [Skill distribution](spec/distribution.md)

**Private Mac preview.** Use `winrei help` for the implemented grammar.
`preview` reviews the local directory without grants. Add
`--target ID` to include that pairing’s remembered permissions. `list` and `jobs`
read saved state, `setup` checks tool links and `discover` looks for Bonjour
candidates. Installation is in the Mac app. Use `winrei unlink --codex`,
`--claude` or `--cli` to remove selected managed links. Flags can be combined.
If another tool comes first on PATH, use the installed CLI by its absolute
path. Unlinking preserves version caches, shell profiles and device data. The CLI and app share the
[authenticated v1 client](wire-v1.md). New pairing is unavailable pending
review of the enrollment provider and bootstrap profile. A fresh install
cannot run remote tasks yet. Never import a test key or personal SSH identity.
For a previously approved PC, `inspect` checks a disposable command and a
temporary file round trip including removal. A successful connection alone
does not mark the PC ready.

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

1. Read the project's instructions and select the existing command.
2. Call run directly. Avoid routine list, inspect, sync and logs calls when
   the target and tool are known.
3. On success use the compact receipt. On failure read the relevant excerpt,
   request detail only when needed, edit the Mac source and retry deliberately.
4. If visual proof was requested, launch the intended app and capture its
   current window. Report a blocked visual check separately.
5. Include actual device, architecture and verification status. Do not claim
   a native Windows pass based on Mac, WSL or emulated execution.

## Example evidence

```json
{
  "run": "example-42",
  "device": "lab-pc",
  "arch": "x64",
  "state": "exited",
  "exitCode": 1,
  "output": "Test failed in settings_test.go",
  "truncated": true,
  "logRef": "example-42"
}
```

A missing exit code, a failed transfer, a refused replacement and a completed
program returning a failure code need distinguishable outcomes. Empty stdout
is valid. An interrupted connection does not prove cancellation. Long-running
programs return an instance reference before completion. Keep stderr, stdout
and process state available independently of any display summary.

The installed skill should describe this common loop briefly. Keep troubleshooting
and unusual options in help. Do not copy these design notes into every prompt.
