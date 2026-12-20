# CLI and agent interaction

[Specification map](README.md) · [Run contract](spec/execution.md) · [Skill distribution](spec/distribution.md)

**Design examples.** No executable is shipped. The product decisions include
the command name `winrei`, a single synchronized run and the replacement flag.
Other exact flags, output fields, formatting and exit-code numbers are provisional.

## Choose the smallest operation

| Intent | Example | Transfer |
|---|---|---|
| Resolve ambiguity | `winrei list` | None |
| Inspect an unknown environment | `winrei inspect` | None |
| Execute using current Mac edits | `winrei run -- dotnet test` | Verify changes first |
| Query existing Windows state | `winrei exec -- git --version` | None |
| Open or replace an owned app | `winrei run --gui --replace -- '.\out\Example.exe'` | Verify changes first |
| Retrieve a selected window | `winrei screenshot` | Requested image only |
| Diagnose a failure | `winrei logs <run-id>` | Scoped log |
| Bring back a requested output | `winrei pull <remote-path>` | Selected artifact |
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
