# WinRei specification map

[English overview](../README.md) · [한국어 결정 색인](decisions.md) · [Agent entry](../AGENTS.md) · [Change process](../CONTRIBUTING.md)

**Baseline 0** covers Q1 through Q105, including the final answers to
revised questions. The [Phase 0 examples](contracts.md#phase-0-go-draft)
cover agreed foreground outcomes. The Mac client and Windows Host share
the [v1 control contract](wire-v1.md) and [common test exchange](../testdata/phase1/control.jsonl).
The [first physical pair](first-pair.md) records the current state, the open
checks and the evidence from real devices.

This page is for people who change WinRei. To use it, start with the
[guides on the website](https://winrei.byungi.dev/docs/).

## Which document answers my question?

| Question | Authority |
|---|---|
| What should the user experience? | The six contracts under [spec/](spec/) |
| When does it ship? | [Release plan](roadmap.md) |
| Who implements, tests and merges a change? | [Parallel development](development.md) |
| What must the two agents agree on first? | [Shared contracts](contracts.md) |
| How do we know it works? | [Acceptance checks](acceptance.md) and actual per-release evidence |
| Why was this chosen? | [Korean decision index](decisions.md) and [change log](changes.md) |
| How might we implement it? | [Architecture](architecture.md) and [CLI examples](cli.md) |
| What should the screens look like? | [UI/UX design baseline](design/README.md) (proposal; the contracts above take precedence) |

If an example conflicts with an agreed requirement, correct the example.
If two requirements conflict, surface the conflict for a decision. Do not
silently promote a later feature. Use stable IDs in issues and pull requests.

## Requirement directory

Each entry links to one behavior definition. [AT numbers](acceptance.md)
identify test designs. They do not indicate completion.

| Requirement | Behavior | Scope | Checks |
|---|---|---|---|
| [PRD-01](spec/product.md#prd-01) | Audience and jobs | Alpha | AT-01, AT-20 |
| [PRD-02](spec/product.md#prd-02) | Product boundaries | Alpha | AT-01 |
| [PRD-03](spec/product.md#prd-03) | Priorities and feature review | Alpha | AT-01 |
| [PRD-04](spec/product.md#prd-04) | Platform matrix | Alpha | AT-02 |
| [PRD-05](spec/product.md#prd-05) | Local operation and privacy | Alpha | AT-08 |
| [CON-01](spec/connection.md#con-01) | Discover the intended PC | Alpha | AT-04 |
| [CON-02](spec/connection.md#con-02) | Pair and prove readiness | Alpha | AT-04, AT-05 |
| [CON-03](spec/connection.md#con-03) | Privileges, identity and revocation | Alpha | AT-05, AT-06 |
| [CON-04](spec/connection.md#con-04) | Choose and remember targets | Alpha | AT-06 |
| [CON-05](spec/connection.md#con-05) | Pause and resume | Alpha | AT-07, AT-22 |
| [CON-06](spec/connection.md#con-06) | Recovery and wake | Alpha recovery · Later wake | AT-08, AT-21 |
| [CON-07](spec/connection.md#con-07) | Parallel targets | Later | AT-21 |
| [WS-01](spec/workspace.md#ws-01) | Open any project | Alpha | AT-09 |
| [WS-02](spec/workspace.md#ws-02) | Select the source set | Alpha | AT-09 |
| [WS-03](spec/workspace.md#ws-03) | Handle sensitive inputs | Alpha | AT-10 |
| [WS-04](spec/workspace.md#ws-04) | Sync before execution | Alpha | AT-11, AT-12 |
| [WS-05](spec/workspace.md#ws-05) | Protect Windows changes | Alpha | AT-11 |
| [WS-06](spec/workspace.md#ws-06) | Prevent competing writes | Alpha | AT-12 |
| [WS-07](spec/workspace.md#ws-07) | [Live sync](cli.md#live-sync) for Mac originals, Windows originals separately | [Next release](roadmap.md#next-release-after-v010-alpha4) · Later | AT-21 |
| [RUN-01](spec/execution.md#run-01) | One request, one result | Alpha | AT-13, AT-20 |
| [RUN-02](spec/execution.md#run-02) | Foreground and long-lived work | Alpha | AT-14, AT-15 |
| [RUN-03](spec/execution.md#run-03) | Survive link loss | Alpha | AT-14 |
| [RUN-04](spec/execution.md#run-04) | Cancel and replace deliberately | Alpha | AT-15 |
| [RUN-05](spec/execution.md#run-05) | Return compact evidence | Alpha | AT-13, AT-18 |
| [UI-01](spec/desktop.md#ui-01) | Model session readiness | Alpha | AT-16 |
| [UI-02](spec/desktop.md#ui-02) | Launch and inspect a window | Alpha | AT-16, AT-17, AT-20 |
| [UI-03](spec/desktop.md#ui-03) | Human inspection | Alpha | AT-02, AT-17 |
| [UI-04](spec/desktop.md#ui-04) | [Windows app QA](cli.md#qa-of-a-running-app) | [Next release](roadmap.md#next-release-after-v010-alpha4) | AT-22 |
| [PKG-01](spec/distribution.md#pkg-01) | Install on Mac | Alpha | AT-03, AT-18 |
| [PKG-02](spec/distribution.md#pkg-02) | Install on Windows | Alpha | AT-03, AT-19 |
| [PKG-03](spec/distribution.md#pkg-03) | One operational skill | Alpha | AT-18 |
| [PKG-04](spec/distribution.md#pkg-04) | Language and packaging | Alpha | AT-03 |
| [PKG-05](spec/distribution.md#pkg-05) | Release trust | Alpha | AT-19 |
| [PKG-06](spec/distribution.md#pkg-06) | Coordinated updates | Later · mandatory whenever updating | AT-23 |
