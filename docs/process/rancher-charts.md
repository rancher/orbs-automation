# rancher-charts

The Helm chart repository Rancher's Apps & Marketplace serves, one set of charts for each line. Takes charts in from many projects, hands its branches to rancher-assets and chart versions to `rancher/rancher`. Release team maintains it; each chart is owned by the team that makes it.

**Status:** draft. **Written:** 2026-11-07, by Claude, from a read of the repo and the existing project note; corrected by the ORBS team lead the same day. **Updated:** 2026-12-10, with the branches from v2.16, release tracking on `automation-core` and forward ports, from the ORBS team lead and a read of the repo.

## Charts v1 and charts v2

The repo works one of two ways, by line. The rest of this note says where a step differs.

| | Charts v1 | Charts v2 |
|---|---|---|
| **Lines** | up to v2.15 | from v2.16 |
| **Branches** | a pair for each line: `dev-v2.X` (dev) and `release-v2.X` (stable) | one pair for every line: `staging` (dev) and `production` (stable); `dev-v2.16` and `release-v2.16` only mirror them |
| **Which charts a line has** | what is on its own branches | the versions on the shared branches whose major serves the line |
| **A chart reaches Rancher** | cloned into Rancher's image | in the Assets image, built from the shared branches |
| **Rancher follows** | the line's charts branch | the Assets image tag |
| **The same in both** | chart versions, the major as a floor, RC and un-RC, promotion by the release team, release tracking on `automation-core` | |

## What a release is

### Artifact

* **What:** a version of a Helm chart; the repo is the collection of them
* **Published to:** Rancher's chart repository
* **Tags:** none; a release is a new chart version in the list of versions on a branch

### Version

* **Scheme:** `CHART+upUPSTREAM`, such as `111.0.0+up12.0.0-rc.4`
* **Tells you:** the chart's major is the lowest Rancher version the chart supports, so it usually names the Rancher line (111 is 2.16, 110 is 2.15); a chart whose lower limit did not move keeps its major on the next line; the part after `+up` is the project's own version
* **Minor and patch:** the owning team's choice; charts has no rule for them, only for the major
* **Which Rancher versions a chart serves:** the chart's sources state a Rancher range in the `catalog.cattle.io/rancher-version` annotation, carried into each version in the published index; its minimum is the chart's floor, and the major is derived from it
* **Next version:** a net-new version: a version is never repeated

### Stable and prerelease

* **Prerelease:** the project's version after `+up` has a suffix (`-rc.N`, `-alpha.N`, `-beta.N`)
* **Stable:** no suffix
* **Released:** a stable; an RC is not released
* **Downstream may take:** both; what is on a branch is taken

### Stages

* **dev:** up to v2.15 the line's `dev` branch, from v2.16 `staging`; every chart version lands here, RC or stable
* **stable:** up to v2.15 the line's release branch, from v2.16 `production`; approved, un-RC'd charts only

## Lines

* **Shape, up to v2.15:** two branches for each line, `dev-v2.X` and `release-v2.X`
* **Shape, from v2.16:** two branches shared by every line, `staging` (dev) and `production` (stable); a chart's major says which lines a version serves
* **The v2.16 pair of the old shape:** `dev-v2.16` and `release-v2.16` exist from the early phase of v2.16 and mirror `staging` and `production`; no work is made on them
* **Release branch:** holds only what was promoted
* **Active lines:** the lines Rancher supports
* **New line:** the release team creates both branches; only the release team creates branches here
* **Ended line:** no more changes; branches stay

## How a release happens

| # | Step | Starts when | Done by | Needs | Produces |
|---|---|---|---|---|---|
| 1 | Changes land | A change is proposed | Contributors; the chart's owning team reviews | The proposed change | The change merged to `dev` |
| 2 | Chart version added | A project releases | The project's team | The project's release | A new chart version on `dev`, an RC or a stable |
| 3 | Validate | A PR is opened | Automation | The PR | A build check result |
| 4 | Test the RC | The RC is on `dev` | The QA team of the component | The RC | Sign-off to un-RC |
| 5 | Un-RC | Sign-off | The component's engineering team | The RC | The stable version on `dev` |
| 6 | Promote | The release team's own process | Release team | Approved, un-RC'd charts on `dev` | The charts on the release branch; any RC still on `dev` is removed first |

**Release tracking.** Beside the steps, the `automation-core` branch has one file for each line's Rancher patch being prepared, `release/<patch>.yaml`; ended patches move to `release/history/`. A file lists every chart, each with the version to ship in that patch and four flags: `ToRelease`, `QA`, `UnRC`, `Released`.

| # | Step | Starts when | Done by | Needs | Produces |
|---|---|---|---|---|---|
| T1 | Open the patch files | A monthly release cycle starts | Release team, by a workflow | The patches to prepare | A file for each line's patch, every chart with a placeholder |
| T2 | Track a chart | Step 2, the chart version is added | The chart's team | The chart version, with the prerelease of its upstream removed (the version it will have after un-RC) | A PR on `automation-core`: the chart's entry in the file of each line it ships to, set to that version, `ToRelease` true |
| T3 | Sign off | QA, un-RC and promotion happen | Their owners, people and workflows | The entry | `QA`, `UnRC` and `Released` set |

* **Which file:** the one open file whose name starts with the line's minor (`2.15.` for v2.15)
* **An entry:** a new version replaces the chart's earlier entry and starts with its flags false and `ToRelease` true; a version already there keeps its flags and gets `ToRelease` true
* **A chart and its CRD chart:** each has its own entry, and they move together

* **Gates:** a PR must pass its build check; the release team promotes only approved, un-RC'd charts
* **Choices:** which charts to promote, and when
* **Missed promotion:** a chart still an RC is removed before promotion; its team prepares an out-of-band release with the release team, or resubmits for the next release
* **Automatic bump and merge:** exists in the repo; the ORBS team does not use it

## What it takes in

### From backup-restore-operator

* **What:** `rancher-backup` and `rancher-backup-crd`, every RC and every stable
* **How it arrives:** a PR on the line's dev branch (`staging` from v2.16), and a PR on `automation-core` that tracks it (T2); ORBS engineers review and merge
* **What changes here:** a new chart version; a new RC replaces the previous RC
* **Recorded in:** the list of versions on the branch, and the patch file of each line
* **Lines:** each BRO major goes to its line's dev branch

### From kuberlr-kubectl

No direct hand-off. Each chart's team updates the kuberlr image in the chart files in the repo it owns, so its release already carries the right version when it reaches charts.

### From webhook and remotedialer-proxy

* **What:** the `rancher-webhook` and `remotedialer-proxy` charts, every RC and every stable
* **How it arrives:** a PR on the line's `dev` branch, opened by automation and started by a person *(unconfirmed)*
* **What changes here:** a new chart version of the one chart; its version is assigned here: the major from the chart's floor, the minimum of the Rancher range its sources state, and the minor and patch by the pattern of the team that owns the chart
* **Recorded in:** the list of versions in the index charts publishes on the branch, each with the project's own version beside it; the chart's package file names the project release it packages
* **Lines:** each project line goes to its Rancher line's `dev` branch, for v2.15 and older; from v2.16 to `staging`, as BRO's does
* **Details:** [webhook](webhook.md), [remotedialer-proxy](remotedialer-proxy.md)

### From other projects

* Not traced: fleet, turtles, operators, monitoring and the rest
* Other teams may use the repo's automatic bump and merge; ORBS does not

## What it hands on

### To rancher-assets

* **What:** the head of `staging` and of `production`
* **Starts when:** Assets pulls them on its own cycle
* **Done by:** automation, Assets' side
* **Lines:** v2.16 and up
* **Stages:** `staging` feeds Assets' dev stage, `production` its stable stage

### To rancher/rancher

* **What:** the chart version of each chart that is a system chart for Rancher (webhook, fleet, turtles and others), and the charts branch the line follows
* **Starts when:** the chart's version is made in charts; the Rancher PR can be opened beside the charts PR, and Rancher's CI blocks it until charts has merged and the version is in the index
* **Done by:** the chart's team, who apply the same version in Rancher's build file
* **Lines:** every line
* **Version:** assigned by charts; the team takes it from there
* **From v2.16:** the version must also be in the Assets image the line holds; `defaultAssetsImage` leads, through the Assets lock file, to the charts commit the image was built from, which shows whether it is

## Differences between lines

* from v2.16: the charts are packaged as the Assets image, a separate image an init container copies to the place Rancher pods expect, so it can be swapped; an offline cluster has only the chart versions in the Assets image it uses; an online cluster refreshes from the internet; the Assets image tag can be overridden when installing Rancher, so offline charts update apart from the main Rancher image
* until v2.15: every chart was cloned into Rancher's own image
* branches: up to v2.15 a pair for each line; from v2.16 `staging` and `production` for every line
* `automation-core` tracks every line the same way

## Who is responsible

* **Maintains:** release team; only it creates branches
* **Owns a chart:** the team that makes it (ORBS owns `rancher-backup`)
* **Acts:** project teams and automation add versions; the owning team un-RCs; the release team promotes
* **QA teams:** each tests its own components
* **Can step in:** release team

## Rules

* Never remove a released chart: users may hold it
* An RC may be removed or replaced: it is not released
* A PR changes one chart and its dependencies: one release decision each
* A chart version is net-new: versions never repeat; how far the minor and patch move is the owning team's choice
* A PR title states the line, the chart, the version and the action (bump, remove or un-RC)
* Only approved, un-RC'd charts are promoted: the release team's rule
* The chart's major is the lowest Rancher version the chart supports, the minimum of the Rancher range its sources state; charts' tooling requires that range and enforces the major. It names the line unless the chart's lower limit did not move, then it stays; it steps up when the lower limit moves. It is the only rule on a chart version: the minor and patch follow the pattern of the chart's team
* A system chart's version goes in Rancher's build file only once it is in the index: both PRs can be opened together, and Rancher's CI blocks the second until charts has merged
* An RC left on `dev` at promotion is removed: only un-RC'd charts ship

## Where it stands

* **Latest version of a chart on a line:** highest version in the list on the branch
* **Promoted:** a version on the release branch; on `dev` only means not yet promoted
* **RC or stable:** the suffix after `+up`
* **What a downstream holds:** see the projects' own docs
* **QA sign-off, un-RC and release:** the flags of the chart's entry in the line's patch file on `automation-core`
* **Not visible from outside:** the release team's promotion decision

## Pain and unknowns

* **Hard today:** each project works out the next chart version on its own
* **Hard today:** PR title formats differ between projects
* **Hard today:** an RC that misses promotion is removed, and its team must go out of band or wait

## Config notes

* One project with two stages, each its own branch, on every line
* There are no tags: a release is a chart version in a list
* Many projects feed it, each into one chart; the edge carries which chart
* A system chart goes to charts, then its version to Rancher's build file; the second PR can be opened with the first, and merges only after it
* From v2.16 offline clusters take chart versions from the Assets image in use; an install can override its tag
* The chart's major is a lower bound on the Rancher version, not always the line: a chart may keep its major across lines
* **Forward ports:** a release goes to the line its major names. A chart whose Rancher range has no upper limit is forward-ported by its team into newer lines' branches. When the line of its major has ended, the release keeps its major and goes to the oldest maintained line instead
* A release is two PRs: the chart version on the dev branch, and its entry on `automation-core`
* Charts is unowned and managed by the release team, but each chart has an owning team
* An RC is replaced by the next RC; an RC left at promotion is removed by the release team

## Evidence

* The repo's README, pull request template and code owners
* The `automation-core` branch: its `release/` files and its docs of the release tracking workflows
* `charts:prepareRelease` in `rancher/ob-charts-tool` (an open PR), which fills the ORBS entries of the patch files in a batch
* [`../projects/rancher-charts.md`](../projects/rancher-charts.md)
* [`backup-restore-operator.md`](backup-restore-operator.md), [`webhook.md`](webhook.md), [`remotedialer-proxy.md`](remotedialer-proxy.md), [`rancher-assets.md`](rancher-assets.md), [`kuberlr-kubectl.md`](kuberlr-kubectl.md)
