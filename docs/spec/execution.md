# Commands, processes and results

[Specification map](../README.md) · [Release plan](../roadmap.md) · [Checks](../acceptance.md)

The same core runs a project command for a human or an agent. A build is an ordinary command. A test plan belongs to the project or its agent.

## RUN-01

**One request, one result** · Alpha

Expose a small stack-independent CLI. **run** synchronizes before launching. **exec** uses the existing target state without source transfer. **inspect** reports relevant OS, architecture, session and tool facts on demand. **pull** retrieves selected artifacts. Ordinary work must not require opening the Mac GUI or making separate calls for connectivity, synchronization and logs.

Preserve argument boundaries, working directory, streams and the remote exit code. While a person waits at a terminal, show the current step, the PC and the elapsed time on one line. Agents, pipes and `--json` get none of it. Distinguish transport, transfer and launch failures from a program that returned a nonzero code. Do not guess a shell, reinterpret project settings as commands or insert build steps.
Say whether a launch failed because the program is a batch file, does not exist or was refused by Windows. For a batch file, give the command that works, but never run it.

## RUN-02

**Foreground and long-lived work** · Alpha

Support a wait-for-completion command and a managed long-lived process with
a stable run identity. Report target, workspace, state and result references.
Starting a process does not establish readiness, test success or UI validity.
If the user interrupts the wait, say that the command may still be running and
how to check or end it.
Status, logs, cancellation and evidence apply to the selected instance only.
Nobody waits for a background or GUI job, so the menu bar app asks the PC
whether it has ended. It soon stops asking a PC that is paused or does not
answer, and calls the job unknown until it hears from that PC again. A job that
the PC no longer has is unknown, never running or succeeded.
A command uses its project until everything it started has ended, because that
could still change files. The build servers of .NET would stay for minutes, so
WinRei turns them off for each command unless the PC or the project turns them
on. It never ends another leftover by itself. If the last command has ended and
its project is still in use, say so and name the command that clears it.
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

Default to the PC, the result and the elapsed time. Retain useful stdout when it
is the requested result. Long output keeps its end, because the reason for a
failure is usually last, and says how much is missing. Only then name the command
for the full log. No framework error parser or additional model call. Provide
scoped logs and selected screenshots or artifacts on demand. Avoid returning
every build output to macOS.

Answer people in short text and scripts in JSON with `--json`. The JSON keeps
its fields. Start every line of WinRei with `winrei:` so that it can't be
mistaken for output of the program. Convert Korean text from built-in Windows
commands only to show it, and keep the original bytes. Show an ID only in a
command to run next, shortened. Accept that short form, and do nothing if it
fits two jobs.

Use local, bounded log retention with cleanup and a no-retention option for
sensitive work. Protect raw logs as sensitive data. Keep secrets out of the
model-facing summary. Hide only the value of a secret, so that the line around it
stays useful, and hide when in doubt. A missing log or skipped capture stays distinguishable
from a successful empty result. See [CLI examples](../cli.md).
