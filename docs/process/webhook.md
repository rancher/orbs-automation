# webhook

Rancher Webhook: the admission webhook that validates and mutates Rancher's resources in a cluster. Hands its chart to `rancher/charts`, then its chart version to `rancher/rancher`. Frameworks team responsible.

**Status:** draft. **Written:** 2026-11-19, by Claude, from a read of the repo; not yet reviewed by the frameworks team.

## What a release is

### Artifact

* **What:** the image `rancher/rancher-webhook`, amd64 and arm64
* **Also:** the `rancher-webhook` chart package, the webhook binaries and their checksums, all on the GitHub release
* **Published to:** Docker Hub and Prime staging; the image is signed
* **Head image:** each merge to a release branch or main

### Version

* **Scheme:** semver, `v0.MINOR.PATCH`; the project is pre-1.0 and has no compatibility between minors
* **Tells you:** the minor is the Rancher line: each webhook minor is built for one Rancher minor (v0.12 is v2.16, v0.11 is v2.15, v0.10 is v2.14, v0.9 is v2.13, v0.8 is v2.12)
* **Patch:** each release of a line
* **Mapping recorded in:** a table in the repo's version notes: branch, webhook minor, Rancher minor and chart major

### Stable and prerelease

* **Prerelease:** `-rc.N`; published as a GitHub prerelease
* **Stable:** no suffix
* **Downstream may take:** both; charts and Rancher take every RC and every stable

### Stages

None.

## Lines

* **Shape:** one stream for each line
* **Branch:** `release/v0.N` for each released line; main is the newest line
* **Active lines:** the lines in the version notes
* **New line:** a branch is made from main and a row is added to the version notes; main moves to the next minor
* **Ended line:** no more releases; tags stay

## How a release happens

| # | Step | Starts when | Done by | Needs | Produces |
|---|---|---|---|---|---|
| 1 | Changes land | A change is proposed | Contributors; the team reviews | The proposed change | The change merged to the line's branch |
| 2 | Decide to release | Changes worth releasing are on the branch | Frameworks team | The branch | The decision and the version |
| 3 | Cut the release | The decision | An engineer on the frameworks team | The branch and the version | The tag on the branch's head |
| 4 | Publish | The tag is pushed | Automation | The tag | Tests, image, chart package, binaries, GitHub release |
| 5 | Chart PR | The release is published | A person on the frameworks team starts it; automation opens it *(unconfirmed)* | The previous and new versions | PR in `rancher/charts` on the line's `dev` branch |
| 6 | Merge the chart PR | A chart PR is open | *(unconfirmed)* | The chart PR | The version on the charts `dev` branch |
| 7 | Rancher PR | The chart PR is open; Rancher's CI blocks the merge until the chart version is in the charts index | A person on the frameworks team starts it; automation opens it *(unconfirmed)* | The charts version | PR in `rancher/rancher` on the line's branch |
| 8 | Test the RC | The RC is in Rancher | QA | The RC | Sign-off to un-RC *(unconfirmed)* |
| 9 | Tag the stable | Sign-off | Frameworks team | The line's branch | The stable tag, then steps 4 to 7 again |

* **Gates:** change checks before merge; unit tests pass before anything is published; the cut is refused when the version is not of the branch's minor, is not the next patch after the latest stable, or its tag exists
* **Choices:** when to release; which lines
* **Failure:** *(unconfirmed)*

## What it takes in

None. Ordinary dependencies arrive as changes.

## What it hands on

### To rancher/charts

* **What:** the `rancher-webhook` chart, from each RC and each stable
* **Starts when:** a release is published; started by a person *(unconfirmed)*
* **Done by:** automation opens the PR; who merges *(unconfirmed)*
* **Lines:** each webhook line goes to the `dev` branch of its Rancher line (v0.11 to `dev-v2.15`, v0.10 to `dev-v2.14`, v0.9 to `dev-v2.13`, v0.8 to `dev-v2.12`)
* **Chart version:** assigned in charts as `<major>.0.<webhook patch>`, the pattern of webhook's own chart script; the major is the chart's floor, the lowest Rancher version the chart's range states, see [rancher-charts](rancher-charts.md)
* **Scope of this doc:** v2.15 and older; how the chart moves from v2.16 is a different process and is not described here

### To rancher/rancher

* **What:** the chart version charts assigned to the release, looked up from the charts index
* **Starts when:** the chart PR is open; Rancher's CI blocks the merge until the chart version is in the charts index
* **Done by:** automation opens the PR; who merges *(unconfirmed)*
* **Lines:** the line's branch: v0.11 to `release/v2.15`, v0.10 to `release/v2.14`, v0.9 to `release/v2.13`, v0.8 to `release/v2.12`
* **Recorded in:** the build file of Rancher, on the line's branch

## Differences between lines

* from v2.16: the chart takes a different path into charts; not covered here *(unconfirmed)*
* v2.11: ended

## Who is responsible

* **Owns:** frameworks team
* **Acts:** the team reviews changes, decides, cuts releases and un-RCs; automation tests, publishes and opens PRs
* **QA team:** tests the RC *(unconfirmed)*
* **Release team:** owns promotion of charts from `dev` to the release branch
* **Can step in:** frameworks team

## Rules

* The minor is the Rancher line: the version alone says which line a release is for
* A release's version is of its branch's minor, the next patch after the latest stable, and not yet tagged: refused by the cut otherwise
* A stable requires a prior RC of the same version: what ships is what was tested
* The Rancher change merges after the chart: both PRs can be opened together, and Rancher's CI blocks the second until the version is in the charts index
* Only approved, un-RC'd charts are promoted from `dev`: the release team's rule

## Where it stands

* **Latest release of a line:** highest stable tag with the line's minor; latest prerelease is the highest `-rc.N`, if newer
* **What charts holds:** the chart package's version and release URL on the line's `dev` branch
* **What Rancher holds:** the chart version in its build file on the line's branch
* **Not visible from outside:** QA sign-off; Prime registry state

## Pain and unknowns

* **Hard today:** the line mapping is in the version notes of each repo and read by hand
* **Not known:** who merges the chart and Rancher PRs *(unconfirmed)*
* **Not known:** what QA signs off, and who un-RCs *(unconfirmed)*

## Config notes

* One project, six lines; main is the newest line and has no release branch
* A line's chart major is not always the line: it is the chart's floor, the minimum Rancher version its range states, and stays while that minimum does not move
* Rancher holds a charts version that is neither webhook's tag nor the chart package's version
* The project holds libraries of other teams (wrangler, norman, dynamiclistener) in its Go modules, and pins two Rancher modules to commits
* A stable always follows an RC of the same version

## Evidence

* The repo's version notes, release and branch layout, code owners, tags and releases
* [`rancher-charts.md`](rancher-charts.md), [`rancher.md`](rancher.md)
* [`remotedialer-proxy.md`](remotedialer-proxy.md): the same process in a sister project
