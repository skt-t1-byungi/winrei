# Shared contracts for Mac and Windows

[Development workflow](development.md) · [Product requirements](README.md) · [Architecture](architecture.md)

The contract is the smallest set of outcomes that both sides must interpret
the same way. Start with examples before implementing both ends. The English
specs define behavior. This guide establishes how to agree on the interface.
The wire encoding, type names and protocol version scheme remain open.

## What to agree on

| Boundary | Mac depends on | Windows demonstrates | Related checks |
|---|---|---|---|
| Enrollment and readiness | Stable device identity, chosen route, command, transfer and desktop capability states | Approval, verified identity, scoped credentials, pause and revocation | CON-01–05 · AT-04–07 |
| Workspace | Source selection, accepted input identity, conflict and transfer status | Isolation, preservation of Windows edits and refusal to launch incomplete input | WS-01–06 · AT-09–12 |
| Execution | Arguments, working directory, request identity, run reference, state, stdout, stderr, exit and log reference | Native process outcome, ownership and reconnect behavior | RUN-01–05 · AT-13–15 |
| Desktop | Session availability, target window, evidence reference or explicit blocker | Correct current window, unrelated windows protected, independent RDP status | UI-01–03 · AT-16–18 |

For each boundary specify the direction, required and optional values, valid
states, units, error meanings and safe retry behavior. Cover unsupported peers
and permission failures. Keep paths, secrets and live account data out of shared
fixtures. Record the agreed revision as a Git commit or reviewed PR head.
A revision identifies test inputs and semantics without imposing a wire format.

## First shared examples

These are acceptance examples for Phase 0. They do not define a serialized
payload or assert a passing implementation.

| Case | Stimulus | Both sides must agree |
|---|---|---|
| Argument boundaries | Give a test program a spaced Unicode path, an empty argument and a literal quote. | The Windows process observes exactly the agreed argument list. |
| Completed failure | Fixture writes a value to stdout and a reason to stderr, then exits 7. | Completion with exit 7, both streams available and no automatic second run. |
| Lost acknowledgement | Disconnect after submission but before the client receives the run reference. | Query by request identity. Recover the run or state uncertainty. Never infer exit 0 or blindly resubmit. |
| Incomplete input | Interrupt the second file in a two-file change. | No launch against partial input. Reconcile and verify before a new launch. |
| Desktop unavailable | Build succeeds with the session locked. | Build result remains valid and visual evidence is explicitly blocked. |

The Mac agent uses the examples to test a simulated peer. The Windows agent
uses them to drive a local harness. Only the paired run proves interoperability.

## Phase 0 Go draft

Run `go test ./internal/contract` from the repository root with Go 1.27.3 or
later. Both harnesses can import
[`testdata/phase0`](../testdata/phase0/cases.go) in their Go tests and call
`phase0.Cases()`. Each call returns fresh synthetic values. Both sides [confirmed](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7908014000)
the ten foreground examples at
`a7ade1964bfd719bd6c050433c95f9d319b80300`. The revision covers those
examples only. The [Windows results](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7907478841)
distinguish native observations from simulated cases.

The [Go types](../internal/contract/run.go) cover a synchronized foreground
run (RUN-01, RUN-05, WS-04) and uncertain submission (RUN-03). They leave
transport, persistence and CLI output open.

- **Mac to Host.** Supply the paired device, workspace, request and intended
  input IDs, a workspace-relative directory and a program. Pass zero or more
  arguments unchanged, without a shell. The Host resolves the directory in
  the approved workspace. Substitute a disposable native probe for the fixture
  program. The `exit-7` probe echoes the argument slice with Go's `%q` on
  stdout and writes `실패` on stderr.
- **Transfer.** The fixture lists synthetic file names and exact source and
  received bytes in order. Verify the entire input before submission. A partial
  second file yields `transfer-failed` without a verified input ID. Reconcile
  and verify again before any launch. File selection and byte verification
  belong to the eventual transfer implementation.
- **Host evidence and client observation.** Match the full request key.
  `exited` requires the verified input ID, a run ID and an observed unsigned
  Windows exit code. Report nonnegative process time as a Go duration and
  separate raw stdout and stderr excerpts. Truncation marks omitted bytes.
  Incomplete capture marks a read failure even if the exit is known.
  An empty log reference means no log is available. Protect raw excerpts.
  The locked example keeps the visual blocker separate from exit 0.
- **Failure and recovery.** Supply a safe reason for each non-exit state.
  `unsupported`, `denied`, `transport-failed` (known pre-submission),
  `transfer-failed` and `launch-failed` have no run or exit. Launch failure
  follows verified input. If submission may have occurred, use `unknown`,
  preserve the verified input ID and any known run ID, then look up the
  original key. Never automatically resubmit.

`Result.Validate` checks consistency with the request. Passing these examples
only checks the draft semantics for parts of AT-12, AT-13 and AT-14. Native
execution, real transfers, reconnection and desktop checks remain separate.

## Phase 1 interoperability proposal

Review with [Windows #5](https://github.com/skt-t1-byungi/winrei/issues/5#issuecomment-7907459682)
before implementing either production adapter. These are proposed operation
boundaries. The Mac stream test uses a local pipe and a fixed sample executable.
It has no remote endpoint. The authenticated envelope, framing, size limits,
error vocabulary and capability negotiation still need joint review.

| Step | Proposed request and observation | Refusal or recovery |
|---|---|---|
| Discover and enroll | Mac treats name, route and port as hints only. An approved enrollment binds a Mac credential to the verified PC identity and pinned Host key. | Denial, expiry, replay or new identity grants no access. Never fall back to personal SSH. |
| Negotiate | Mac requests a revision and named capabilities over the authenticated channel. Host confirms device, access and supported operations. | Stop before file content or launch on a scope or revision mismatch. Recheck pause and revocation even over reused channels. |
| Acquire and inspect | Host derives the principal from the connection. Lease one workspace under that enrollment. Mac sends ordered relative names, byte sizes and SHA-256. Host returns owned and current fingerprints. | A second Mac using identical IDs must see no files, receipts or leases from the first. Reject aliases and stale ownership. |
| Stage and verify | Stage changed bytes privately. Distinguish no payload from a zero-byte file. Compare the prior inventory, commit, verify the entire input and return its ID. Read back selected bytes. | A short stream, changed source or mismatch prevents launch. Discard staging on close. Reconcile interrupted commits before reuse. |
| Start and look up | Supply the full request key, verified input, relative directory and exact argv. Check authorization, lease and input together at admission. Keep conflicting writers out while a process survives. | A lost reply permits lookup under the same principal and key. Retain any confirmed run ID. An inconclusive lookup stays unknown. Never submit again automatically. |
| Inspect a window | Bind an opaque reference to an authorized live run and interactive session. | A stale reference or locked session blocks the visual check independently of command exit. |

**Byte example.** For the complete files from `phase0.Cases()["interrupted"]`,
use `first.bin` with bytes `61 00 fe`, then `둘.txt` with `74 77 6f`.
[InputID](../internal/workspace/preview.go) hashes the ordered UTF-8 lines
produced by Go format `%q %d %s\n` with relative path, byte count and lowercase
hex digest. The expected ID is
`8f86eb2161c9b83f388937b7f29596fc0bf46d3a31a4e51a39a99a5e53921c3c`.
A second payload of just `74 77` yields no verified ID. The Phase 0 placeholder
`edit-2` remains unchanged. Agree on cross-filesystem normalization separately.

**Live jobs.** Preserve foreground validation. With a separately negotiated
capability, propose `running`, `cancelled` and `interrupted` observations carrying
the original key, verified input and stable run ID, with no exit data. A cancel
request alone cannot prove cancellation. Never revive a terminal observation.
Cancel and GUI replacement require the exact live owned instance. Revalidate
the program and directory before replacement. An older peer rejects these
operations before dispatch. Native job lifetime and reconnection still need
paired checks for RUN-02–04 and AT-14–15.

## Change procedure

1. Either agent reports the missing behavior, affected requirement and AT IDs,
   a minimal failing example and any compatibility risk in the shared task.
2. Mac coordinates one small contract PR covering agreed semantics and
   synthetic fixtures. Windows reviews feasibility on the native system.
   Route product changes through [the spec process](../CONTRIBUTING.md).
3. Prefer a compatible addition. When compatibility is impossible, document
   what each older side will see and how to prevent unsafe execution. Agree on
   the upgrade order or a combined PR before changing both ends.
4. Both agents pin the reviewed revision, run the same examples and link the
   evidence. Reconcile any draft dependency with merged main before integration.
   Use a single writer for shared Go files, fixtures and dependency metadata.

If a discrepancy is platform-specific, fix the owning implementation. Change
a shared expectation only with both sides informed. Do not hide mismatches
by weakening a fixture or duplicating types in the other platform's tree.
