# Chain tracing

**Status:** the hop between Assets and Rancher and BRO's bump into a charts v1 branch are implemented, and the config for the hops through charts is written. Reading a commit or branch holding, the walk through several hops, the stage check of a held tag and the `chartVersion` scheme are not built ([Not built yet](#not-built-yet)).

`gero lines resolve` and `gero repo status` answer "what is the state of this whole release chain?" from the central config and from what GitHub already holds, with no tracker. This spec is how they follow a chain through its hops, including the hop through the Rancher Assets image that connects `rancher/charts` to `rancher/rancher`, which we do not own. What the chain looks like is in [rancher-assets](../projects/rancher-assets.md) and [rancher-charts](../projects/rancher-charts.md); the graph that answers it is [CHAIN_MODEL](../design/CHAIN_MODEL.md).

## The chain of one line

```
BRO tag ──bump PR──▶ charts dev-v2.15 ──promotion──▶ charts release-v2.15     (the release team promotes)
                          │                                │
                          └── lock.yaml pins the commit ───┘   (rancher-assets builds from both)
                                          ▼
                 rancher-assets tag v2.15-20260915T1243Z[-dev]                 (the release team's CI)
                                          ▼
              rancher/rancher release/v2.15  build.yaml: defaultAssetsImage    (the release team's CI opens the PR)
```

Our own hop is the first one. The others are the release team's, and `gero` reads them.

## Stretches

The chain is traced from its far end back, one stretch at a time:

1. **Assets and Rancher.** What Rancher holds in `defaultAssetsImage`, which Assets tag that is, and the reverse: which Rancher branches hold a given Assets tag. It establishes the shared release scheme, observed edges and stewardship.
2. **Charts to Assets.** Which charts commit an Assets tag was built from, and the dev and stable tiers of `rancher/charts`.
3. **Our projects to charts.** BRO's tag into a charts bump, one Edit ([UPDATE_ENGINE](../design/UPDATE_ENGINE.md)).

## What the config says

The config for all three stretches is in `config/`. Tracing reads these parts of it ([CONFIG_SCHEMA](../design/CONFIG_SCHEMA.md)).

* **Stages.** A project whose branches come in tiers has a branch for each stage per line, `branch: {dev: dev-v2.16, stable: release-v2.16}`, with the stages named in `branches.stages`. The stages are `dev` and `stable`, the two the tag schemes have. A holding names the stage it is found on (`holds.stage`), and the chain answers the branch of a line for a stage (`BranchOfLine(line, stage)`). A branch name found in another project's file maps back to its line and stage through this table, with no naming pattern to get wrong. A producer of ours lands on `dev` and the release team promotes to `stable`.
* **Lines in tags.** A project whose layout is `single` lists its lines in its stream, and the `calverLineStage` scheme says how its tags spell a line and a stage. `rancher-assets` has one branch and tags like `v2.16-20261030T1111Z-dev`. A line is added when the project is used for it. A tag that does not parse, or is of a line not listed, is skipped, so no code discovers lines from tags, and the edge to Rancher reaches only the lines both projects list.
* **Stewardship: `repo.managedBy` and the active team.** `managedBy` says which team, or list of teams, is responsible for a repository, each by its `Teams` id ([CONFIG_SCHEMA](../design/CONFIG_SCHEMA.md#teams)). There is no `owned` field: a project is **owned** when its `managedBy` is, or lists, the **active team context gero works in when run** (`team`, default `orbs`, [CLI_CONFIG](CLI_CONFIG.md)), and gero ships from what it owns.

  | `managedBy` | What it means to the active team |
  |---|---|
  | the active team | Owned: `gero` ships its downstream, `repo clone --all` clones it, its `from: producer` steps run |
  | other teams only | Not ours: that team's own tooling ships its downstream, and `gero` observes |
  | a list with the active team | Owned, as if it were the only one: each team listed owns it, so each team's `--all` takes it |
  | `shared` | No team owns it and every team may write into it, as for `rancher/rancher`. It is observed as a producer, and no team's `--all` or bare ship takes it |
  | unset | Unspecified: observed, and reported as unspecified. An external repo has no `managedBy` and no owner |

  A release holding **of a project the active team does not own** is observed: `gero` reads where it stands, and a bare `gero ship` never opens a PR for it. `gero ship <producer> --to <consumer>` is the exception, for a consumer the active team owns or one that is `shared` ([PUSH_TO_REPO](PUSH_TO_REPO.md#shipping-another-teams-release)). A holding **in** a project the team does not own is written as usual, which is how `rancher/rancher` receives its bumps. `managedBy` is shown in reports and in the message when `gero ship` declines an observed project. To take over a repository another team manages, change its `managedBy` to the team that will run `gero` for it.
* **Which stream a line holds.** A holding is indexed by its artifact, and with it by its holder and the lines it applies to. For a producer with a stream for each minor, the stream a consumer holds for a line is the one whose Holding applies to the line, and the `finalDestination`'s Holding of the same producer is the reference the consumer is compared with, in the config (`stream-differs-from-destination`) and, by reading its file, when a release is shipped ([PUSH_TO_REPO](PUSH_TO_REPO.md#choosing-the-route-when-a-consumer-takes-several-streams)).
* **A stage on a holding.** On a release holding it is the stage of the holder's branch written to. On a commit or branch holding, `stages` names the stages of the producer to read. A release holding that sets none follows whatever stage the consumer holds: `rancher-holds-assets` sets none, since Rancher holds a `dev` Assets tag until the release team makes a stable release.

## Tag schemes

A scheme is code, named in config and claimed from one registry, as update strategies are, and table-tested on real tags. It answers which line a tag is for, which stage, in what order tags of one line and stage come, and which tag is the newest.

* **`internal/calver`** is the tag format of `calverLineStage` and nothing else: `Parse` a name into a line, stage and UTC time, `Compare` two tags of one line and stage, and `Select` the tags of a line and stage, newest first. It works on names.
* **`internal/tagscheme`** is what every reader of a project's releases asks, chosen from the stream's `scheme`: its lines, the line a tag is in, the newest stable and prerelease of a line, and the newest of either kind (`Newest`), whether a tag is stable, and the order of two tags. `ship` and `repo status` call it and carry no scheme code of their own. `lines resolve` reads the config alone. `repo tag` and `internal/releasetag` are for tags a person makes, so they stay semver and `repo tag` refuses a project whose tags its own CI makes. They are told the newest tag by `tagscheme.Newest` and do not find it themselves.

**`calverLineStage`** (the Assets tags): the format is `v{minor}-{YYYYMMDD}T{HHMM}Z`, with `-dev` after it for dev. The date is UTC and to the minute, and it is the commit time of the commit that was released, not the build time; prod and dev tags of one commit share it. The stage is the suffix (`-dev` is `dev`, none is `stable`) and the line is the `v<% minor %>` prefix. The newest is the greatest timestamp among the tags of the line and stage, filtered first and sorted second, since sorting every tag together mixes the stages. A tag that does not fit is not a release of that line.

## Charts as a project

`rancher/charts` is unowned and managed by the release team. It has no tagged releases: from v2.16 on the tagged releases of its content are the Assets tags, a project of their own, and before v2.16 Rancher names a charts branch directly. Some components touch neither Assets nor charts. The chain differs by line and by component, so the walk assumes no fixed path and follows each project's own holdings by line. Charts is traced two ways, by line:

* **From v2.16, through Assets.** The charts commit an Assets tag was built from is pinned in Assets' `lock.yaml`, which the `assets-pins-charts` holding names. What Assets holds is that pinned commit, and what it should hold is the head of the stage's branch, so the answer is whether the newest Assets tag was built from today's head, and which tag first contains a given charts commit.
* **Before v2.16, directly.** What Rancher holds is a charts branch name, the `CHART_DEFAULT_BRANCH` key of `package/Dockerfile` (the `rancher-follows-charts-branch` holding, up to v2.15), which the line's `branch` map turns into the stage held. Rancher does not say which commit, so the commit is an **estimate**: the newest commit of that branch at or before the time of the Rancher commit. It is a lower bound, shown labelled as an estimate and never as a pinned fact.

A holding's `holds.lines` is a `{since, until}` range of lines, so each holding is read only where it exists.

### Charts branches by line

Up to v2.15 charts has a pair of branches for each line, `dev-v2.X` and `release-v2.X`, and a package file is on the dev one. From v2.16 the two stages are carried by branches shared by every line (`staging` for dev, `production` for stable, as Assets' `lock.yaml` names them and Rancher follows), and a chart's version prefix says which lines it serves. The v2.16 pair of the old shape exists and mirrors the shared branches; nothing is made there. A `stageBranches` block of `branches` says the shared branches, and the Stream's `floor` of each line says which release a line takes ([O14](../design/CONFIG_UNITS.md#o14-how-does-a-repos-branch-layout-change-for-some-lines-only)). The config holds the lines from v2.16 in such a block, and nothing is read through the shared branches yet: a holding in charts stops at v2.15, and no hop through them is traced.

### Charts releases

A chart has no tag. Its releases are the versions listed in the index charts publishes on a branch: each entry has a `version` (`CHART+upUPSTREAM`), an `appVersion` (the project's own version, which is what a chart's PR was made from) and an annotation that states the Rancher range it serves. The `chartVersion` scheme reads a chart's releases from the index of the stage's branch, orders them by the chart's version, and tells stable from prerelease by the part after `+up`. The major of the chart version is the lowest Rancher version the chart supports, and it is the only part charts gives a rule: the minor and patch are the owning team's choice. A major is a floor: one release serves every line whose `floor` it is the highest major at or below, and a release ships to the line its major names ([O14 addendum](../design/CONFIG_UNITS.md#o14-addendum-a-charts-major-is-a-floor)).

## The charts bump

The charts bump is an abstraction of the team's existing tooling for Charts PRs (BRO's `push-to-charts`): one Edit replicates the team's process, script by script and commit by commit, and its strategies (`chartsRemovePreviousRC`, `chartsReleaseEntry`) take their settings from `with:`, so others can use them. It turns BRO's tag into a charts bump, and each strategy reports what it wrote through `Result.Changes`. It is for charts v1, the lines up to v2.15; the lines from v2.16 are charts v2, and the v2.16 branches of the old shape are left alone. A release ships to the line its major names, or to the oldest maintained line above it when that line has ended; forward-porting it into newer lines is the chart's team's act. Tracking the chart version on `automation-core` is not part of it: the team's `push-to-charts` does not do it, and it is a unit of its own, a command first and then a step a `ship` into charts can run ([O16](../design/CONFIG_UNITS.md#o16-how-is-a-release-tracked-on-automation-core)).

### What a bump does, and where each part is said

Everything that varies by project, file or line is config, and code holds only the rules that have no name in config yet. More of it moves to config as those rules get names, such as a Holding `format`, a landing's `pattern` or an Edit `strategy` that another project can use.

The bump of one line is one landing and one Edit, in the order of the Edit's three parts ([CONFIG_UNITS](../design/CONFIG_UNITS.md#o4-what-is-the-shape-of-an-edit)):

| # | Part | Where | How | The team's script |
|---|---|---|---|---|
| 1 | The base version and the release the package holds now, and the new base | the landing, before the plan | The Holding of `bro-charts` is a landing with the pattern `followUpstream`. It reads the base at charts' intake (the package file's `version`) and the release the Holding holds, and works out the new base: its major the floor of the range the release's chart states, through charts' `floor`; its minor and patch kept when the upstream's version less its prerelease is unchanged (an RC to an RC, or an RC to its stable), else the part that matches the part of the upstream that moved goes up by one, and the parts after it go to 0 | read in `remove-previous-rc` and `update-package-yaml` |
| 3 | The previous RC of the same upstream version | `preEdit` | The strategy step `chartsRemovePreviousRC`, given the base and upstream held (`<% heldChartBase %>`, `<% heldUpstream %>`): for each chart whose RC `release.yaml` lists, charts' `make remove`, and the version taken out of `release.yaml` | `remove-previous-rc` |
| 4 | The chart URLs and the base version in the package file | the action | The engine's write, with no strategy: the Holding of both parts of `bro-charts`, the chart and its CRD chart, each written from the release, and the landing's base at the intake | `update-package-yaml` |
| 5 | The app version in the chart's patch file (`generated-changes/patch/Chart.yaml.patch`), and the patches refreshed (`make prepare`, `make patch`, `make clean`) | `postEdit`, through the Step `charts-v1-orbs-update`, as 6 and 7 | A `setValue` step (`format: regex`), so the patch still applies, then three `run` steps, all one commit; the app version is no Holding, as nothing depends on it | `update-patches` |
| 6 | Regenerating the chart (`make charts`) | `postEdit` | A `run` step. The `make` steps need charts' build tools where `gero` runs, on a workstation or in CI; a tool that is missing fails the step with its own error, and nothing is committed | `generate-assets` |
| 7 | The new version in `release.yaml` | `postEdit` | The strategy step `chartsReleaseEntry`: `<% chartBase %>+up<% version %>` is put first in the list of the chart and of each chart that moves with it, once | `update-release-yaml` |
| — | The pull request title (`[<% branch %>] <% chart %> <% chartBase %>+up<% version %> <% releaseType\|… %>`) | config | charts' `pullRequests.title`, with the landing's chart and base; `<% releaseType %>` respelled `bump` for an RC and `UnRC` for a stable | `create-pr` |
| — | A commit for each script, in its order and with its title: the action's `commitTitle` for the package file, a step's for the others; the pull request's branch and body | the engine | As for every Edit | each script |

The landing's `<% chart %>` names the chart (`rancher-backup`), and the strategies' and steps' values use it with the values of the context.

### Not in the bump

* **The code freeze.** The team's tooling skips a branch that the org's code freeze ruleset freezes. A freeze is not a reason to stop preparing a pull request for when it thaws, so `gero` does not check it.
* **Charts v2.** From v2.16 the chart's team stages the charts from its own repo, and charts' shared workflow works out the chart version and opens the pull request on `staging`, so nothing is written in charts from outside. What `gero` does there is for the charts v2 work.
* **Un-RC from charts.** Charts asks the chart's repo to tag the stable from the newest RC, which publishes a release that the bump then ships as `UnRC`. The tagging is the producer's.

## Reading a hop

* **No new strategy.** What a hop holds is read by the holding that already names it. `rancher-holds-assets` on Rancher's `build.yaml` is read by the engine's check (`bump.CheckHolding`, which reads a file at a commit and writes nothing). Read-only comes from the project being unowned, not from a second strategy: `gero ship` refuses an unowned producer, and `Holdings` and `Sources` read it.
* **Rancher from charts.** What Rancher holds of a system chart (webhook, remotedialer-proxy) is a chart version in `build.yaml`, `CHART+upUPSTREAM`. It is a release of the chart's stream: the value is split at `+up` into the chart's version and the project's own, and the entry with that `appVersion` in the index of the line's dev branch is the release it holds. Charts is read first, so the version is there before Rancher holds it.
* **A branch or a commit holding is read, never written.** The holder's file is read at a ref, as for a release, and compared with the head of the branch it names (`assets-pins-charts` names a commit, `rancher-follows-charts-branch` a branch). Neither is a route that `ship` follows: no release goes down it.
* **The commit behind a held branch is an estimate.** Rancher says a branch, not a commit, so the commit shown is the newest of that branch at or before the time of Rancher's own commit, labelled as an estimate. A commit that `lock.yaml` pins is a fact and is not labelled.
* **Rancher from Assets.** What Rancher holds is the `defaultAssetsImage` key of `build.yaml` on a branch, and the scheme parses its tag. The stage of the tag held is shown, and neither stage is a warning.
* **Assets from charts.** The commit an Assets tag was built from is `chart-versions."<% minor %>".upstream-refs.<% stage %>.charts.commit` in `lock.yaml` at that tag. Comparing it with the head of the stage's branch in `rancher/charts` says whether the newest tag was built from today's branch (the cheap check). Reading `release.yaml` at that commit says whether a chart version is in it (the precise check).

## What the reports show

* **`gero repo status`** of a project shows what each consumer branch holds of its releases, and what it takes from each source. For Assets and Rancher that is the Assets tag held on each listed line, whether it is behind the newest release or dev tag (by date), and the stage held in `--json`. The same read gives both directions. A project whose lines are in its tags has a row for each line it lists, with its newest release tag as latest stable and a newer dev tag as latest pre-release, and no state or next tag ([REPO_STATUS](REPO_STATUS.md)). A hop that cannot be read is reported on its own and the rest is still shown.
* **A line with only a prerelease** is shown in Sources and Consumers: it is held against the newest release, and the latest stable column is empty, since no stable exists to compare with.
* **`gero lines resolve`** shows Assets as a source of Rancher on the lines Assets lists and says nothing of it on the others ([LINES_RESOLVE](LINES_RESOLVE.md)). It reads the config and never the network.
* **Two readings of one network.** `lines resolve` is the coarse reading: projects joined on the line, from the config alone, for every line. `repo status` is the refined one: rooted at a project, for each of its lines, what each branch holds on the host, one hop out. The refined reading shows no edge the coarse one lacks; a hop it cannot read is reported as unreadable.
* **Planned:** `lines resolve` shows a line's slice of the network from the hub through every hop, with a hop that does not fit the line reported as a gap where it breaks, and an observed hop marked as observed.

## Where it lives

* `internal/apis/v1alpha3` holds `managedBy`, the scheme of a stream, the stages and a holding's stage, and validates them. `internal/chain` answers the branch of a line, the stream and line of a tag, and who holds what ([CHAIN_MODEL](../design/CHAIN_MODEL.md)).
* `internal/calver` and `internal/tagscheme` are above. `internal/ship` refuses a producer the active team does not own, unless `--to` names a consumer it owns or one that is `shared` and asks the scheme for releases, lines and order; `internal/cli/repostatus` asks it for a project's latest tags.
* **The walk (planned):** a pure, cycle-safe query that returns the slice of the network a node reaches for a line, as a subgraph, through the `holds` edges whose Holding applies to the line and the `pins` edges ([CHAIN_MODEL](../design/CHAIN_MODEL.md#the-graph-as-nodes-and-edges)). The subgraph query is `internal/platform/graph`'s, and `internal/chain` gives it the line. `internal/cli/linesresolve` uses it, and reads no host.

## Not built yet

* Reading a commit holding at a ref (`assets-pins-charts`): it needs the charts v2 branches, which the `stageBranches` block will say ([O14](../design/CONFIG_UNITS.md#o14-how-does-a-repos-branch-layout-change-for-some-lines-only)). A branch holding is read (`rancher-follows-charts-branch`, for the lines it is for), and the commit behind the branch it names, as an estimate, is not built.
* Reading the commit pinned in `lock.yaml` at a ref and comparing it with the head of the stage's branch.
* Confirming where Rancher holds the charts branch for each line, with a test that reads it.
* The walk through several hops, and the slice it returns in `lines resolve`.
* Checking a held tag's stage against the release team's rule.
* The `chartVersion` scheme in `internal/tagscheme` and the read of a chart's index: the `rancher-charts` stream names it and `tagscheme.ForStream` answers that it is not built. The branch heads of a project whose scheme is not built are shown all the same.
* A line's release picked by its `floor`, which waits for the `chartVersion` scheme.
* Pull request fields on a block of `branches`, and one pull request for each shared branch: a shared branch is reported as of the first line listed for it.
* The tracking pull request on `automation-core`, as a command and as a step of a `ship` into charts ([O16](../design/CONFIG_UNITS.md#o16-how-is-a-release-tracked-on-automation-core)).

## Decided

* A project need not state `managedBy`: it is reported as unspecified, and no team owns it. A team is named by its id, a lowercase slug that `Teams` maps to a GitHub team and nothing else does, and `shared` is the one name that is not a team.
* **No calendar state.** The release cycle (code freeze, RCs, sign-off, release day) is date-based and partly internal, so `gero` does not model it. A chain view reports alignment from tags and files: which tag a branch holds, its line and stage, and whether it is the newest of that line and stage. The stage of a held tag is a fact, never a warning or a failure.
* **The release team's stage rule is readable, and could be ours.** Their tooling makes a `dev` tag when only the charts dev commit in `lock.yaml` moved, and a prod tag whenever the charts prod commit moved. That is a comparison of `lock.yaml` at two commits, which a read at a ref can do: first to check a held tag's stage against it, later, if the release team adopts `gero` for Assets, to make it part of a `ship` decision.
* **Lines are listed.** A project that finds its lines in its tags lists them in its stream, without a series, and is judged on those lines: `lines resolve` shows no gap for one it does not list. A per-line project's missing line is still a gap.
* **No `yamlRead`.** The read half of a holding reads what a hop holds, and ownership keeps it read-only.
* **The branch of an Assets line is Rancher's.** The walk goes from a line to the hub's branch for it, reads `build.yaml` there, and parses the Assets tag, whose line must match. Nothing maps lines between the two projects.

## Open questions

None yet.
