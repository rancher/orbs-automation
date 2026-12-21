# Graph and Mechanics

**Status:** draft, mostly built. The frame the config shapes are designed in: the config is two domains, with config data beside them, and `gero` is a workflow engine tied to a graph of the org's projects.

* **Built:** the groups of [Three kinds of document](#three-kinds-of-document-each-its-own-apiversion), the graph's kinds and the mechanics' (`Edit`, `Step`) in one Go package, `internal/apis/v1alpha3`, until one group moves to a version of its own; the Artifact kind `helmChart` and an Artifact's `parts`, held one part at a time as `artifact/part` or whole by one Holding whose locations each name their part; a chart line's `floor`; a Holding's `landing` and a branch block's `intake`, so a chart's version is worked out on the read side and the Edit has no `load`, `compute` or `subject` and no `ownVersion` Holding is left; one account of the template names; and the composite `Step`, run with `uses: {name, with}`.
* **Not built:** the Procedure and the outputs passed between proposals ([O18](CONFIG_UNITS.md#o18-how-do-several-changes-go-together)), so webhook's path to `build.yaml` below is shipped one proposal at a time; a release routed by its floor, and the clamp to the oldest maintained line; the tracking pull request ([O16](CONFIG_UNITS.md#o16-how-is-a-release-tracked-on-automation-core)); a `chartVersion` Stream's `chart` and the releases read from charts' index ([O15](CONFIG_UNITS.md#o15-where-does-a-stream-with-no-tags-read-its-releases)); and `WorkflowsConfig` in Go, so `config.gero` has no kind yet.
* The entries of [CONFIG_UNITS](CONFIG_UNITS.md) it replaced say so in a **Superseded** line of their own.

## Two domains of config

| Domain | Says | Kinds and parts |
|---|---|---|
| **The graph** | What exists, who holds what, and what a version looks like: the projects, their releases and the metadata that makes the graph rich | Project, Stream, Artifact, Holding, lines, teams, policies, a scheme's grammar |
| **The mechanics** | How a change is made: the steps a proposal runs, the order of proposals, the values passed between them, and the syntax config writes them in | steps, builtin and composite; what remains of the Edit; the Procedure; placeholders and their pipes |

* **The graph never depends on a name the mechanics make while they run.** A value the graph needs, such as a chart version in a pull request title, is worked out on the read side before the plan, not by a step.
* **`gero` is a workflow engine,** tied to the graph and opinionated about its domain. It orders the proposals of a release; builds stay in each repo's own Actions ([VISION](../VISION.md)). Its scope is what a real config needs: no conditionals, matrices or loops until one does.
* **Obvious code over clever code.** A concept is added when a real case needs it, and named for what it is.

## Three kinds of document, each its own `apiVersion`

| Group | Holds | Changes |
|---|---|---|
| `graph.gero/v1alpha3` | The graph's kinds | Least: the graph has held its shape the longest |
| `mechanics.gero/v1alpha3` | The mechanics' kinds: the Edit, composite steps, the Procedure | Most, as the steps and their SDK grow |
| `config.gero/v1alpha3` | Config data that stands apart from the graph: a repo's `WorkflowsConfig`, for rendering its workflows | With the features that read them |

* **Three kinds of document, two domains of logic.** Config data is not a third domain: the code still reads and writes, as below.
* **The graph's documents are config too.** A value that configures something of the graph stays in the graph, beside what it is about; a kind moves to `config.gero` only when it stands apart from the graph, as `WorkflowsConfig` does. Nothing is moved for the sake of the split.
* **Every group starts at `v1alpha3`,** the next version of `gero/v1alpha2`, which the split replaced. Each then moves on its own, so the graph can reach `v1` while the mechanics stay alpha, and the TODO's freeze of field names becomes the graph's.
* **The bundle's group follows the same form,** `bundle.gero`, and keeps its own versions: they say whether the bundled format changed.
* **A reference is a kind and a name,** never a field, so a version of one group does not break a reference from another. The names the graph gives the mechanics' templates (the release's variables, a landing's values, the read side's values) are part of the graph's API: renaming one is a change of the graph's version.
* **Each `gero` release accepts a set of versions of each group.** No document says which version of another group it needs until a real break calls for it.
* **A file may hold documents of every group,** since nothing depends on the file a document is in.

**Steps are this repo's own.** `gero` runs builtin steps and composite steps written in the central config; it does not fetch steps from elsewhere, as GitHub Actions does. A builtin step's inputs and outputs are versioned with the mechanics' group. The SDK of builtin steps grows so that more can be written as composite steps in config, without new Go for each change.

## Two domains in the code

The code splits the same work another way, and both views are true.

* **Read:** the declared graph, built from config only and read-only ([CHAIN_MODEL](CHAIN_MODEL.md)), and what is observed on the host at a ref, worked out by the caller (`internal/wanted`, the engine's read side, [UPDATE_ENGINE](UPDATE_ENGINE.md#what-it-does)). A value that needs the host, such as the release a companion takes ([UPDATE_ENGINE](UPDATE_ENGINE.md#a-release-that-pins-another)) or a chart version, is observed and computed here.
* **Write:** the engine's write side and the conveyor that turns it into a proposal ([PROPOSAL](../specs/PROPOSAL.md)).

The graph config is read by both; the mechanics config only by the write.

## Words

| Word | Means here | Not to be confused with |
|---|---|---|
| **proposal** | A change to one base branch of one repo, made as one pull request ([PROPOSAL](../specs/PROPOSAL.md)) | |
| **step** | A unit a proposal runs: **builtin**, done by `gero`'s own code, or **composite**, a sequence of steps written in config | the composite GitHub Actions of `actions/` ([ACTIONS](../specs/ACTIONS.md)); an Edit's `action`; the tasks `ship` chains ([TASK_COMMANDS](../specs/TASK_COMMANDS.md)) |
| **Procedure** | The proposals of one release, in order, each reading what an earlier one declared as an output ([O18](CONFIG_UNITS.md#o18-how-do-several-changes-go-together)) | |
| **graph**, **mechanics** | The two domains of config, each a group of its own; **config data** is the third group, and no domain | `docs/process/`, the org's release process, which spans both; the code's [LAYERS](LAYERS.md) |

"Workflow" keeps its meaning of a GitHub Actions file that `gero` renders (`WorkflowsConfig`, `gero workflows sync`).

## The GitHub Actions analogy

| GitHub Actions | In `gero` |
|---|---|
| **Action:** an `action.yml` that declares inputs and outputs, done in JavaScript or as a composite | A **step** declares its inputs and outputs. A builtin step is to `gero`'s code what a JavaScript Action is to the Actions toolkit; a composite step is a sequence of steps |
| **Job:** steps on one runner | A **proposal** |
| **Workflow:** jobs, their order, the outputs passed between them | The **Procedure**. It may need to be no more than that |
| **Expressions:** `${{ }}` | Placeholders and pipes, with one account of which names exist, where each comes from and when it can be read ([the names](CONFIG_SCHEMA.md#templates-formats-and-paths)): a name exists from the point its value is known, and every later place reads it |
| **Events** | A release event, which runs `ci:ship`; the commands `ship` and `repo sync` are run by a person |

* **A Holding already says how its value is written:** its `at`, `format` and `form` ([UPDATE_ENGINE](UPDATE_ENGINE.md#a-holding-written)). An Edit says what a write takes beyond that, as [O4](CONFIG_UNITS.md#o4-what-is-the-shape-of-an-edit) has it: the target's environment, the steps around the write, the action and its commits. What leaves it is what is no write's: working out values (`load`, `compute`), which is the read side's, the name of the change (`subject`), which is the landing's, and the order of proposals, which is the Procedure's. An Edit stays tied to the Holdings it refs; a sequence that several Edits share is a composite step each of them uses.

## Generic kinds, the receiving repo's rules

* **An Artifact's kind is a generic concept.** A Helm chart is a kind, refining today's `file`, as a Go module is `gomod`; a "Rancher chart" is not. A Helm chart exposes what any chart has, such as its name and annotations.
* **The receiving repo owns how something lands in it** ([IMPLEMENTATION](../IMPLEMENTATION.md): the consumer owns the mechanics, the producer the wiring). Its rules apply to every artifact of a kind that lands on its branches: how the version it makes is formed, where the files go, and the steps that take it in. Charts v1 and charts v2 differ here, so each has rules of its own. Steps that every chart's landing takes are written once, as a composite step, and each landing's Edit uses it. They are in the central config: a repo's own `gero.yaml` holds only `WorkflowsConfig` ([APP_CONFIG](../specs/APP_CONFIG.md)), and charts runs no `gero`.
* **charts' landing rules** are the chart version's form, the previous RC of the same version removed, the pull request title (line, chart, version and action), and one chart and its dependencies to a pull request ([rancher-charts](../process/rancher-charts.md#rules)).
* **The landing is the Holding:** one artifact landing in one repo, under the receiving repo's rules for its line, with what varies for that one chart.
* **What a repo's own tooling enforces, `gero` does not enforce again.** It computes and writes consistently, and leaves the policing to the repo: charts' tooling enforces a chart's major, Rancher's CI the order of a system chart's two pull requests.

## Two kinds of flow

| Flow | What the holder keeps | Examples |
|---|---|---|
| **Direct** | The producer's release, rendered by the Holding's form | `scc-operator` and `shell` into Rancher's `build.yaml`; wrangler into a `go.mod`; charts' release of webhook into `build.yaml` |
| **Transforming** | A new version the landing makes in the receiving repo | BRO, webhook and remotedialer-proxy into charts |

A direct flow is a landing that transforms nothing. A transforming landing makes the receiving repo a producer: charts makes a release of each chart it holds, and Rancher holds that release, not the project's ([O15](CONFIG_UNITS.md#o15-where-does-a-stream-with-no-tags-read-its-releases)). How a release is handed on, sent, pulled or picked up ([RELEASE_PROCESS](../process/RELEASE_PROCESS.md)), is a second axis to this one.

## Worked example: a chart version in charts

A chart version is `MAJOR.MINOR.PATCH+upUPSTREAM`, such as `111.0.3+up0.12.3`.

| Part | Owner | Where it comes from |
|---|---|---|
| **Major** | charts, for every chart | The chart's floor: the minimum of its `catalog.cattle.io/rancher-version` annotation, through charts' encoding of a Rancher minor as a major (v2.16 is 111). The annotation is in the chart's sources, so it is read from the release's archive or the sources charts fetches, and from the index for a version charts already has |
| **Minor and patch** | the chart's team, on the landing | The pattern of the chart's team. BRO's follows its upstream: kept when the upstream's version less its prerelease is unchanged (an RC to an RC or to its stable), else the part that matches the part of the upstream that moved goes up by one and the parts after it go to 0. webhook's and remotedialer-proxy's are `0.<upstream patch>`. When the major moves, they reset as the pattern says |
| **`+up` and the upstream** | charts, for every chart, v1 and v2 | The producer's release |

* **The major is a floor, not the line.** A chart that supports v2.15 and up keeps 110 on every later line, and serves every line its range allows.
* **A release lands on the line of its floor.** When that line has ended, it lands on the oldest maintained line and keeps its major. Forward-porting it into newer lines' branches is the chart's team's act.
* **The chart version is observed and computed on the read side.** BRO's pattern needs the version the target branch holds now; the major needs the annotation. Both are read before the plan, so a title can use the chart version without a step having made it. The version tracked on `automation-core`, the chart version less its upstream's prerelease ([O16](CONFIG_UNITS.md#o16-how-is-a-release-tracked-on-automation-core)), is computed the same way.

What changed in the BRO prototype: the chart's name is its Artifact's and its CRD chart a part of it, held by one Holding; the base is no `ownVersion` Holding fed to a compute step; and charts' title names the landing's names, which every chart's landing gives. Shipping BRO into charts v1 makes exactly the commits it did ([CHAIN_TRACING](../specs/CHAIN_TRACING.md#the-charts-bump)).

## Worked example: webhook through to `build.yaml`

webhook's team opens both pull requests, as two proposals of one Procedure.

1. **Charts:** webhook's release lands on the charts branch of its line: up to v2.15 the line's `dev` branch (charts v1); from v2.16 `staging` (charts v2). The proposal declares the chart version as its output.
2. **Rancher:** Rancher's Holding of charts' release of webhook is written into `build.yaml` from that output. Run alone, later, the proposal reads the version from the index of the line's dev-stage charts branch: the entry whose `+up` part is webhook's version and whose major serves the line.

* **An order, not a gate.** Both pull requests can be opened in one run: Rancher's CI cannot fetch the chart until charts has merged, and blocks the second until then. A check that the artifact exists before a pull request opens ([IMPLEMENTATION](../IMPLEMENTATION.md)) must not stop the second proposal of the same run.
* **From v2.16 the Assets image must hold the chart version too.** Updating it is a direct flow of its own. Whether it holds the version is a read: the Assets tag Rancher holds, the lock file at that tag, the charts commit it pins, and the index at that commit.
* **Rancher's Edit for `build.yaml` refs the new Holding too,** so the build config is regenerated after webhook's write as after SCC's.

## Repetitions this removed

* **charts' steps after a chart's write** were BRO's Edit's alone. Each team that lands charts has its process, so they are a Step for each: `charts-v1-orbs-update` (the app version in the patch, the patches refreshed, the chart regenerated, `release.yaml` for the chart and its CRD chart) for BRO, and `charts-v1-frameworks-update` (the chart regenerated, `release.yaml`) for webhook and remotedialer-proxy, likely the generic one other teams take too. Rancher's `build.yaml` regeneration is already one Edit over the Holdings of the file, and the Go module bump's `env` and `goBump` action are each Edit's own, what its write takes, so neither is a Step.
* **A chart's name, its CRD chart and its package path** were repeated across three Holdings and the steps of one Edit. The name is the `helmChart`'s, the CRD chart a part of the same Artifact, held by one Holding, and the package path is charts' `intake`, written once for its branches over the package the Holding gives (`landing.package`, the chart's name unless charts files it elsewhere), which its `at.file` names too.
* **The chart version's form** was in the scheme, a strategy's code, charts' title and two commit titles, with the base made by one Edit's steps. It is the landing's `<% chartVersion %>`, `<% chartBase %>+up<% version %>`, worked out once on the read side.
* **The floor of each line** was written as a `series` for each line of charts' Stream, where it read as "this line's releases are this major", true only of a chart whose floor moves with every line. It is a `floor` now, charts' encoding, copied from its `config/version_rules.json`.

## What this reopened

* **[O4](CONFIG_UNITS.md#o4-what-is-the-shape-of-an-edit):** settled and built. The Edit keeps its parts, `env`, commits, `joinNext` and `goBump`; `load`, `compute` and `subject` left it, and a shared sequence is a `Step`.
* **[O14 addendum](CONFIG_UNITS.md#o14-addendum-a-charts-major-is-a-floor):** settled and built. Its reading and shipping rules hold; the floor is a chart's, from its range, and charts' encoding is one table, the lines' `floor`.
* **[O15](CONFIG_UNITS.md#o15-where-does-a-stream-with-no-tags-read-its-releases):** the Artifact of a chart is a `helmChart`, built. Reading a chart stream's releases from charts' index is not built.
* **[O16](CONFIG_UNITS.md#o16-how-is-a-release-tracked-on-automation-core) and [O18](CONFIG_UNITS.md#o18-how-do-several-changes-go-together):** the tracking pull request and webhook's `build.yaml` change are each a second proposal reading the chart version the first made. O18's boundary holds, and its name `Procedure` stays.
* **[O17](CONFIG_UNITS.md#o17-how-is-a-version-the-holder-owns-held):** settled and built: a landing in place of the `ownVersion` Holding.
* **Routing:** a release goes to the branch of the line its tag is in, read through the producer's Stream's `series` ([UPDATE_ENGINE](UPDATE_ENGINE.md#targets)). For a chart it is to be the line of its floor, and not built.

## Open questions

None now. BRO's three Holdings became one landing: its chart and CRD chart are two parts of one Artifact, held by one Holding, and the base is kept at charts' intake. What is not built is in the status above.
