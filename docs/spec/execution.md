# Commands, processes and results

[Specification map](../README.md) · [Release plan](../roadmap.md) · [Checks](../acceptance.md)

The same core runs a project command for a human or an agent. A build is an ordinary command. A test plan belongs to the project or its agent.

## RUN-01

**One request, one result** · Alpha

Expose a small stack-independent CLI. **run** synchronizes before launching. **exec** uses the existing target state without source transfer. **inspect** reports relevant OS, architecture, session and tool facts on demand. **pull** retrieves selected artifacts. Ordinary work must not require opening the Mac GUI or making separate calls for connectivity, synchronization and logs.

Preserve argument boundaries, working directory, streams and the remote exit code. Distinguish transport, transfer and launch failures from a program that returned a nonzero code. Do not guess a shell, reinterpret project settings as commands or insert build steps.

## RUN-02

**Foreground and long-lived work** · Alpha

Support a wait-for-completion command and a managed long-lived process with
a stable run identity. Report target, workspace, state and result references.
Starting a process does not establish readiness, test success or UI validity.
Status, logs, cancellation and evidence apply to the selected instance only.
Support the same lifecycle on each paired PC.

## RUN-03

**Survive link loss** · Alpha

An accepted job on a running Windows Host continues when the Mac sleeps or the
network drops. On reconnect, use the run identity to recover its state, exit
code and available output. Avoid duplicating effects after a lost acknowledgement.
If the worker cannot establish what happened, report unknown and offer
reconciliation. Never mark unknown as passed or automatically repeat the command.

A Windows restart, logoff or process crash may interrupt work. Preserve the last
known state and report the interruption or uncertainty. Do not promise arbitrary
programs can resume after the operating system stops them.

## RUN-04

**Cancel and replace deliberately** · Alpha

Treat explicit cancellation separately from client disconnection. Request
graceful termination before any approved forced stop. Do not kill unrelated
processes. Return the actual final state or explain why it cannot be confirmed.
A program without a window cannot be asked to close. **cancel --force** is the
approved forced stop. It ends that run and its children, including children
that keep the workspace busy after the command itself has returned.

Use **run --gui --replace** to replace only a positively identified, managed
instance in the same workspace. Revalidate identity against stale process IDs.
Refuse ambiguous matches. Never terminate by executable name alone. Do not
add a restart command. Replacement cannot unlock a previous, separate build.
The agent decides when to stop, build and launch.

## RUN-05

**Return compact evidence** · Alpha

Default to status, key errors, elapsed time and a retrievable log reference.
Retain useful stdout when it is the requested result. Support bounded excerpts,
raw output and machine-readable JSON. Mark truncation explicitly. No framework
error parser or additional model call. Provide scoped full logs and selected
screenshots or artifacts on demand. Avoid returning every build output to macOS.

Use local, bounded log retention with cleanup and a no-retention option for
sensitive work. Protect raw logs as sensitive data. Keep secrets out of the
model-facing summary. A missing log or skipped capture stays distinguishable
from a successful empty result. See [CLI examples](../cli.md).
