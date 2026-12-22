# TODO

Two kinds of item, in two places, so that what can be picked up is never mixed with what must be run.

* **Build** items are in the milestone sections: known work that nobody has started, and that can be picked up. Each ends in a test or a result you can name. Nothing is here that has not been checked against the code and decided. The milestones are those of [PHASES](PHASES.md); the detail of each part is in its [spec](specs/README.md).
* **Verify** items are in [Verify in a real run](#verify-in-a-real-run): things that are built, or configured, and that only a run of `gero` against real repos, a real host or a real token can show to work. They are not work to pick up: run them, and report. What a run finds is either "it works", and the item is deleted, or a defect, and it becomes a Build item in the milestone it belongs to.

**Reading a build item.** It starts with a verb, names one result, and says what makes it done. The letter is its size: **S** is hours, **M** a day or two, **L** includes design and may need a spec first. *(no code)* needs knowledge of the repos or the release process. To take one, open an issue that names it so we do not collide.

**Reading a verify item.** It names the command to run, what to check in the result, and what a failure should become. It has no size and nobody takes it: whoever runs it says so on the issue.

**Keeping it true.** When a build item is built, delete it here and delete its line from the spec's **Not built yet** list, in the same change. When a verify item is run and passes, delete it. When it fails, delete it and add the defect as a build item.

| Section | Means |
|---|---|
| [Verify in a real run](#verify-in-a-real-run) | Built or configured, shown only by running `gero` for real; not work to pick up |
| [Before V1](#before-v1) | Needed for v1.0.0 |
| [After V1](#after-v1) | The v1.x releases, soon after |
| [Before V2](#before-v2) | Needed for the v2.0.0 gate |
| [Moonshot and wishlist](#moonshot-and-wishlist) | Wanted, with no date |
| [On request](#on-request) | Built only if someone asks |

---

## Verify in a real run

Each is built and passes its tests, which use fakes. What follows is what a test cannot show. Run it, and report on the issue.

* **`repo sync` is safe to run again for PromFed.** After the PRs of a first run are open, run `gero repo sync prometheus-federator` again: it says each PR is already open and makes none. Then change what it would write (a new k3s patch, or a holding edited) and run it a third time: the earlier PR of that branch is commented on and closed, and one replaces it. [REPO_SYNC](specs/REPO_SYNC.md)
* **`repo sync` reads the tags of k3s in a reasonable time.** k3s has thousands of tags, listed once for a run. Check the time of the run above and that the host does not rate-limit it.
* **`ship` and `ci:ship` behave as before the move to `internal/proposal`.** `repo sync` runs on the same conveyor and has been run for real, which shows the commit, push and PR path. What is left is `ship`'s own: run `gero ship <project> --dry-run --no-push` and `--refresh` on a project with open bump PRs, and a `ci:ship` run in a workflow, and compare the report and the JSON with what an earlier build prints. A difference is a defect. [PROPOSAL](specs/PROPOSAL.md)
* **`ci:ship` repairs the bot's conflicting PRs on its own.** In a producer's release workflow with open bot PRs, some of which conflict with their base and some only behind it, run `gero ci:ship <project> <tag>` with no `--refresh`. The conflicting ones are refreshed (branch replaced, description and refresh comment updated) and the others are reported as already open with `--refresh=stale to rebuild`. A PR refreshed that did not conflict, or one left conflicting, is a defect. [CI_SHIP](specs/CI_SHIP.md)
* **`repo backport` works against a real merged PR.** Run `gero repo backport <project> <line> <pr> --dry-run` on a PR merged by squash, one by rebase and one by merge commit, and compare the picks it names with the commits a person would pick. Then run a bundle of two (`12,15`) with one of them already cherry-picked by hand onto the target: the report names the one it left out and opens the single-PR form. Then run one for real, and one on a PR known to conflict: the editor opens on the directory, continue publishes with the files named in the body, and abort leaves the clone as it was. A difference is a defect. [BACKPORT](specs/BACKPORT.md)
* **`ship` into a charts v1 branch removes a previous RC as BRO's `push-to-charts` does.** On a local clone of charts, run BRO's `run-local.sh --dry-run` and `gero ship backup-restore-operator --to rancher-charts --no-push` for the same tag and line, once for an RC after an RC and once for its stable, and compare the commits, the files, `release.yaml` and the title. The chart archives and `index.yaml` differ only in build time and digest. Any other difference is a defect. [CHAIN_TRACING](specs/CHAIN_TRACING.md#the-charts-bump)
* **`workflows sync` opens and finds again its PRs on BRO.** Run `gero workflows sync backup-restore-operator --dry-run --preview`: each live branch shows the files it would add or change. Then run it for real: one PR for each branch, with every rendered file and `GERO.md` in one commit. Run it again: each PR is already open and none is made. Change a template on `automation-core` and run it a third time: each earlier PR is closed and one replaces it. Any other result is a defect. [WORKFLOWS](design/WORKFLOWS.md)
* **`auth status` reports a real installation token's 403.** Run `gero auth status` in CI with an installation token that cannot reach the consumer: it says why, and exits as documented. Tested with fakes only. [EXECUTION_CONTEXT](specs/EXECUTION_CONTEXT.md)

---

## Before V1

### Ship from CI

`gero ci:ship` replaces the push scripts of `scc-operator` and `shell`. It runs for one release event, as the final step of that repo's release workflow, over the checkouts the workflow provides. [CI_SHIP](specs/CI_SHIP.md)

* **S: Drive a release event through `ci:ship` against fakes.** A produced tag goes in, and a PR is opened for each consumer branch of its line. A push rejected because the branch moved fails the run, and nothing is retried. Done when a test shows both.
* **S: Write the step summary and put the workflow run URL in the PR body.** One report model with two renderings: a fuller one for the job log and a shorter one for comments. Done when a run writes `GITHUB_STEP_SUMMARY` and the PR body names the run.
* **M: Run steps `from: producer` and `from: central`.** `steprun` refuses both. Done when a step runs a script from the producer's checkout or from the bundle, in `ci:ship` only. [APP_CONFIG](specs/APP_CONFIG.md)
* **S: Print the preflight line that names workstation signs under a forced CI context,** in `gero ship` and `ci:ship`. It only warns. `clicfg.WorkstationSigns` has no caller. Done when forcing the CI context on a workstation prints the line. [EXECUTION_CONTEXT](specs/EXECUTION_CONTEXT.md)
* **M: Move `shell` onto `ci:ship`, and remove the push scripts of `shell` and `scc-operator`.** Both workflows install a pinned, signed `gero`. Done when neither repo has a push script.

### Tracing the chain

One chain runs `kuberlr-kubectl`, BRO, `rancher/charts`, `rancher/rancher`. Chains differ by line: before v2.16 Rancher holds a charts branch directly, from v2.16 the commit comes through the Assets image, and some components touch neither. Every item below follows each project's own holdings by line and assumes no fixed path. [CHAIN_TRACING](specs/CHAIN_TRACING.md)

* **M: Read a commit that a repo holds, at a ref.** The config models and validates the kind; the engine skips it. For `assets-pins-charts` it needs the charts v2 path read, which nothing reads yet. Done when `gero repo status` and `gero lines resolve` report what a commit holding holds. [UPDATE_ENGINE](design/UPDATE_ENGINE.md)
* **S: Show the commit behind a held branch in the Follows section of `repo status`,** as an estimate: the newest commit of the branch at or before the time of the holder's own commit. Done when a Follows row shows it, labelled as an estimate. [CHAIN_TRACING](specs/CHAIN_TRACING.md)
* **M: Read the commit pinned in `lock.yaml` at a ref and compare it with the head of the stage's branch.** Done when `repo status` says whether the newest Assets tag was built from today's charts branch.
* **S: Confirm where Rancher holds the charts branch.** Before v2.16 it is `CHART_DEFAULT_BRANCH` in `package/Dockerfile`; find the file and key for v2.16 and later. Done when each line's holding names the right file and key and a test reads it.
* **M: Check a held tag's stage against the release team's rule.** The rule comes from the release team. Done when a mismatch is reported by `repo status` or the walk.

### Charts automation

BRO's release becomes a PR in `rancher/charts`. The team has bash tooling for this today, and the strategy is an abstraction of it. [CHAIN_TRACING](specs/CHAIN_TRACING.md)

* **S: Try the Frameworks team's charts v1 update with another team's chart, and rename it generic.** `charts-v1-frameworks-update` (regenerate the chart, list it in `release.yaml`) is likely what other teams' landings take too. Done when a second team's landing uses it, under a name that is no team's.
* **S: Let an Edit's `env` values use its landing's names.** A strategy's `with`, a step's arguments and the pull request title use them already; `env` is rendered from `goToolchain`, `line` and `branch` only ([O4](design/CONFIG_UNITS.md#o4-what-is-the-shape-of-an-edit)). Done when an `env` value can use `<% chartBase %>`.
* **S: Check charts' floors against charts' `config/version_rules.json`.** The floors in charts' Stream are a local copy of charts' own encoding of a line as a major, as `rancher.lines.yaml` is of the lifecycle dates. Parse the file and compare, as `internal/lifecycle` does for the page. Done when a floor that differs from the file at a charts branch is reported.
* **S: Ship a chart release whose line has ended to the oldest maintained line above it.** A release goes to the line its major names ([O14 addendum](design/CONFIG_UNITS.md#o14-addendum-a-charts-major-is-a-floor)); a line past its end of life has no branch to take it today. Done when a release of an ended line's major is planned for the next maintained line and keeps its major.

### Charts v2

From v2.16 charts works from `staging` and `production`, shared by every line, and a chart's major says which lines a release serves ([rancher-charts](process/rancher-charts.md)). What `gero` writes there is decided with this work; the items below are what reading and planning need. [CHAIN_TRACING](specs/CHAIN_TRACING.md)

* **M: Add the `chartVersion` scheme to `internal/tagscheme`.** It reads the part after `+up` and answers Valid, LineOf, Latest, IsStable and Compare. Done when the `rancher-charts` stream resolves its newest tag instead of failing with "scheme chartVersion is not built".
* **M: Pick a chart line's release by its floor.** A line takes its newest release whose major is the highest at or below its `floor`, and one release serves several lines ([O14 addendum](design/CONFIG_UNITS.md#o14-addendum-a-charts-major-is-a-floor)). Needs the `chartVersion` scheme. Done when the cases of v2.11 with v2.12 and of v2.17 with v2.16 pass as tests.
* **S: Give a block of `branches` its own pull request fields.** `title`, `labels` and `botLabels` on a block override the Project's for its lines ([O14](design/CONFIG_UNITS.md#o14-how-does-a-repos-branch-layout-change-for-some-lines-only)); `ship`, `repo sync`, `backport` and the pull request executor read the fields of the target's line. Done when a block's title is the title of a pull request to one of its lines, and a line of another block keeps the Project's.
* **M: Open one pull request for each shared branch.** Lines of a `stageBranches` block share their branches, so one release that two of them take lands once, and a shared branch is reported for every line it serves, not only the first listed. Done when shipping one release to two lines of `staging` plans one pull request, and `repo status` shows the branch for each line.

### The config contract and the foundation

* **M: Freeze the field names of the graph's kinds, and move `graph.gero` to `v1`.** Done when the schemas, `config/`, the tests and [APP_CONFIG](specs/APP_CONFIG.md) agree.
* **S: Validate every file of `config/` against the JSON Schemas in a Go test.** Needs a validator module, which needs an entry in [DEPENDENCY_POLICY](specs/DEPENDENCY_POLICY.md). Done when an invalid file in `config/` fails `go test`.
* **S: Make `gero config validate` and `gero doctor` build the update engine and report its errors,** so a strategy that cannot run fails there and not at `ship`. Done when an unbuilt strategy named in config is reported by both.
* **S: Add the exit-code helper.** A usage or validation error exits 2. Done when a typed error maps to 2 in `Execute` and each command class has a test. [CLI_FRAMEWORK](specs/CLI_FRAMEWORK.md), [DOCTOR](specs/DOCTOR.md)

---

## After V1

### Tracking and the reconciler

Tracking issues show where each release stands, and `gero ci:reconcile` keeps them true. It runs on a cron, which catches periodic work and drift from people editing issues and PRs across repos, and on `repository_dispatch`, which is nearer to real time. Both are planned together. [METADATA](specs/METADATA.md)

* **L: Write and render the state block of a tracking issue:** the part a machine reads and the view a person reads. Done when a fixture issue round-trips and renders.
* **L: Build `gero ci:reconcile`.** It brings the tracking issues in line with what the repos hold, with its reads and writes of issues, check runs and releases behind an interface of its own, and runs from both triggers. It is a stub today. Done when a fixture-driven test reconciles drift in either direction.
* **M: Create the `gero/stale` and `gero/superseded` labels on demand and reconcile them.** Done when a superseded PR gains the label and a current one loses it.
* **M: Honor `gero/hold`.** Check for it before work, so a held line is skipped, with a warning on workstation commands. Done when a held line is skipped and says why.
* **S: Define the `gero/*` label names once,** as constants the whole tool shares. Done when no label name is written twice.

### Chart release tracking

A chart release is tracked on charts' `automation-core` branch, the same for charts v1 and v2, as a unit of its own ([O16](design/CONFIG_UNITS.md#o16-how-is-a-release-tracked-on-automation-core)).

* **L: Open the tracking pull request on `automation-core` with a command of its own.** Explore first what a tracking pull request looks like (its title, the lines it covers, the entries and flags) and what of it varies, asking the graph for what it already knows, then decide the config shape. Done when the command opens the pull request for a chart release and a dry run's entry matches one the team writes by hand.
* **M: Run the tracking command as a step of a `ship` into `rancher-charts`.** On a workstation it follows the bump in the same run; in CI with tracking issues, after the bump has merged. Needs the command. Done when one `ship` of a BRO release plans the bump and the tracking pull request.

### The Procedure

* **L: Build the `Procedure`, the smallest form first.** Several changes of one release, with an order or a gate between them, and a change's declared outputs read by name by a later one ([O18](design/CONFIG_UNITS.md#o18-how-do-several-changes-go-together)). Done when one release opens two changes in order, the second reading an output of the first, and the second can also run alone from what the first merged.

### Workflow rendering and `VERSION.md`

A repo owns its workflow templates, its `gero.yaml` says which go to which lines, and `gero` renders them with every value that falls behind resolved from the graph, replacing the `automation-core` branch tooling. [WORKFLOWS](design/WORKFLOWS.md)

* **M: Build `gero workflows verify`.** Exits 3 when a rendered file differs in anything but a newer resolved value. Settle whether it needs a YAML lock file first. Done when a hand edit fails it, and a newer action pin written by Renovate does not.
* **S: Make `gero workflows sync` never move a value back.** Read each branch's files back against their templates, as `verify` does, and write the newer of what is resolved and what the branch holds. Needs `verify`. Done when a branch whose action pin Renovate moved past the newest stable release keeps it in the `sync` pull request. [WORKFLOWS](design/WORKFLOWS.md#renovate)
* **S: Refuse a `WorkflowsConfig` that leaves a default-branch workflow off the default branch.** Read each template's `on:`; a path written by a template on an event GitHub starts only from the default branch (`schedule`, `workflow_dispatch`, `workflow_run`, `issues`, `issue_comment`, `repository_dispatch` and the rest of its list), that no entry writes for the default branch's line, is an error at validation and at render. Done when such a config fails both, naming the path, the event and the line; a `push`, `pull_request` or tag workflow limited to release lines passes; and BRO's two push-to-charts flavours at one path, only one of which reaches main, pass. [WORKFLOWS](design/WORKFLOWS.md#workflowsconfig)
* **M: Run `gero workflows sync` on a schedule in CI.** Done when a new release of an action used by BRO's templates reaches each branch as a PR.
* **S: Render BRO's branches with `gero`.** Its templates and `gero.yaml` are on `automation-core`; its branches still hold the prototype's files. Done when each live branch holds the rendered workflows and their `GERO.md`, through `sync` or by hand, and the old `deploy-workflows.yml` and `stage-charts.yaml` are gone from them.
* **M: Move `shell` onto `gero workflows`,** with its release workflow as its first template. Done when every live branch's `release.yml` is rendered from it.
* **M: Generate `VERSION.md` from `branches.lines` and `RancherLines`.** The columns and format are chosen per repo: a `Project` config opts into the ones it wants. Done when a config with two different choices produces two different files, and `verify` detects drift.

### Lines and lifecycle

* **M: Build `gero lines sync`.** It fetches the SUSE lifecycle page, updates the dates in the lines file and shows the diff first. `internal/lifecycle` parses the page and nothing calls it. A new line is still added by hand. Done when a changed date on a fixture page produces a reviewed diff.
* **S: Make `gero doctor` flag drift between the lifecycle dates and the page.** Needs `lines sync`.
* **S: Raise the `lifecycle-date` warning** when a release is shipped to a line past a lifecycle date. Done when the rule is in `rules.go` and the [CONFIG_SCHEMA](design/CONFIG_SCHEMA.md#warnings) table says so.

### Release status and the task commands

* **M: Show in `gero repo status` how many releases a consumer is behind.** Count the tags in the line's series newer than the version held. The per-series index belongs in `internal/tagscheme`, and the engine has to hand back the version it found (`TODO(release-state)`). [REPO_STATUS](specs/REPO_STATUS.md)
* **M: Show in `gero repo status` the open bump PR of a consumer that is behind,** as a tier of its own, reusing `pulls.Service` and the marker lookup. Done when a behind consumer with an open bump PR shows it; the lookup is the one in the tiers of [PUSH_TO_REPO](specs/PUSH_TO_REPO.md#branches-and-pr-identity).
* **S: Show in `gero repo status` the images a release publishes,** from `registry.CheckProject`, behind an option.
* **S: Show a pin as an edge in `gero lines resolve`.** The pinned module is read against what its pin requires in `repo status`; `lines resolve` still shows no edge from the pinning release to the module. Done when `lines resolve` draws wrangler to lasso for the lines of the wrangler holding. [TOOLING_GOALS](design/TOOLING_GOALS.md)
* **S: Warn in `gero ship lasso` when the tag is below what the consumer's wrangler requires.** Needs the go.mod of the wrangler the consumer holds. Done when shipping an older lasso than that wrangler needs says so on the target. [PUSH_TO_REPO](specs/PUSH_TO_REPO.md)
* **M: Let `gero ship --line` take lines held on different streams,** such as `wrangler --line v2.15,v2.16 --to bro`, as one plan for each stream. It is refused today. Done when each line gets the release of its own stream in one run. [PUSH_TO_REPO](specs/PUSH_TO_REPO.md)
* **M: Enforce `requiresPrerelease` for tags made by hand or by a workflow.** `gero repo tag` enforces it only for its own tags. Done when a stable tag without a prior prerelease is reported wherever it was made. [IMPLEMENTATION](IMPLEMENTATION.md)
* **M: Move closing superseded PRs, the plan and the publish steps out of `internal/proposal` into `internal/task`.** Behaviour does not change. Done when the conveyor calls tasks for each step and the tests of `ship` and `repo sync` still pass. [PROJECT_LAYOUT](specs/PROJECT_LAYOUT.md)
* **S: Print the preflight line in `gero repo branch` and `gero repo tag`,** which do not print one. Done when both name the acting identity and how it signs. [EXECUTION_CONTEXT](specs/EXECUTION_CONTEXT.md)

### Checks over the chain

Read-only, on the walk. [TOOLING_GOALS](design/TOOLING_GOALS.md)

* **M: Walk several hops in `gero lines resolve`.** For each line, the slice of the network the hub reaches through the Holdings that apply to the line, of every kind, and the pins: a subgraph, rendered from the hub with a node met again named and not expanded, bounded by `--depth`, its nodes and edges in `--json`. Config only. Done when on v2.15 `kuberlr-kubectl`, BRO, `rancher-charts` and `rancher` are one connected slice, through `rancher-follows-charts-branch`, and on v2.16 `rancher-charts`, `rancher-assets` and `rancher` are, through `assets-pins-charts`. [LINES_RESOLVE](specs/LINES_RESOLVE.md)
* **L: Check stable readiness:** would a stable Rancher build be valid with what Rancher holds? Needs the walk, read on the host along its slice. Done when the answer names what blocks it and how many projects were traced.
* **M: Check line consistency:** does each hop hold a version of its own line? Done when a hop holding another line's version is reported with its path.

### Config and CLI

* **M: Add `gero config show --resolved`,** which prints the graph with defaults applied. [APP_CONFIG](specs/APP_CONFIG.md)
* **M: Add one `ui.Confirm`** for `ship`, `repo tag`, `shell install` and `doctor self-update`, which each draw their own `[y/N]`. Done when all four use it. [CLI_OUTPUT](specs/CLI_OUTPUT.md)
* **M: Give every command the logger through the context.** `ship` builds its own in `cmd/` and no other command logs. Done when one logger is built and handed down. [CLI_OUTPUT](specs/CLI_OUTPUT.md)
* **M: Narrow `ship.Git` and `ship.Remote` to what each task calls.** Both carry every method any task needs. Done when each task takes an interface of its own.
* **S: Add `--json` to `gero config validate` and `--output env` to `gero auth status`.** Done when each renders and exits as the text form does. [CLI_FRAMEWORK](specs/CLI_FRAMEWORK.md)

### Repo sync

`gero repo sync` is the pull side of `ship`: it brings what a project holds in line with config, one PR for each branch. It does series holdings and release holdings now. [REPO_SYNC](specs/REPO_SYNC.md)

* **M: Bring a commit or branch holding in line with `repo sync`.** The wanted value is the head of the producer's branch for the stage. Needs "Read a commit or a branch that a repo holds, at a ref" under Tracing the chain first: the engine skips both kinds today. Done when a differing commit holding is written by `sync` through an Edit.
* **M: Run `repo sync` for every project a team owns.** Done when one command opens the PRs of each owned project and reports each by project.

### Backports

`gero repo backport` carries a merged PR down to release branches. [BACKPORT](specs/BACKPORT.md)

* **M: Reuse a branch an earlier backport run left in the clone.** The conveyor knows a branch as its own by the author of its commits, and a pick keeps the original author, so a second run after `--no-push` stops at "not ours to change". Done when a second run finds the branch of the same picks and reuses it, and one of someone else's is still refused.

### Doctor and the workstation

* **M: Add the online checks to `gero doctor`:** the token can open PRs, access to the tracker repo, push access to each fork, and a clone far behind its upstream. [DOCTOR](specs/DOCTOR.md)
* **S: Make `gero doctor --online` warn when a newer `gero` release exists.** Done when a stand-in releases source drives a test. [SELF_UPDATE](specs/SELF_UPDATE.md)
* **S: Add a `gero doctor` check that the shell block is installed and current.** [SHELL_SETUP](specs/SHELL_SETUP.md)
* **M: Make `gero config resolve repos -v` log the scanned directories, the remotes read and why each candidate matched or not.** [WORKSPACE](specs/WORKSPACE.md)
* **S: Complete the project argument of `gero cd` from the config.** [SHELL_SETUP](specs/SHELL_SETUP.md)
* **M: Verify a real signed release bundle in a test or CI step.** Today the self-update tests use a stand-in verifier. Done when a captured `.sigstore.json` is verified by the real verifier against the real signer identity. [SELF_UPDATE](specs/SELF_UPDATE.md)

---

## Before V2

* **L: Automate "branch for X".** Compose `gero repo branch`, the update of `branches.lines`, `VERSION.md` and the workflow render, in an order settled first. Done when a real Rancher line cut runs through `gero`, which is a gate of v2.0.0. Needs the rendering work above. [IMPLEMENTATION](IMPLEMENTATION.md)

---

## Moonshot and wishlist

**Moonshot**

* **L: Automate adding a new Rancher line and its branches,** end to end. A new line is added by hand until then, since its Kubernetes range is not on the lifecycle page.
* **L: Write the spec for the dashboard** (its command is `dashboard` or `triage`, still to name), then build it. [PHASES](PHASES.md)
* **L: Write the spec for the QA bridge.** [PHASES](PHASES.md)

**Wishlist**

* **S: Report a code freeze on a target branch.** The org's code freeze ruleset names frozen branches. A freeze does not stop `gero` preparing a pull request, so this is a note in the plan and the report, not a skip. Done when shipping to a frozen branch says it is frozen and still opens the pull request.
* **M: Forward-port a chart release into newer lines.** A chart whose Rancher range has no upper limit is forward-ported by its team into newer lines' branches; `gero` ships only to the line its major names. Done when shipping such a release can also open the forward-port pull requests, and a release with an upper limit opens none. [CHAIN_TRACING](specs/CHAIN_TRACING.md)
* **S: Offer an Action that calls `gero ci:ship` from a shipping repo.** It joins the other composite actions in [ACTIONS](specs/ACTIONS.md); where it needs a token and a user file is decided with the first repo that uses it.
* **S: Publish the JSON Schemas at a stable URL,** then wire them into the team's editors (no code). [APP_CONFIG](specs/APP_CONFIG.md#json-schemas)
* **S: Add a paste-safe mode to `gero doctor`** that leaves out local paths. [DOCTOR](specs/DOCTOR.md)
* **M: Improve the REPL:** a short `help` of its own commands, a one-line hint for an unknown name, `!<command>` for a shell line, and an opt-in prompt prefix when `GERO_REPL` is set. [REPL](specs/REPL.md)
* **M: Support more shells and test the scripts for real:** Windows PowerShell 5, nushell and elvish, and tests that run the generated scripts in real fish and `pwsh`. [SHELL_SETUP](specs/SHELL_SETUP.md)
* **M: Add golden files under `testdata/` for command output,** which tests compare as strings today. [TESTING](specs/TESTING.md)
* **M: Add a pty harness** to test the REPL and prompts in a terminal. Needs a dependency decision in [DEPENDENCY_POLICY](specs/DEPENDENCY_POLICY.md).
* **L: Infer the upstream, fork, `githubUser` and release line from the working directory,** with an `inferred` source in `gero config show`. [WORKSPACE](specs/WORKSPACE.md)
* **S: Let a clone's fork have a repository name other than the upstream's** under `githubUser`. [CLI_CONFIG](specs/CLI_CONFIG.md)
* **L: Add a go-git client** for the git work that runs the `git` binary. The seam is there (`TODO(go-git)`). [GITHUB_ACCESS](specs/GITHUB_ACCESS.md)

---

## On request

Not planned. Each is built if someone asks, and not before.

* **GitHub hosts beyond github.com:** a `host` setting (`GERO_HOST`, `--host`) used by credentials and by the SSH URL of `gero repo clone`, and API base URLs for `*.ghe.com` and `github.localhost`. [GITHUB_ACCESS](specs/GITHUB_ACCESS.md)
* **Commands for the steps of `ship` used alone:** push a branch, open a PR, make a bump commit, close superseded PRs. Wait for a second caller. [TASK_COMMANDS](specs/TASK_COMMANDS.md)
* **`gero repo status --depth`:** Sources and Consumers followed past one hop, along the slice of [the walk](#checks-over-the-chain). `repo status` of each hop answers it today. [CHAIN_TRACING](specs/CHAIN_TRACING.md)
* **`gero repo branch --from <ref>`.** [TASK_COMMANDS](specs/TASK_COMMANDS.md)
* **A branch shorthand with `@`, sharing `resolvePushTarget`, and a config setting for a step's commit.**
* **`gero doctor self-update --version`** to install a named release or roll back. [SELF_UPDATE](specs/SELF_UPDATE.md)
* **A `trusted_root.json` given to `gero doctor self-update` by file,** for offline use. [SELF_UPDATE](specs/SELF_UPDATE.md)
* **A Windows build.** [SELF_UPDATE](specs/SELF_UPDATE.md)
* **More REPL prompt placeholders,** such as the status of the last line. [REPL](specs/REPL.md)
* **Running the checks of `gero doctor` in parallel.** [DOCTOR](specs/DOCTOR.md)
