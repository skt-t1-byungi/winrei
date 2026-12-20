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
