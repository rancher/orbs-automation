# Project TODO & Task Specification

**Project:** orbs-automation (`gero`)  
**Owner:** `@rancher/orbs`  
**Last Updated:** 2026-12-22  
**Spec / Architecture Doc:** [PHASES](PHASES.md)

---

## Status Legend
- `[ ]` **Pending** — Not started
- `[/]` **In Progress** — Currently being worked on
- `[x]` **Done** — Completed and verified against acceptance criteria
- `[-]` **Rejected** — A task we later rejected; kept so it is not proposed again
- `[!]` **Blocked** — Waiting on dependency or decision (note blocker inline)

## Priority & Type Tags
- **Priority:** `#P0` (Critical/Blocker), `#P1` (High), `#P2` (Normal), `#P3` (Low/Nice-to-have)
- **Category:** `[FEAT]`, `[FIX]`, `[REFACTOR]`, `[TEST]`, `[DOCS]`, `[CHORE]`
- **Effort:** `S` (hours), `M` (a day or two), `L` (includes design, and may need a spec first)

## How this file is kept
- Only known, decided work that someone can pick up is here, each item checked against the code. To take one, move it to Active Sprint and open an issue that names it, so we do not collide.
- The phases are the milestones of [PHASES](PHASES.md); the detail of each part is in its [spec](specs/README.md). An item's spec cites its design; the item does not repeat it.
- **Done items are deleted, not logged.** When an item is built, delete it here and its line from the spec's **Not built yet** list, in the same change; git keeps the history. A partly built item is replaced by a new item that states only the remainder. The goal of this file is to empty.
- Things that are built and need a real run to show they work are in [VERIFY](VERIFY.md), not here. A failed check comes back here as a `[FIX]`.

---

## Active Sprint / Current Focus
> Capped at 1–3 active tasks.

None.

---

## Backlog (Ordered by Priority)

### Phase 1: Before V1 — needed for v1.0.0

#### Ship from CI

`gero ci:ship` replaces the push scripts of `scc-operator` and `shell`, as the final step of that repo's release workflow ([CI_SHIP](specs/CI_SHIP.md)).

- [ ] **[TEST] Test `ci:ship` end to end against fakes** `#P1`
  - **Effort:** S
  - **Context:** The parts are tested apart (the CI token gate, the upstream push with bot labels, a rejected push failing its target), but nothing runs a tag through `RunCI` into `Run`, and no test covers a lease rejection while a branch is replaced.
  - **Target Files:** `internal/cli/ship/ci_test.go`, `internal/ship/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] A test gives `RunCI` a produced tag and gets one PR for each consumer branch of its line.
    - [ ] A test where the branch moved under a replacing push exits non-zero, after one push attempt, with no PR and no retry.

- [ ] **[FEAT] Record the run in the PR body and write the step summary** `#P1`
  - **Effort:** S
  - **Context:** The run record is one body line, the engineer's login on a workstation and the workflow run URL in CI, also in the refresh comment; in CI the full report goes to `$GITHUB_STEP_SUMMARY` ([PUSH_TO_REPO](specs/PUSH_TO_REPO.md#commits-and-the-audit-trail), [CI_SHIP](specs/CI_SHIP.md#what-ci-adds)). The full and short renderings of the report exist; the body template has no run record at all.
  - **Target Files:** `internal/gero/texts/defaults/body.md`, `internal/platform/templates/names.go`, `internal/cli/ship/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] In CI the PR body and the refresh comment contain `$GITHUB_SERVER_URL/$GITHUB_REPOSITORY/actions/runs/$GITHUB_RUN_ID`.
    - [ ] On a workstation the PR body contains the engineer's login.
    - [ ] With `GITHUB_STEP_SUMMARY` set, the full report is appended to it.

- [ ] **[FEAT] Run steps `from: producer` and `from: central` in `ci:ship`** `#P1`
  - **Effort:** M
  - **Context:** Validation accepts both, but `steprun` refuses them with `ErrFromUnsupported`. They need the producer's checkout and the bundle, which only `ci:ship` has ([APP_CONFIG](specs/APP_CONFIG.md)).
  - **Target Files:** `internal/steprun/steprun.go`, `internal/cli/ship/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] In `ci:ship` a producer step runs a script from the producer's checkout at the tag, and a central step one from the bundle.
    - [ ] On a workstation both are still refused, with the reason.

- [ ] **[FEAT] Name workstation signs in the preflight line under a forced CI context** `#P1`
  - **Effort:** S
  - **Context:** `clicfg.WorkstationSigns` has no caller. When the CI context is forced on a machine that looks like a workstation, `gero ship` and `ci:ship` should warn in their preflight line, and only warn ([EXECUTION_CONTEXT](specs/EXECUTION_CONTEXT.md)).
  - **Target Files:** `internal/cli/ship/`, `internal/gero/clicfg/context.go`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] `GERO_CONTEXT=ci` on a TTY with no runner variables prints a warning listing the signs, and the run goes on.
    - [ ] On a real runner no warning is printed.

- [ ] **[CHORE] Settle how a workflow installs and verifies a pinned `gero`** `#P1`
  - **Effort:** S
  - **Context:** The workflows of `shell` and `scc-operator` must install a pinned, signed `gero`. [ACTIONS](specs/ACTIONS.md) says an action never installs `gero`, and no install step is documented, so where this lives (a documented step or an action) is not decided.
  - **Target Files:** `docs/specs/CI_SHIP.md`, `docs/specs/ACTIONS.md`, `actions/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] The install pins a release and verifies its signature against the release workflow's identity, and a tampered binary fails the step.
    - [ ] CI_SHIP's "Calling it from a workflow" shows it.

- [ ] **[CHORE] Move `shell` onto `ci:ship`, and remove the push scripts of `shell` and `scc-operator`** `#P1`
  - **Effort:** M
  - **Context:** The first consumers of `ci:ship`; a script is removed once `gero` has run in its place ([PHASES](PHASES.md#principles)).
  - **Target Files:** the `shell` and `scc-operator` repos, `config/shell.yaml`, `config/scc-operator.yaml`
  - **Dependencies:** Test `ci:ship` end to end against fakes; Record the run in the PR body and write the step summary; Settle how a workflow installs and verifies a pinned `gero`
  - **Acceptance Criteria:**
    - [ ] Neither repo has a push script.
    - [ ] Both release workflows run `gero ci:ship` with a pinned, verified `gero`.

#### Tracing the chain

One chain runs `kuberlr-kubectl`, BRO, `rancher/charts`, `rancher/rancher`, and chains differ by line: before v2.16 Rancher holds a charts branch, from v2.16 the commit comes through the Assets image. Every item follows each project's own holdings by line and assumes no fixed path ([CHAIN_TRACING](specs/CHAIN_TRACING.md)).

- [ ] **[FEAT] Read a commit holding at a ref and compare it with the head of the stage's branch** `#P1`
  - **Effort:** M
  - **Context:** The config models and validates a `commit` holding, and `repo status` and `repo sync` skip it. `assets-pins-charts` names the charts commit in Assets' `lock.yaml` for a line and stage, and charts' `stageBranches` block gives the branch (`staging`, `production`). `lines resolve` reads config only, so showing this edge there belongs to the walk ([UPDATE_ENGINE](design/UPDATE_ENGINE.md)).
  - **Target Files:** `internal/ship/follow.go`, `internal/bump/holding.go`, `internal/cli/repostatus/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] A fake-host test reads `lock.yaml` at an Assets tag for v2.16, for dev and for stable.
    - [ ] `repo status rancher-assets` shows, for each line and stage, the pinned commit, the head of the branch, and whether the newest tag was built from today's head.
    - [ ] A missing key is reported as unreadable, and the rest of the report still prints.

- [ ] **[FEAT] Show the commit behind a held branch in the Follows section of `repo status`** `#P1`
  - **Effort:** S
  - **Context:** A Follows row shows the head of the held branch today. The commit the holder took is estimated as the newest commit of the branch at or before the time of the holder's own commit.
  - **Target Files:** `internal/ship/follow.go`, `internal/cli/repostatus/repostatus.go`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] With the charts branch moved after Rancher's commit, the row shows the older commit.
    - [ ] The row is labelled an estimate, in text and in `--json`.

- [ ] **[DOCS] Confirm where Rancher names the charts branch for each line** `#P1`
  - **Effort:** S
  - **Context:** Needs knowledge of the Rancher repos, not code. `rancher-follows-charts-branch` reads `CHART_DEFAULT_BRANCH` in `package/Dockerfile` up to v2.15; [rancher](process/rancher.md) puts the branch in the build file, and whether v2.16 and later still name one is not known.
  - **Target Files:** `config/rancher.yaml`, `docs/process/rancher.md`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] The process doc and the holding name the same file and key.
    - [ ] The holding's `lines` range matches what the real branches hold.

- [ ] **[FEAT] Check an Assets tag's stage against the `lock.yaml` rule** `#P1`
  - **Effort:** M
  - **Context:** The rule is decided in [CHAIN_TRACING](specs/CHAIN_TRACING.md): a prod tag when the prod commit in `lock.yaml` moved, else a dev tag. A held stage is never a warning, so a mismatch is information.
  - **Target Files:** `internal/cli/repostatus/`, `internal/tagscheme/`
  - **Dependencies:** Read a commit holding at a ref and compare it with the head of the stage's branch
  - **Acceptance Criteria:**
    - [ ] Comparing `lock.yaml` at a tag and at the line's tag before it, a prod tag where only the dev commit moved is reported.
    - [ ] The report is information: the exit code does not change.

#### Charts automation

BRO's release becomes a PR in `rancher/charts`; the strategy is an abstraction of the team's bash tooling ([CHAIN_TRACING](specs/CHAIN_TRACING.md)).

- [ ] **[REFACTOR] Use `charts-v1-frameworks-update` for a second team's chart, and rename it generic** `#P1`
  - **Effort:** S
  - **Context:** The Step (regenerate the chart, list it in `release.yaml`) is used only by Frameworks' webhook and remotedialer-proxy; ORBS's charts use `charts-v1-orbs-update`. Other teams' landings likely take the same Step.
  - **Target Files:** `config/rancher-charts.yaml`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] An Edit of a team other than Frameworks uses the Step.
    - [ ] The Step's name names no team.

- [ ] **[FEAT] Let an Edit's `env` use its landing's names** `#P1`
  - **Effort:** S
  - **Context:** `env` renders the release's and the target's names and `goToolchain`; a landing's (`chart`, `chartPackage`, `chartBase`) are not, since the landing is worked out after `env` ([O4](design/CONFIG_UNITS.md#o4-what-is-the-shape-of-an-edit)).
  - **Target Files:** `internal/bump/engine.go`, `internal/platform/templates/names.go`, `internal/apis/v1alpha3/edit_rules.go`, `docs/design/CONFIG_SCHEMA.md`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] `env: {X: "<% chartBase %>"}` on an Edit with a landing validates, and a step sees `X`.
    - [ ] The same on an Edit with no landing is rejected at validation.

- [ ] **[FEAT] Check charts' floors against charts' `config/version_rules.json`** `#P1`
  - **Effort:** S
  - **Context:** The floors in charts' Stream are a local copy of charts' own encoding of a line as a major, as `rancher.lines.yaml` is of the lifecycle dates. Parse the file and compare, as `internal/lifecycle` does for the page.
  - **Target Files:** a new package beside `internal/lifecycle`, `internal/cli/repostatus/` or `internal/cli/doctor/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] A fixture `version_rules.json` that differs from the Stream on one line is reported, naming the line and both values.

- [ ] **[FEAT] Ship a chart release of an ended line to the oldest maintained line above it** `#P1`
  - **Effort:** S
  - **Context:** A release goes to the line its major names ([O14 addendum](design/CONFIG_UNITS.md#o14-addendum-a-charts-major-is-a-floor)); when that line has ended it goes to the oldest maintained line above it and keeps its major. Today the landing fails with "has no floor for <line>", and no lifecycle is consulted.
  - **Target Files:** `internal/bump/landing.go`, `internal/bump/engine.go`, `internal/lifecycle/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] A release whose range starts at an ended, unlisted line is planned for the oldest maintained listed line above it.
    - [ ] Its `chartBase` keeps the original major.

#### Charts v2

From v2.16 charts works from `staging` and `production`, shared by every line, and a chart's major says which lines a release serves ([rancher-charts](process/rancher-charts.md), [CHAIN_TRACING](specs/CHAIN_TRACING.md)).

- [ ] **[FEAT] Add the `chartVersion` scheme to `internal/tagscheme`** `#P1`
  - **Effort:** M
  - **Context:** It reads the part after `+up` and answers Valid, LineOf, Latest, IsStable and Compare, from the releases in the index of the stage's branch. Today the stream fails with "the scheme chartVersion is not built".
  - **Target Files:** `internal/tagscheme/tagscheme.go`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] Table tests over real `X+upY` versions cover the five methods.
    - [ ] `gero repo status rancher-charts` resolves the stream's newest release.

- [ ] **[FEAT] Pick a chart line's release by its floor** `#P1`
  - **Effort:** M
  - **Context:** A line takes its newest release whose major is the highest at or below its `floor`, so one release serves several lines ([O14 addendum](design/CONFIG_UNITS.md#o14-addendum-a-charts-major-is-a-floor)). `chain/stream.go` matches the floor and the major exactly.
  - **Target Files:** `internal/chain/stream.go`, `internal/tagscheme/`
  - **Dependencies:** Add the `chartVersion` scheme to `internal/tagscheme`
  - **Acceptance Criteria:**
    - [ ] The cases of v2.11 with v2.12 and of v2.16 with v2.17 in O14 pass as tests.

- [ ] **[FIX] Report a shared branch for every line it serves** `#P1`
  - **Effort:** S
  - **Repro:** `gero repo status rancher-charts` with a `stageBranches` block of two lines: `staging` and `production` are shown for the first line only (`LineOfBranch` and the Follows read take the first listed line).
  - **Expected:** Each branch is shown for every line of the block. Planning already makes one target for each branch and does not change.
  - **Target Files:** `internal/chain/project.go`, `internal/ship/follow.go`, `internal/cli/repostatus/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] A regression test with a two-line block has a row for each line on each branch.
    - [ ] Planning still makes one target for each branch.

#### The config contract and the foundation

- [ ] **[FEAT] Freeze the field names of the graph's kinds, and move `graph.gero` to `v1`** `#P1`
  - **Effort:** M
  - **Context:** Config documents stay in alpha groups until v1.0.0 so the team can agree the shapes; the graph's group reaches `v1` first, and the mechanics' may stay alpha ([PHASES](PHASES.md), [APP_CONFIG](specs/APP_CONFIG.md)).
  - **Target Files:** `internal/apis/`, `internal/appconfig/`, `tools/genschema/`, `generated/jsonschema/`, `config/*.yaml`, `docs/specs/APP_CONFIG.md`
  - **Dependencies:** Validate every file of `config/` against the JSON Schemas in a Go test
  - **Acceptance Criteria:**
    - [ ] Every graph document in `config/` is `graph.gero/v1`, and `v1alpha3` is refused or migrated as APP_CONFIG decides.
    - [ ] The schemas regenerate with no diff, and APP_CONFIG and the tests agree with them.

- [ ] **[TEST] Validate every file of `config/` against the JSON Schemas in a Go test** `#P1`
  - **Effort:** S
  - **Context:** The only JSON Schema module is the generator in `tools/genschema`; a validator is a new dependency and needs an entry in [DEPENDENCY_POLICY](specs/DEPENDENCY_POLICY.md).
  - **Target Files:** `docs/specs/DEPENDENCY_POLICY.md`, `go.mod`, a test in `tools/genschema/` or beside `config/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] DEPENDENCY_POLICY names the validator module.
    - [ ] An unknown key in a file of `config/` fails `go test`.

- [ ] **[FEAT] Build the update engine in `gero config validate` and `gero doctor`, and report its errors** `#P1`
  - **Effort:** S
  - **Context:** Both read only the graph, so a strategy that cannot run fails at `ship`. `workspace.Bump()` reports an unknown strategy, a bad `with` and an unbuilt format, but a strategy that is declared and not built configures without error and fails only when applied.
  - **Target Files:** `internal/cli/configvalidate/configvalidate.go`, `internal/cli/doctor/checks_configuration.go`, `internal/bump/engine.go`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] An unknown strategy, a bad `with` and a declared but unbuilt strategy named in config are each reported by both commands.

- [ ] **[FIX] Exit 2 for an invalid config and for an unknown `gero doctor` check** `#P1`
  - **Effort:** S
  - **Repro:** `gero config validate` on an invalid config exits 1; `gero doctor nope` exits 1. `exitCode` maps only a `usageError` to 2.
  - **Expected:** Both exit 2 ([CLI_FRAMEWORK](specs/CLI_FRAMEWORK.md#4-exit-codes)): a config validation error has a type of its own, and an unknown check is a usage error.
  - **Target Files:** `cmd/usage.go`, `internal/appconfig/` or `internal/chain/`, `internal/cli/doctor/run.go`, `docs/specs/DOCTOR.md`, `docs/specs/PUSH_TO_REPO.md`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] Tests show both exit 2.
    - [ ] DOCTOR's status line and **Not built yet** entry are removed.

### Phase 2: After V1 — the v1.x releases

#### Tracking and the reconciler

Tracking issues show where each release stands, and `gero ci:reconcile` keeps them true, on a cron and on `repository_dispatch` ([METADATA](specs/METADATA.md), [IMPLEMENTATION](IMPLEMENTATION.md)).

- [ ] **[FEAT] Write and render the state block of a tracking issue** `#P2`
  - **Effort:** L
  - **Context:** A versioned, additive, hidden YAML block that a machine reads, and one state object that renders the view a person reads. A missing or corrupt block is a loud error.
  - **Target Files:** a new `internal/tracking/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] A fixture issue parses and renders back byte for byte.
    - [ ] A corrupt block is an error, and text outside the block is kept.

- [ ] **[FEAT] Build `gero ci:reconcile`** `#P2`
  - **Effort:** L
  - **Context:** It brings the tracking issues in line with what the repos hold, with its reads and writes of issues, check runs and releases behind an interface of its own. It is a stub that returns not implemented.
  - **Target Files:** `cmd/ci/reconcile.go`, a new `internal/reconcile/`
  - **Dependencies:** Write and render the state block of a tracking issue
  - **Subtasks:**
    - [ ] Reconcile from a cron and from `repository_dispatch`.
    - [ ] Add a `gero doctor --online` check for access to the tracking repository, once where issues live is settled.
  - **Acceptance Criteria:**
    - [ ] A fixture-driven test reconciles drift in either direction.

- [ ] **[FEAT] Create and reconcile the `gero/stale` and `gero/superseded` labels in owned repos** `#P2`
  - **Effort:** M
  - **Context:** These labels go only on repos the team owns, never shared ones, with fixed colours from a compiled table; `stale` comes from the tracking issue's last reconcile. Superseded PRs are commented on and closed today, and labelled with nothing.
  - **Target Files:** `internal/platform/github/pulls/`, `internal/proposal/publisher.go`, `internal/reconcile/`
  - **Dependencies:** Build `gero ci:reconcile` (for `stale` only)
  - **Subtasks:**
    - [ ] Define every `gero/*` label's name, colour and kind (owned or control) once, in one table.
    - [ ] Create a missing label on demand.
  - **Acceptance Criteria:**
    - [ ] A superseded PR in an owned repo gains `gero/superseded`, and a current one loses it.
    - [ ] A shared repo gets no `gero/` label and no warning.
    - [ ] Each `gero/` label name is written once in the code.

- [ ] **[FEAT] Honor `gero/hold` on a PR in `ci:ship`** `#P2`
  - **Effort:** M
  - **Context:** The hold is on a PR or a master tracking issue and is read by `ci:ship` and the reconciler; it does not stop supersession. Workstation commands go ahead and warn.
  - **Target Files:** `internal/proposal/executor.go`, `internal/proposal/publisher.go`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] `ci:ship` does not refresh a held PR, and its report says why.
    - [ ] A newer version still supersedes a held PR.
    - [ ] `gero ship` on a workstation warns and goes ahead.

#### Chart release tracking

A chart release is tracked on charts' `automation-core` branch, the same for charts v1 and v2 ([O16](design/CONFIG_UNITS.md#o16-how-is-a-release-tracked-on-automation-core)).

- [ ] **[FEAT] Open the tracking pull request on `automation-core` with a command of its own** `#P2`
  - **Effort:** L
  - **Context:** First explore what a tracking PR looks like (title, lines covered, entries and flags) and what of it varies, asking the graph what it knows, then decide the config shape. ob-charts-tool's `prepareRelease` is the model.
  - **Target Files:** `cmd/`, a new package, `docs/design/CONFIG_UNITS.md`
  - **Dependencies:** Add the `chartVersion` scheme to `internal/tagscheme`
  - **Acceptance Criteria:**
    - [ ] The config shape is decided in O16.
    - [ ] A dry run's entry for a chart release matches one the team writes by hand.

- [ ] **[FEAT] Run the tracking command as a step of a `ship` into `rancher-charts`** `#P2`
  - **Effort:** M
  - **Context:** On a workstation it follows the bump in the same run; in CI with tracking issues, after the bump has merged.
  - **Target Files:** `internal/ship/`, `internal/proposal/`
  - **Dependencies:** Open the tracking pull request on `automation-core` with a command of its own; Build `gero ci:reconcile` (for the CI form)
  - **Acceptance Criteria:**
    - [ ] One `gero ship --dry-run` of a BRO release plans the bump and the tracking PR.

- [ ] **[CHORE] Remove the `chartsTrackingEntry` strategy stub** `#P2`
  - **Effort:** S
  - **Context:** It is registered as an unbuilt strategy in `internal/bump/strategy.go`, and no config names it; O16 sets aside a strategy writing the tracking entry, in favour of the command above.
  - **Target Files:** `internal/bump/strategy.go`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] No strategy named `chartsTrackingEntry` is registered, and `go test ./...` passes.

#### The Procedure

- [ ] **[FEAT] Build the `Procedure`, the smallest form first** `#P2`
  - **Effort:** L
  - **Context:** Several proposals of one release, with an order or a gate between them, and a proposal's declared outputs read by name by a later one ([O18](design/CONFIG_UNITS.md#o18-how-do-several-changes-go-together)). O18 is not decided, so a short design pass comes first.
  - **Target Files:** `internal/proposal/`, `docs/design/CONFIG_UNITS.md`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] One release opens two proposals in order, the second reading a declared output of the first by name.
    - [ ] The second can run alone, reading the output from what the first merged.

#### Workflow rendering and `VERSION.md`

A repo owns its workflow templates, its `gero.yaml` says which go to which lines, and `gero` renders them with every value that falls behind resolved from the graph ([WORKFLOWS](design/WORKFLOWS.md)).

- [ ] **[FEAT] Build `gero workflows verify`** `#P2`
  - **Effort:** M
  - **Context:** It exits 3 when a rendered file differs in anything but a newer resolved value; it is a stub, and nothing maps an error to 3. Whether it needs a YAML lock file is an open question in WORKFLOWS.
  - **Target Files:** `cmd/workflows.go`, `cmd/usage.go`, `internal/workflows/`
  - **Dependencies:** Exit 2 for an invalid config and for an unknown `gero doctor` check
  - **Acceptance Criteria:**
    - [ ] A hand edit to a rendered file exits 3.
    - [ ] A newer action pin written by Renovate exits 0.
    - [ ] The lock-file question is answered and removed from WORKFLOWS.

- [ ] **[FEAT] Make `gero workflows sync` never move a value back** `#P2`
  - **Effort:** S
  - **Context:** `sync` writes what it rendered. It should read each branch's files back against their templates, as `verify` does, and write the newer of what is resolved and what the branch holds ([WORKFLOWS](design/WORKFLOWS.md#renovate)).
  - **Target Files:** `internal/workflowssync/`, `internal/workflows/`
  - **Dependencies:** Build `gero workflows verify`
  - **Acceptance Criteria:**
    - [ ] A branch whose action pin Renovate moved past the newest stable release keeps it in the `sync` PR.

- [ ] **[FEAT] Refuse a `WorkflowsConfig` that leaves a default-branch workflow off the default branch** `#P2`
  - **Effort:** S
  - **Context:** A template whose `on:` is an event GitHub starts only from the default branch (`schedule`, `workflow_dispatch`, `workflow_run`, `issues`, `issue_comment`, `repository_dispatch` and the rest of its list) must be written for the default branch's line. Validation today checks only template, path, ranges and overlap; reading `on:` needs the template tree ([WORKFLOWS](design/WORKFLOWS.md#workflowsconfig)).
  - **Target Files:** `internal/apis/v1alpha3/workflows_rules.go`, `internal/workflows/`, `internal/workflowsclone/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] Such a config fails `config validate` of the repo and the render, naming the path, the event and the line.
    - [ ] A `push`, `pull_request` or tag workflow limited to release lines passes.
    - [ ] BRO's two push-to-charts flavours at one path, only one of which reaches main, pass.

- [ ] **[CHORE] Merge BRO's `workflows sync` PRs and remove the prototype's files** `#P2`
  - **Effort:** S
  - **Context:** BRO's templates and `gero.yaml` are on `automation-core`; its branches hold the prototype's files. `sync` leaves a file no `GERO.md` lists, so `deploy-workflows.yml` and `stage-charts.yaml` are removed by hand. Run after the BRO check in [VERIFY](VERIFY.md).
  - **Target Files:** the BRO repo
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] Each live branch holds the rendered workflows and their `GERO.md`.
    - [ ] No live branch holds `deploy-workflows.yml` or `stage-charts.yaml`.

- [ ] **[FEAT] Run `gero workflows sync` on a schedule in CI** `#P2`
  - **Effort:** M
  - **Context:** How often, and how long to wait after an action's release (`minimumReleaseAge`), is an open question in WORKFLOWS.
  - **Target Files:** a workflow template on BRO's `automation-core`, `docs/design/WORKFLOWS.md`
  - **Dependencies:** Make `gero workflows sync` never move a value back; Merge BRO's `workflows sync` PRs and remove the prototype's files
  - **Subtasks:**
    - [ ] Settle the cadence and the release-age wait, and remove the open question.
  - **Acceptance Criteria:**
    - [ ] A new release of an action used by BRO's templates reaches each live branch as a PR.
    - [ ] A scheduled run opens PRs only for branches that changed.

- [ ] **[CHORE] Move `shell` onto `gero workflows`, with its release workflow as the first template** `#P2`
  - **Effort:** M
  - **Context:** The rendered `release.yml` is what runs `ci:ship`.
  - **Target Files:** the `shell` repo's `automation-core`, `config/shell.yaml`
  - **Dependencies:** Move `shell` onto `ci:ship`, and remove the push scripts of `shell` and `scc-operator`
  - **Acceptance Criteria:**
    - [ ] Every live branch's `release.yml` is rendered from the template and carries its header.

- [ ] **[FEAT] Generate `VERSION.md` on the default branch from `branches.lines` and `RancherLines`** `#P2`
  - **Effort:** M
  - **Context:** The columns are chosen per repo by a `Project` field; the file goes on the default branch only, proposed by PR as `workflows sync` does, with a generated header; release branches keep their copy ([IMPLEMENTATION](IMPLEMENTATION.md)).
  - **Target Files:** `internal/apis/v1alpha3/project.go`, `generated/jsonschema/`, `internal/workflowssync/` or a sibling
  - **Dependencies:** Build `gero workflows verify`; Freeze the field names of the graph's kinds, and move `graph.gero` to `v1`
  - **Acceptance Criteria:**
    - [ ] Two configs with different columns produce two different files.
    - [ ] Release branches get no PR.
    - [ ] A hand edit fails `verify`.

#### Lines and lifecycle

- [ ] **[FEAT] Build `gero lines sync`** `#P2`
  - **Effort:** M
  - **Context:** It fetches the SUSE lifecycle page, updates the dates in the lines file and shows the diff first. `internal/lifecycle` parses the page and nothing calls it. A new line is still added by hand.
  - **Target Files:** `cmd/lines.go`, a new `internal/cli/linessync/`, `internal/lifecycle/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] A changed date on a fixture page produces a diff that is shown before anything is written.
    - [ ] A line missing from the page is left alone and reported; no line is added.

- [ ] **[FEAT] Make `gero doctor` flag drift between the lifecycle dates and the page** `#P2`
  - **Effort:** S
  - **Context:** The lines file is a local copy of the lifecycle page.
  - **Target Files:** `internal/cli/doctor/`, `internal/lifecycle/`
  - **Dependencies:** Build `gero lines sync`
  - **Acceptance Criteria:**
    - [ ] A fixture page that differs gives one finding for each line, naming the date; a page that matches gives none.
    - [ ] A failed fetch is a warning.

- [ ] **[FEAT] Raise the `lifecycle-date` warning when a release is shipped to a line past a lifecycle date** `#P2`
  - **Effort:** S
  - **Context:** It is a warning on the target of a `ship` plan, not a `config validate` rule ([CONFIG_SCHEMA](design/CONFIG_SCHEMA.md#warnings)).
  - **Target Files:** `internal/apis/v1alpha3/rules.go`, `internal/ship/`, `docs/design/CONFIG_SCHEMA.md`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] With a fixed clock, shipping to a line past its end of life warns with the rule id `lifecycle-date`, and a line in GA does not.
    - [ ] The CONFIG_SCHEMA warnings table marks it built.

#### Release status and the task commands

- [ ] **[FEAT] Show in `gero repo status` how many releases a consumer is behind** `#P2`
  - **Effort:** M
  - **Context:** Count the tags in the line's series newer than the version held. The per-series index belongs in `internal/tagscheme`, and the engine has to hand back the version it found (`TODO(release-state)` in `internal/ship/holdings.go` and `internal/platform/git/latest.go`) ([REPO_STATUS](specs/REPO_STATUS.md)).
  - **Target Files:** `internal/tagscheme/`, `internal/bump/`, `internal/ship/holdings.go`, `internal/cli/repostatus/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] A holding three tags behind in its series shows 3, and tags of other series are not counted.
    - [ ] `--json` carries the count.

- [ ] **[FEAT] Show in `gero repo status` the open bump PR of a consumer that is behind** `#P2`
  - **Effort:** M
  - **Context:** A tier of its own behind an opt-in flag, since it costs a request for each branch, reusing `pulls.Service` and the marker lookup (`proposal.ParseMarker`, `proposal.DecidePublish`) of [PUSH_TO_REPO](specs/PUSH_TO_REPO.md#branches-and-pr-identity).
  - **Target Files:** `internal/ship/holdings.go`, `internal/cli/repostatus/`, `cmd/repo.go`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] With the flag, a behind consumer with an open bump PR shows its number.
    - [ ] Without it, no PR requests are made.

- [ ] **[FEAT] Show in `gero repo status` the images a release publishes** `#P2`
  - **Effort:** S
  - **Context:** From `registry.CheckProject`, behind an option (`TODO(release-state)` in `internal/cli/repostatus/repostatus.go`).
  - **Target Files:** `internal/cli/repostatus/`, `cmd/repo.go`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] With the option, the newest release's images are listed with their presence in each registry.
    - [ ] Without it, no registry requests are made.

- [ ] **[FEAT] Warn in `gero ship lasso` when the tag is below what the consumer's wrangler requires** `#P2`
  - **Effort:** S
  - **Context:** `repo status` already reads the go.mod of the wrangler the consumer holds (`wanted.Required`, used by `pinOf`); the `ship` plan does not ([PUSH_TO_REPO](specs/PUSH_TO_REPO.md)).
  - **Target Files:** `internal/ship/pins.go`, `internal/ship/resolve.go`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] Shipping a lasso below the held wrangler's requirement warns on the target, naming both versions.
    - [ ] A lasso at or above it gives no warning.

- [ ] **[FEAT] Let `gero ship --line` take lines held on different streams** `#P2`
  - **Effort:** M
  - **Context:** `wrangler --line v2.15,v2.16 --to bro` is refused with `ErrAmbiguousConsumer`, since one run ships one release ([PUSH_TO_REPO](specs/PUSH_TO_REPO.md)).
  - **Target Files:** `internal/ship/resolve.go`, `internal/ship/plan.go`, `internal/cli/ship/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] Each line gets the release of its own stream in one run, as one plan for each stream.

- [ ] **[FEAT] Report a stable tag made with no prerelease before it, for a stream with `requiresPrerelease`** `#P2`
  - **Effort:** M
  - **Context:** `gero repo tag` enforces it only for the tags it makes; a tag made by hand or by a workflow is not checked ([IMPLEMENTATION](IMPLEMENTATION.md)).
  - **Target Files:** `internal/releasetag/`, `internal/cli/repostatus/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] A stable tag with no RC of its version is reported by `repo status`.
    - [ ] One with an RC before it is not, and a stream without the flag is never checked.

- [ ] **[REFACTOR] Move closing superseded PRs, the plan and the publish steps out of `internal/proposal` into `internal/task`** `#P2`
  - **Effort:** M
  - **Context:** Behaviour does not change. The conveyor is shared by `ship`, `repo sync`, `repo backport` and `workflows sync`; the task packages already declare narrow interfaces, and `proposal.Git` and `proposal.Remote` still carry every method the conveyor hands them ([PROJECT_LAYOUT](specs/PROJECT_LAYOUT.md#tasks-single-actions-that-compose)).
  - **Target Files:** `internal/proposal/`, `internal/task/`, `docs/specs/PROJECT_LAYOUT.md`, `docs/specs/PUSH_TO_REPO.md`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] The conveyor calls a task for each step, each with its own `Input` and `Output`.
    - [ ] `proposal.Git` and `proposal.Remote` keep only what the conveyor itself calls.
    - [ ] The tests of the four commands pass unchanged.

- [ ] **[FEAT] Print the preflight line in `gero repo branch` and `gero repo tag`** `#P2`
  - **Effort:** S
  - **Context:** Only `ship` names the acting identity and how it signs before it writes ([EXECUTION_CONTEXT](specs/EXECUTION_CONTEXT.md)).
  - **Target Files:** `internal/cli/repobranch/`, `internal/cli/repotag/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] Both print the identity and how it signs before the confirmation, and under `--dry-run`.

#### Checks over the chain

Read-only, on the walk ([TOOLING_GOALS](design/TOOLING_GOALS.md)).

- [ ] **[FEAT] Walk several hops in `gero lines resolve`** `#P2`
  - **Effort:** M
  - **Context:** For each line, the slice of the network the hub reaches through the Holdings that apply to the line, of every kind, and the pins: a subgraph rendered from the hub, a node met again named and not expanded, bounded by `--depth`, nodes and edges in `--json`. Config only ([LINES_RESOLVE](specs/LINES_RESOLVE.md)).
  - **Target Files:** `internal/chain/`, `internal/cli/linesresolve/`, `cmd/lines.go`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] On v2.15 `kuberlr-kubectl`, BRO, `rancher-charts` and `rancher` are one slice through `rancher-follows-charts-branch`; on v2.16 `rancher-charts`, `rancher-assets` and `rancher` are one through `assets-pins-charts`.
    - [ ] wrangler to lasso is an edge on the lines of the wrangler holding.
    - [ ] `--depth 1` gives today's output.

- [ ] **[FEAT] Check stable readiness: would a stable Rancher build be valid with what Rancher holds?** `#P2`
  - **Effort:** L
  - **Context:** Read on the host along the walk's slice.
  - **Target Files:** `internal/chain/`, a new `internal/cli/` package
  - **Dependencies:** Walk several hops in `gero lines resolve`; Add the `chartVersion` scheme to `internal/tagscheme`; Read a commit holding at a ref and compare it with the head of the stage's branch
  - **Acceptance Criteria:**
    - [ ] The answer names what blocks it, with its path, and how many projects were traced.
    - [ ] An unreadable hop gives unknown, never ready.

- [ ] **[FEAT] Check line consistency along the walk** `#P2`
  - **Effort:** M
  - **Context:** One hop is checked today (`series-differs`, `release-differs` in `repo status`). Run the same check over the slice, with chart hops read by their Rancher range.
  - **Target Files:** `internal/chain/`, `internal/reposync/series.go`, `internal/cli/linesresolve/`
  - **Dependencies:** Walk several hops in `gero lines resolve`; Add the `chartVersion` scheme to `internal/tagscheme`
  - **Acceptance Criteria:**
    - [ ] A hop two away from the hub holding another line's version is reported with its path.
    - [ ] A consistent slice reports nothing.

#### Repo sync

`gero repo sync` is the pull side of `ship`: one PR for each branch ([REPO_SYNC](specs/REPO_SYNC.md)).

- [ ] **[FEAT] Bring a commit or branch holding in line with `gero repo sync`** `#P2`
  - **Effort:** M
  - **Context:** `bump.PullRoute` refuses both kinds. A commit holding wants the head of the producer's branch for the stage; a branch holding wants the producer's branch for the line.
  - **Target Files:** `internal/bump/engine.go`, `internal/reposync/`
  - **Dependencies:** Read a commit holding at a ref and compare it with the head of the stage's branch
  - **Acceptance Criteria:**
    - [ ] A branch holding that names the wrong branch, and a commit holding behind the head, are each written by `sync` through an Edit.
    - [ ] The PR names the wanted value.

- [ ] **[FEAT] Run `gero repo sync` for every project a team owns** `#P2`
  - **Effort:** M
  - **Context:** Select projects as `gero repo clone --all` does (`chain.Project.Owned`).
  - **Target Files:** `cmd/repo.go`, `internal/reposync/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] One command opens the PRs of each owned project and reports each by project.
    - [ ] A failure in one project does not stop the others.

#### Backports

`gero repo backport` carries a merged PR down to release branches ([BACKPORT](specs/BACKPORT.md)).

- [ ] **[FEAT] Reuse a branch an earlier backport run left in the clone** `#P2`
  - **Effort:** M
  - **Context:** The conveyor knows a branch as its own by the author of its commits, and a pick keeps the original author, so a second run after `--no-push` stops at "not ours to change".
  - **Target Files:** `internal/gero/authorship/`, `internal/task/createbranch/`, `internal/backport/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] A second run finds the branch of the same picks and reuses it.
    - [ ] A branch with someone else's commit on it is still refused.

#### Charts v2, writing

- [ ] **[FEAT] Give a block of `branches` its own pull request fields** `#P2`
  - **Effort:** S
  - **Context:** `title`, `labels` and `botLabels` on a block override the Project's for its lines ([O14](design/CONFIG_UNITS.md#o14-how-does-a-repos-branch-layout-change-for-some-lines-only)). Nothing ships into the charts v2 block yet.
  - **Target Files:** `internal/apis/v1alpha3/project.go`, `internal/chain/project.go`, `internal/proposal/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] A block's title is the title of a PR to one of its lines, from `ship`, `repo sync`, `backport` and the PR executor.
    - [ ] A line of another block keeps the Project's.

#### Config and CLI

- [ ] **[FEAT] Print the graph with defaults applied** `#P2`
  - **Effort:** M
  - **Context:** Specced as `gero config show --resolved` ([APP_CONFIG](specs/APP_CONFIG.md)); `config show` prints the CLI settings today, and the graph views are under `config resolve`, so where it lives is settled with the work.
  - **Target Files:** `cmd/config.go`, a new `internal/cli/` package
  - **Dependencies:** Freeze the field names of the graph's kinds, and move `graph.gero` to `v1`
  - **Acceptance Criteria:**
    - [ ] The output includes a defaulted value absent from the source YAML, in text and `--json`.

- [ ] **[REFACTOR] Add one `ui.Confirm`** `#P2`
  - **Effort:** M
  - **Context:** The conveyor's prompt (`internal/cli/proposer`), `repo tag`, `shell install` and `doctor self-update` each draw their own `[y/N]` ([CLI_OUTPUT](specs/CLI_OUTPUT.md)).
  - **Target Files:** `internal/ui/`, `internal/cli/proposer/confirm.go`, `internal/cli/repotag/repotag.go`, `internal/cli/shellsetup/shellsetup.go`, `internal/cli/selfupdate/selfupdate.go`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] All four call `ui.Confirm`, and `[y/N]` is written only in `internal/ui`.

- [ ] **[REFACTOR] Build the logger once and hand it to every command through the context** `#P2`
  - **Effort:** S
  - **Context:** The settings loader, `ship`, `ci:ship`, `repo sync`, `repo backport` and `workflows sync` each build their own in `cmd/` ([CLI_OUTPUT](specs/CLI_OUTPUT.md)).
  - **Target Files:** `cmd/settings.go`, `cmd/ship.go`, `cmd/ci/ship.go`, `cmd/repo.go`, `cmd/workflows.go`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] `logging.New` has one caller, and commands read the logger from the context.

- [ ] **[FEAT] Add `--json` to `gero config validate` and `--output env` to `gero auth status`** `#P2`
  - **Effort:** S
  - **Context:** `auth status` refuses any output but text and JSON ([CLI_FRAMEWORK](specs/CLI_FRAMEWORK.md)).
  - **Target Files:** `internal/cli/configvalidate/`, `internal/cli/authstatus/`, `cmd/config.go`
  - **Dependencies:** Exit 2 for an invalid config and for an unknown `gero doctor` check
  - **Acceptance Criteria:**
    - [ ] Each renders and exits as its text form does.

- [ ] **[FEAT] Warn about a dependency cycle across more than two projects** `#P2`
  - **Effort:** S
  - **Context:** A cycle between two projects is a warning; a longer one is not found ([APP_CONFIG](specs/APP_CONFIG.md)).
  - **Target Files:** `internal/apis/v1alpha3/`, `internal/chain/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] A three-project cycle in a fixture set gives the circular-dependency warning naming the cycle, and an acknowledgement silences it.

#### Doctor and the workstation

- [ ] **[FEAT] Add online checks to `gero doctor`: the token can open PRs, push access to each fork, and a clone far behind its upstream** `#P2`
  - **Effort:** M
  - **Context:** The online checks today are the token's API access and the rate limit ([DOCTOR](specs/DOCTOR.md)). Access to the tracking repository is under Build `gero ci:reconcile`.
  - **Target Files:** `internal/cli/doctor/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] `--list-checks` lists the three as online, and each passes and fails against fakes.

- [ ] **[FEAT] Make `gero doctor --online` warn when a newer `gero` release exists** `#P2`
  - **Effort:** S
  - **Context:** Reuse the check behind `gero doctor self-update --check` ([SELF_UPDATE](specs/SELF_UPDATE.md)).
  - **Target Files:** `internal/cli/doctor/`, `internal/gero/selfupdate/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] With a stand-in releases source newer than the build it warns, and at the same version it passes.

- [ ] **[FEAT] Add a `gero doctor` check that the shell block is installed and current** `#P2`
  - **Effort:** S
  - **Context:** `shellenv.Insert` already tells a current block from a missing or old one ([SHELL_SETUP](specs/SHELL_SETUP.md)).
  - **Target Files:** `internal/cli/doctor/`, `internal/gero/shellenv/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] Missing, old and current blocks give warn, warn and pass.

- [ ] **[FEAT] Make `gero config resolve repos -v` log how it found each repo** `#P2`
  - **Effort:** M
  - **Context:** The scanned directories, the remotes read, and why each candidate matched or not ([WORKSPACE](specs/WORKSPACE.md)).
  - **Target Files:** `internal/cli/configresolve/`, `internal/workspace/`
  - **Dependencies:** Build the logger once and hand it to every command through the context
  - **Acceptance Criteria:**
    - [ ] With two candidate clones, one matching and one not, `-v` logs both decisions and the reason.

- [ ] **[FEAT] Complete the project argument of `gero cd` from the config** `#P2`
  - **Effort:** S
  - **Context:** No command has argument completion ([SHELL_SETUP](specs/SHELL_SETUP.md)).
  - **Target Files:** `cmd/cd.go`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] A cobra `__complete cd sc` test offers `scc-operator`.

- [ ] **[TEST] Verify a real signed release bundle in a test or CI step** `#P2`
  - **Effort:** M
  - **Context:** The self-update tests use a stand-in verifier. A test needs a captured `.sigstore.json` and a pinned trusted root, whose offline use is built only on request; an online CI step does not ([SELF_UPDATE](specs/SELF_UPDATE.md)).
  - **Target Files:** `internal/gero/releasesign/`, `.github/workflows/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] A real bundle verifies against the real signer identity, and the same bundle with one byte changed fails.

### Phase 3: Before V2 — the v2.0.0 gate

- [ ] **[FEAT] Automate "branch for X"** `#P2`
  - **Effort:** L
  - **Context:** Compose `gero repo branch`, the update of `branches.lines`, `VERSION.md` and the workflow render, in an order settled first. A real Rancher line cut run through `gero` is a gate of v2.0.0 ([IMPLEMENTATION](IMPLEMENTATION.md), [PHASES](PHASES.md)).
  - **Target Files:** `cmd/repo.go`, a new `internal/cli/` package
  - **Dependencies:** Build `gero workflows verify`; Generate `VERSION.md` on the default branch from `branches.lines` and `RancherLines`
  - **Acceptance Criteria:**
    - [ ] A dry run shows each step in order.
    - [ ] A real Rancher line cut runs through `gero`.

### Phase 4: v3.0.0 — the QA bridge

- [ ] **[DOCS] Write the spec for the QA bridge** `#P3`
  - **Effort:** L
  - **Context:** QA results appear on release tracking ([PHASES](PHASES.md)).
  - **Target Files:** a new `docs/specs/` file
  - **Dependencies:** Build `gero ci:reconcile`
  - **Acceptance Criteria:**
    - [ ] The spec is `agreed` and linked from the specs index.

### Phase 5: Moonshot and wishlist — wanted, with no date

#### Moonshot

- [ ] **[FEAT] Automate adding a new Rancher line and its branches, end to end** `#P3`
  - **Effort:** L
  - **Context:** A new line is added by hand, since its Kubernetes range is not on the lifecycle page.
  - **Dependencies:** Build `gero lines sync`
  - **Acceptance Criteria:**
    - [ ] A new line, its lifecycle dates, Kubernetes range and branches are added by one command.

- [ ] **[DOCS] Write the spec for the dashboard, then build it** `#P3`
  - **Effort:** L
  - **Context:** Its command is `dashboard` or `triage`, still to name ([PHASES](PHASES.md)).
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] The spec is `agreed`, naming the command.

#### Wishlist

- [ ] **[FEAT] Offer an Action that calls `gero ci:ship` from a shipping repo** `#P3`
  - **Effort:** S
  - **Context:** It joins the composite actions in [ACTIONS](specs/ACTIONS.md); where it gets a token and a user file is decided with the first repo that uses it, together with CI_SHIP's open question on running from this repo.
  - **Target Files:** `actions/`
  - **Dependencies:** Settle how a workflow installs and verifies a pinned `gero`
  - **Acceptance Criteria:**
    - [ ] A shipping repo's release workflow calls it in place of its own `ci:ship` step.

- [ ] **[CHORE] Pin the JSON Schemas' URL to a release instead of `main`** `#P3`
  - **Effort:** S
  - **Context:** The schemas are published at a raw `main` URL that `config/` files name; editors other than the `yaml-language-server` comment are wired by whoever wants them ([APP_CONFIG](specs/APP_CONFIG.md#json-schemas)).
  - **Target Files:** `docs/specs/APP_CONFIG.md`, `config/*.yaml`
  - **Dependencies:** Freeze the field names of the graph's kinds, and move `graph.gero` to `v1`
  - **Acceptance Criteria:**
    - [ ] The `$schema` URL names a released version, and an editor resolves it.

- [ ] **[FEAT] Add a paste-safe mode to `gero doctor` that leaves out local paths** `#P3`
  - **Effort:** S
  - **Context:** [DOCTOR](specs/DOCTOR.md).
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] With the mode, no line of the output names the home directory or a local path.

- [ ] **[FEAT] Improve the REPL** `#P3`
  - **Effort:** M
  - **Context:** A short `help` of its own commands, a one-line hint for an unknown name, and `!<command>` for a shell line ([REPL](specs/REPL.md)). Marking the child shell's prompt stays a Deferred idea there.
  - **Target Files:** `internal/cli/repl/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] `help`, the hint and `!` each have a test.

- [ ] **[FEAT] Support more shells, and test the scripts in real shells** `#P3`
  - **Effort:** M
  - **Context:** Windows PowerShell 5, nushell and elvish, and tests that run the generated scripts in real fish and `pwsh` ([SHELL_SETUP](specs/SHELL_SETUP.md)).
  - **Target Files:** `internal/gero/shellenv/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] Each new shell has a generated block, and CI runs the fish and `pwsh` scripts.

- [ ] **[TEST] Add golden files under `testdata/` for command output** `#P3`
  - **Effort:** M
  - **Context:** Tests compare command output as strings ([TESTING](specs/TESTING.md)).
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] Command output tests compare with golden files and an update flag rewrites them.

- [ ] **[TEST] Add a pty harness to test the REPL and prompts in a terminal** `#P3`
  - **Effort:** M
  - **Context:** Needs a dependency decision in [DEPENDENCY_POLICY](specs/DEPENDENCY_POLICY.md).
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] A test drives the REPL and a `[y/N]` prompt through a pty.

- [ ] **[FEAT] Infer the upstream, fork, `githubUser` and release line from the working directory** `#P3`
  - **Effort:** L
  - **Context:** With an `inferred` source in `gero config show` ([WORKSPACE](specs/WORKSPACE.md#wishlist)).
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] In a clone, `gero config show` lists the inferred values with the source `inferred`.

- [ ] **[FEAT] Let a clone's fork have a repository name other than the upstream's** `#P3`
  - **Effort:** S
  - **Context:** Under `githubUser` ([CLI_CONFIG](specs/CLI_CONFIG.md)).
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] A fork named differently from its upstream is resolved and pushed to.

- [ ] **[REFACTOR] Replace the `git` binary's writes with go-git** `#P3`
  - **Effort:** L
  - **Context:** Reads use go-git; the `gitcli` operations wait until go-git can use the engineer's SSH agent, `~/.ssh/config` and credential helpers (`TODO(go-git)` in `internal/platform/git/gitcli/clone.go`) ([GITHUB_ACCESS](specs/GITHUB_ACCESS.md)).
  - **Target Files:** `internal/platform/git/gitcli/`
  - **Dependencies:** None
  - **Acceptance Criteria:**
    - [ ] `gero repo clone` and `ship` run with no `git` binary on `PATH`.

- [-] **[FEAT] Forward-port a chart release into newer lines** `#P3`
  - **Context:** Rejected: forward-porting a chart with no upper limit is the chart team's act, and `gero` does not do it ([O14 addendum](design/CONFIG_UNITS.md#o14-addendum-a-charts-major-is-a-floor), [CHAIN_TRACING](specs/CHAIN_TRACING.md)).

### Phase 6: On request — built only if someone asks

Not planned. Each is built if someone asks, and not before.

- [ ] **[FEAT] Support GitHub hosts beyond github.com** `#P3`
  - **Effort:** M
  - **Context:** An Enterprise Server host works through `GH_HOST`. Missing: a `host` setting (`GERO_HOST`, `--host`), the host in `gero repo clone`'s SSH URL (`TODO(host)`), and API URLs for `*.ghe.com` and `github.localhost` ([GITHUB_ACCESS](specs/GITHUB_ACCESS.md)).
  - **Acceptance Criteria:**
    - [ ] `--host` reaches credentials, the clone URL and the API base URL.

- [ ] **[FEAT] Add commands for the steps of `ship` used alone** `#P3`
  - **Effort:** M
  - **Context:** Push a branch, open a PR, make a bump commit, close superseded PRs; wait for a second caller ([TASK_COMMANDS](specs/TASK_COMMANDS.md)).
  - **Acceptance Criteria:**
    - [ ] Each runs its task alone.

- [ ] **[FEAT] Add `gero repo status --depth`** `#P3`
  - **Effort:** M
  - **Context:** Sources and Consumers followed past one hop, along the walk's slice; `repo status` of each hop answers it today ([CHAIN_TRACING](specs/CHAIN_TRACING.md)).
  - **Dependencies:** Walk several hops in `gero lines resolve`
  - **Acceptance Criteria:**
    - [ ] `--depth 2` shows the second hop's rows.

- [ ] **[FEAT] Add `gero repo branch --from <ref>`** `#P3`
  - **Effort:** S
  - **Context:** Cut the branch off a branch or tag other than the head of the line ([TASK_COMMANDS](specs/TASK_COMMANDS.md)).
  - **Acceptance Criteria:**
    - [ ] The branch is cut from the ref given.

- [ ] **[FEAT] Add a branch shorthand with `@`, and a config setting for a step's commit** `#P3`
  - **Effort:** S
  - **Context:** The shorthand shares `proposal.ResolvePushTarget` between the push and PR use cases ([TASK_COMMANDS](specs/TASK_COMMANDS.md)).
  - **Acceptance Criteria:**
    - [ ] `@` resolves to the same target in push and PR.

- [ ] **[FEAT] Add `gero doctor self-update --version` to install a named release or roll back** `#P3`
  - **Effort:** S
  - **Context:** [SELF_UPDATE](specs/SELF_UPDATE.md).
  - **Acceptance Criteria:**
    - [ ] A named older release installs after verification.

- [ ] **[FEAT] Accept a `trusted_root.json` file in `gero doctor self-update` for offline use** `#P3`
  - **Effort:** S
  - **Context:** The library accepts one; no flag exposes it ([SELF_UPDATE](specs/SELF_UPDATE.md)).
  - **Acceptance Criteria:**
    - [ ] With the file and no network, a release verifies.

- [ ] **[CHORE] Add a Windows build** `#P3`
  - **Effort:** M
  - **Context:** Releases build darwin and linux ([SELF_UPDATE](specs/SELF_UPDATE.md)).
  - **Target Files:** `.goreleaser.yaml`
  - **Acceptance Criteria:**
    - [ ] A release has a signed Windows binary that `self-update` can install.

- [ ] **[FEAT] Add more REPL prompt placeholders, such as the status of the last line** `#P3`
  - **Effort:** S
  - **Context:** `{project}`, `{dir}` and `{path}` exist ([REPL](specs/REPL.md)).
  - **Acceptance Criteria:**
    - [ ] Each new placeholder has a test.

- [ ] **[FEAT] Run the checks of `gero doctor` in parallel** `#P3`
  - **Effort:** S
  - **Context:** They run one after another, each in a goroutine only for its timeout ([DOCTOR](specs/DOCTOR.md)).
  - **Acceptance Criteria:**
    - [ ] The output order is unchanged, and the run takes about as long as its slowest check.

---

## Blocked / Needs Decision

None.

---

## Completed Log
> Not used in this project: done items are deleted (see [How this file is kept](#how-this-file-is-kept)), and git keeps the history.
