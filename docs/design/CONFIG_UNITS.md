# Config Units

**Status:** decisions, built in `graph.gero/v1alpha3` and `mechanics.gero/v1alpha3`. Why the config is split into small kinds, and the choices behind them. [CONFIG_SCHEMA](CONFIG_SCHEMA.md) is the field reference, [CHAIN_MODEL](CHAIN_MODEL.md) is the graph built from the kinds, and the [fixture](fixture/README.md) writes more projects in this shape. Breaking changes are acceptable while a group's version is alpha.

## What the tooling works from

* **Declared:** the config says which repo holds which release of what, where, and how to read it
* **Observed:** the state of the repos on GitHub at a ref, and public facts such as lifecycle dates
* **Out of scope:** internal release dates ([CONSTRAINTS](CONSTRAINTS.md))

Every question the tools answer compares declared with observed: readiness, line consistency, status, `lines resolve`, shipping.

## One lookup, four steps

To say what a repo holds, and whether that is stable, the tool does four things.

1. **Locate:** open a file at a ref and find a place in it (a Holding's `at`)
2. **Parse:** turn the text found there into a version, a commit or a branch name (a Holding's `holds.form`)
3. **Interpret:** know which artifact, and so which stream, it is from, and so which scheme classifies it (a Holding's `refs`)
4. **Classify:** stable or prerelease, which line, newer or older (the Stream's scheme)

Writing is the same path in reverse: render the form from a release and put it at the location.

## Decided

* A Project is too large a unit; it is split into smaller kinds that can still share one file
* Every document has a `name`, unique within its kind; a name identifies it in logs and errors and can be used to pick it
* References are explicit names; nothing depends on which file a document is in or its place in the file
* A top-level `refs` key holds every reference to another document, and only names (a name or a list of names); anything that qualifies a reference goes in `spec` or becomes its own kind
* What a release produces is its own kind, `Artifact`, a separate document with `spec.kind` of `image`, `file` or `gomod`
* A `gomod` Artifact is a Go module. Its `name` is the module path, and a release exists when its tag is on the repo and the version is on the public Go module proxy. The proxy is not configurable; a later field can name another. The kind is named for the module type, not `module`, so another language's modules are a new kind
* A Holding with `format: gomod` writes the `require` line for a module path; what else a Go bump needs (`go mod tidy`) is an Edit with the named strategy `goBump`
* A tag may carry a path prefix (`helmtools/v0.1.2`, as Go requires for a module in a subdirectory). `<% tag %>` is the tag as published; `<% prefix %>`, `<% bareTag %>` and `<% version %>` split it ([CONFIG_SCHEMA](CONFIG_SCHEMA.md#templates-formats-and-paths))
* A module's major version (`/v3`) is part of its path and not of its tag, so each major is its own Stream (`tagPattern: "v3.*"`) and its own `gomod` Artifact. Moving a consumer to the next major is a new path, so a new Holding, not a bump
* A line of a consumer stays on one minor of a library and takes only its patches, so each minor is its own Stream (`tagPattern: "v3.8.*"`, `universal`) and its own Artifact, even when the module path is the same. The same goes for k3s, which PromFed holds as the newest patch of the minor each end of its test range is on: a Stream and a file Artifact for each minor, a Holding for each minor and end with `lines`, and `repo sync` moves the patch ([REPO_SYNC](../specs/REPO_SYNC.md)). Which line holds which minor is a fact about the consumer (BRO and Rancher hold different minors for one line), so it is written on the consumer's Holdings with `lines`, not on the Stream. `gero ship` reads the line from the consumer's Holding, follows it to its Artifact and Stream, and checks it against the `finalDestination`'s Holding and file ([PUSH_TO_REPO](../specs/PUSH_TO_REPO.md#choosing-the-route-when-a-consumer-takes-several-streams)). Writing the same line to minor map on every consumer is a repetition. Whether a Holding could say it follows the destination's lines instead is an open question, and not needed until the repetition hurts. The library's own Kubernetes ranges are not in the config
* **The toolchain a step runs with is a fact of the target, so it is `env` on the Edit.** Branches pin different Go versions (BRO's older lines are on 1.26, and an engineer's own Go may be newer), and a step that runs on the wrong one can fail silently and commit incomplete generated files. The Edit writes the environment it needs as templates over a closed set of variables read from the target (`env: {GOTOOLCHAIN: "<% goToolchain %>"}`), and every step and strategy of the Edit gets it, a `go generate`, a script that runs `go`, and goBump's `go mod tidy` alike. It is not on the Project, which would fix it for every Edit, and not in the strategy, which only goBump has. Another tool is another variable in the same set ([CONFIG_SCHEMA](CONFIG_SCHEMA.md#edit))
* **A Holding's locations agree.** The locations of one Holding should hold the same version for a line; a difference is a warning (a repo's nested modules out of step). `replace` directives in a `go.mod` are not modelled
* **Line consistency is derived from the layout.** A Project with `branches.layout: perLine` is compared with the `finalDestination` (Rancher): for a module or image both hold, the stream it holds for a line should be the stream Rancher holds for that line, and a difference is a warning. A holder with `layout: single` has no lines of its own and is not compared. It needs no field: it follows from the layouts and the Holdings
* **Commits are the engine's.** Shipping commits once for the Edit's action and after each step that changed something, and skips a commit when nothing changed. Config says what a commit is called (`commitTitle`) and that a step joins the next commit (`joinNext`), and nothing else about where a commit falls ([O4](#o4-what-is-the-shape-of-an-edit))
* The second stage is `stable`; a scheme supplies a project's default stages, and a project writes `stages:` only to override
* A Holding is one document with two blocks: `at` is where to look, and `holds` is what it holds of a producer and how the text is written. Every location has exactly one such tie. Split the kind if a case needs one location tied to two producers. The reverse, one producer held at several locations, is a list: `at` is a location or a list of locations, each with its own `file`, `key`, `format` and optional `lines`, all tied to the same artifact and `holds`
* The `form` is a template, and a key is rendered from its template first, then read as a path in the file's own style: for `yaml` that is the path syntax `yq` uses (`.global.kubectl.tag`, `.chart-versions."2.16"`, `.additionalCharts[0].url`). A key in a YAML flow mapping needs quoting when it contains `[`
* The schema lists only the formats a project needs now and documents the others, so adding one is a new row, not a new idea. Every format must let a tool read the text at a key and replace it, leaving the rest of the file unchanged, comments included
* Templates take modifiers (`<% line|trimprefix:v %>`, `<% stage|replace:stable=prod %>`) from a small closed set, so a respelled value needs no map of its own

## The kinds

| Kind | Does | `refs` |
|---|---|---|
| `Project` | the repo as a place, and its branch layout | none |
| `Stream` | what a project releases: the versions and the lines | `project` |
| `Artifact` | one thing each release of a stream produces | `stream` |
| `Holding` | a named rule: where a piece of information lives in a repo, and what it holds | `project` (whose repo), and `artifact` (a release), `from` (a project whose commit or branch it holds) or `stream` (the series it holds for the line) |
| `Edit` | extra steps when shipping, beyond writing the form | `holding` |
| `RancherLines` | public line facts | none |

The fields of each are in [CONFIG_SCHEMA](CONFIG_SCHEMA.md).

* A project can have several streams (charts: one for each package), and a stream has one artifact for each thing a release produces (BRO: an image and two chart packages; shell: an image)
* An image artifact is checked in the registries its release kind goes to, a file artifact on the GitHub release, and a `gomod` artifact on the repo's tag and the Go module proxy; a published release missing a declared artifact is drift
* Holdings are declared by the consumer, which knows its own files; "who consumes X" is derived
* A holding can name an artifact or project with no configured project, so a component we do not trace can still be located and classified
* Read-only first: readiness, consistency, status and resolve need only Streams, Artifacts and Holdings
* A third-party repo is a Project with `repo.external: true`, with no kind of its own

## Provisional choices

None of these is forced by the shell and SCC to Rancher baseline, which the shape expresses field for field. A choice marked **Lean** keeps its lean until a case needs more; one marked **Decided** was settled by the case named in it.

### O4. What is the shape of an Edit?

* **Superseded in part (built):** the `load` and `compute` steps and the `subject` are gone: a landing works out a chart's names on the read side ([CONFIG_SCHEMA](CONFIG_SCHEMA.md#holding)), and a sequence several Edits share is a composite `Step` an Edit runs with `uses: {name, with}` ([CONFIG_SCHEMA](CONFIG_SCHEMA.md#step)). The three parts, the action, the commits and `env` stand as decided here ([GRAPH_AND_MECHANICS](GRAPH_AND_MECHANICS.md)).
* **Context:** writing a holding is automatic when gero ships: render the form, put it at the location. What is left for an Edit is a rule or a step. Recreating a team's tooling (BRO's push to charts) needs more than one write followed by steps: values worked out before anything is written, a step that must run before the write because it needs what was there, and a write whose value the release alone does not give.
* **Evidence:** charts' bump lists the new version in `release.yaml`, which no Holding holds, with a rule in code (`chartsReleaseEntry`). Rancher's regeneration after any change to `build.yaml` is a step that belongs to the consumer's file, not to one holding (O11). BRO's push to charts reads the base version and the release the package holds, works out the new base from them, removes the previous RC, writes the package file and the chart's patch, regenerates the chart, and lists the new version in `release.yaml`, in that order.
* **Option A, steps only.** **Option B, steps and a named strategy** for a rule that needs code. **Option C, no Edit kind:** steps and strategy on the holding. **Option D, one ordered list** in which writes, steps and strategies are all steps, so an Edit can do anything in any order.
* **Decided B, with the order of its three parts written out.** An Edit is one change on one target: one branch, its commits and one pull request. It has three parts, run in this order and nothing outside them:
  1. **`preEdit`:** steps, in the order written. A step is `run` (a program), `load` (put the value a Holding holds now into the Edit's context under a name), `compute` (a named rule that works out a value for an `ownVersion` Holding from values of the context, O17) or `strategy` (a rule in code, at that point).
  2. **The action:** the write of the Edit's Holdings, and nothing else, as one commit. Each Holding writes itself: a release Holding the release through its `form`, and an `ownVersion` Holding the result of its `compute` step. A strategy, `action: {name, with}`, adds to that write when it needs more than a form put at a location, given what the Holdings wrote (`goBump` tidies each `go.mod` they wrote). The action's `commitTitle` titles its commit.
  3. **`postEdit`:** `run` and `strategy` steps, in the order written.
* **The action writes the Holdings only.** A file the Edit changes that no Holding holds is changed by a step, in `preEdit` or `postEdit`, where its place in the order is written. A strategy in the action that also wrote such a file would put that file's change into the write's commit, at the write's place, whatever order the team's process has.
* **A Holding reads and writes; an Edit says what a write takes.** A Holding alone knows its file, key, format and form, so it is read and written with nothing else (`Check` never writes, `Apply` changes only its value). An Edit adds what a write needs beyond that: the steps around it, the action's strategy and its commit's title. A `ship` writes every release Holding of its route, an Edit following it or not; a `repo sync` writes only a Holding an Edit follows ([REPO_SYNC](../specs/REPO_SYNC.md)), and reports the others.
* **Open: an action's strategy in place of the Holdings' own write.** The strategy adds to the write and cannot stop a Holding writing itself. A strategy that must write a Holding's place its own way, or leave it, may need to; it is decided when a strategy needs it.
* **Open: an action of several commits.** The action is one commit. A strategy whose write is better reviewed as more than one commit may need to make several; it is decided when a strategy needs it.
* **A value that is no Holding is set by a step.** Some files are kept in step with a release only so a tool still works, such as the app version in charts' patch of a chart, which `make patch` needs to apply: nothing depends on it, so it is no Holding, which `repo status` would report and `repo sync` would bring in line by itself. The strategy `setValue` sets one value in a file at a step, through the formats a Holding uses (`with: {file, format, key, value}`, each a template over the context), so it is written where it belongs in the order and is its own commit.
* **Why not D:** an Edit stays one simple shape whose order is the same for every Edit, and composing several changes, with an order or a gate between them, is the Procedure's (O18), not a longer Edit's.
* **Values are named, and flow forward only.** The release's variables are always in the context. Any other name is produced by a `load` or `compute` step's `as`, and is used by a later step, a strategy's `with`, a step's `run` arguments, a `commitTitle` or the pull request title. An `env` value does not use them yet: it is worked out once, before the first step. A name that no earlier step produced is an error when the config loads, so a step in the wrong order is caught there and not in a run.
* **What a commit is called: `commitTitle`.** Each commit of an Edit has a title `gero` makes, and an optional `commitTitle` template replaces it, keeping the body `gero` makes: on a `run` step or in a step's `strategy` for that step's commit, and in the Edit's `action` for the commit of its Holdings' write. Each title is written on the part whose commit it names, and nowhere else. The name says it is the title only, as `pullRequests.title` is a pull request's. A template is rendered over the Edit's context, and the plan renders it as a run does. A `preEdit` or `postEdit` step may instead say `joinNext`: it makes no commit, and what it changed goes into the next commit made, so `make prepare`, `make patch` and `make clean` can be one commit. The last step of `postEdit` has no next commit, so it does not join, and a `preEdit` step does not join the action's commit, which holds the Holdings' write only.
* **What the change is called: `subject`.** An Edit may say what its change is called in the consumer, `subject: rancher-backup`, and `<% subject %>` is in its context from the first step: that value, or the producer's config name (`<% source %>`) when the Edit gives none. So a name the consumer uses for what it takes in is written once, and the title, the steps (`PACKAGE=<% subject %>`) and a strategy's values (`charts: ["<% subject %>", "<% subject %>-crd"]`) use it. The Edits of one change that give a `subject` give the same one.
* **An action's strategy is also a step's.** Any strategy an action may take can run as a step, at the step's place. Not every step strategy can be an action's: one that writes a file no Holding holds (`setValue`, `chartsReleaseEntry`) is a step only, as the action writes the Holdings only.
* **`with` belongs to its strategy.** A strategy is written `{name, with}`, as the Edit's `action` and in a step alike, so a strategy's values are never apart from it. The Edit's key is `action`, the name of its part, since `strategy` is also the key of a step. `env` stays on the Edit: it is the environment of every step and strategy of it.
* **Commits are the engine's:** one for the action, and one after each step that changed something and does not join the next.
* **Second case: `goBump`.** A Go module consumer needs more than the written line: `go mod tidy` follows the `require` change. It is an Edit with `action: {name: goBump}`, over a Holding with `format: gomod`, and takes no values of its own. Its write is the `require` change and the tidy, so they are one commit, the action's ([`examples/gomod.yaml`](fixture/examples/gomod.yaml)). It is given the clone's directory, the step runner (so a program runs as a step's does, by name from an allow-list) and what its edit's holdings wrote, runs `go mod tidy` once in the directory of each `go.mod` written, and reports a change only for a module whose `go.mod` or `go.sum` tidy changed. A `goBump` Edit needs a holding with a `gomod` location.
* **Third case: the charts bump.** BRO into a charts v1 branch is one Edit: two `load`s (the base version and the release the package holds), a `compute` of the new base for the base version's Holding, a `chartsRemovePreviousRC` strategy step; the action, with no strategy, writes the two chart URLs and the base in the package file; and `postEdit` sets the app version in the chart's patch with a `setValue` step, refreshes the patches and regenerates the chart with charts' `make` targets, and lists the new version in `release.yaml` with a `chartsReleaseEntry` strategy step ([CHAIN_TRACING](../specs/CHAIN_TRACING.md#the-charts-bump)). Its commits are the team's script's, in its order: the previous RC removed, the package file, the patches, the chart's assets, `release.yaml`. The rule of the new base and the two charts strategies are code for now; each is a candidate for a named mechanism of config once another repo needs the same.

### O5. Do lines and series live in the Stream or in their own kind?

* **Context:** a project's branch for each line, and a stream's version series for each line.
* **Evidence:** they are different things. A repo has one branch layout for every line, while a repo can have many streams, each with its own series (about twenty charts, each `111.x` for v2.16).
* **Option A, both in the Stream.** Repeats the branch layout for every stream of a repo. **Option B, branches on the Project and series on the Stream.** **Option C, a `LineMap` kind.**
* **Lean B.** It removes the repetition for charts, and a branch is a fact about a repo.

### O6. How do `owned`, observed edges and sending fit?

* **Context:** a repo is owned when its `managedBy` is the active team, gero ships from an owned one, and an edge from a producer the team does not own is only observed. With holdings declared by the consumer, "who ships" is not where the edge is written. A producer may also send by itself (shell every release, SCC a stable and an RC on request).
* **Option A, derive it:** gero can ship a holding when the artifact's project is owned by the active team and an Edit has what it needs. **Option B, `mode: observe | ship` on the holding.** **Option C, a producer-side `Delivery` kind** for what a stream sends by itself.
* **Lean A now, C if a status view needs the expectation.**

### O7. Where do the policies live?

* **Context:** RC-first with a CVE override, registries by release kind, PR conventions; ORBS projects share most of them.
* **Option A, where they are** (`requiresPrerelease` on the Stream, PR conventions on the Project, registries in code). **Option B, a `Policy` kind** referenced by `refs`. **Option C, a default Policy with an override.**
* **Lean A now,** B when repeating a rule hurts.

### O8. What are the kinds called?

* **For `Stream`:** `Release`, `ReleaseStream`. **For `Artifact`:** `Output`, `Product`, `Asset` (clashes with a GitHub release asset, which is only one kind). **For `Holding`:** `Location`, `Locator`, `Pin` (fits a commit more than a tag).
* **Lean `Stream`, `Artifact`, `Holding`.**

### O9. What does an Artifact check?

* **Context:** an image is checked in registries, as `gero repo images exist` does; a file is checked on the GitHub release by name. A release should carry attestation, and a publish should end with every declared artifact present.
* **Option A, exists only.** **Option B, exists and is attested,** with an `attested` field. **Option C, a required flag,** so an optional artifact (a debug binary) does not fail a release.
* **Lean A now,** with C when an optional artifact appears and B when the tooling can read attestations.

### O10. How does a Holding name what it holds?

* **Context:** a release is held as an artifact (an image tag, a chart URL). A commit or a branch is of a repo, not of an artifact.
* **Evidence:** Assets holds a charts commit, and older Rancher holds a charts branch name; both name a project, not an artifact.
* **Option A, `refs.artifact` for a release and `refs.from` (a project) for a commit or a branch.** **Option B, always a stream,** with a qualifier. **Option C, commits and branches also become artifacts.**
* **Lean A.**
* **Added: `refs.stream` for a series.** `prometheus-federator` holds kuberlr as a major only (`v9`), per line, and its own tooling picks the newest release of it, so the file names no release and no artifact (an image Artifact of a perLine stream is many releases). It is the series the stream has for the line, in another spelling. `holds.kind: series` refs the stream, and its `form` is written over `<% series %>`, `<% major %>` and `<% minor %>` (`v<% major %>`). The other kinds stay as strict as they were: this one is exact about a series, and says nothing of which release the tool will pick. A read value that is not the stream's series for the line is the `series-differs` warning, with a suggested pull request when the Holding has an Edit.

### O11. Where do the consumer's steps attach?

* **Context:** after any change to `build.yaml`, Rancher runs a regeneration step, whichever holding changed it.
* **Option A, an Edit that refs every holding it follows.** Repeats the list when a file gains a holding. **Option B, an Edit that refs the project and names files.** One place for a file. **Option C, steps in the holding's `at` block,** repeated for each holding of one file.
* **Lean A.** B adds a concept (named files) the baseline does not need; A works and can change when the repetition hurts.

### O12. How do two packages say their versions go together?

* **Context:** lasso `v0.2.*` goes with any wrangler `v3.*.*`. That is a fact about two producers' releases and matters to every project holding both (BRO, Rancher), not to how one flows into the other. No kind says it: a Holding is a consumer's file, a Stream is one producer's releases, and a Policy is a project's practice.
* **Option A, nothing yet:** every pair held is inside the one range that exists, so a check would never fail. **Option B, a `Pairing` kind** that refs two or more `gomod` Artifacts and selects the releases of each that go together (`series`); a project holding both must hold a declared pair, and a failure is a warning. **Option C, derive it** from each module's own `go.mod`, which already holds the hard minimums.
* **Lean, before the case arrived: A now, B** when a case needed it: lasso `v0.3` or higher, or wrangler `v4` or higher. Until one exists the shape is a guess, and the cross-version matrix is what such a case would show. Go's own resolution keeps enforcing minimums meanwhile.
* **Decided: C, written as a pin on the Artifact.** The case arrived with shipping wrangler into BRO and Rancher: the lasso that goes with a wrangler release is the version in that release's own `go.mod`. It is a fact about two producers, so it is written once beside wrangler's config and not in each consumer, and it needs no new kind. `Pairing` stays the option for a pair that is not read from a `go.mod`.
  * **The pin.** An Artifact names another in `refs.pins` (a name or a list), and may set `spec.pins.file`, the file of the pinning release that is read (`go.mod`, by default). Both are `gomod` Artifacts. The key read is the pinned Artifact's own `name`, its module path.

    ```yaml
    kind: Artifact
    name: wrangler-v3-7-module
    refs: {stream: wrangler-v3-7, pins: lasso-v0-2-module}
    spec: {kind: gomod, name: github.com/rancher/wrangler/v3}
    ```
  * **Virtual holdings.** For each Holding of the pinning Artifact in a consumer, and each Artifact it pins, the consumer has a **virtual** Holding of the pinned one, with the files (`at`) and lines of the Holding it comes from, the pinned Artifact's module path as the key, `<% bareTag %>` as the form and `accept: all`. The consumer writes nothing about the pinned module, and `bro-holds-lasso` and `rancher-holds-lasso` are not needed where a wrangler Holding covers the lines. A virtual Holding has no document: it is a result of the pin and the Holding, whether kept in memory or worked out when asked. A file of the Holding that does not require the pinned module is skipped when it is read, and is not an error. A virtual Holding follows the Edits of the Holding it comes from, so one `goBump` Edit covers wrangler and lasso.
  * **The pin owns what it covers.** An explicit Holding of the pinned Artifact that overlaps a virtual one (the same holder, file and key, on overlapping lines) is an error, naming both. An explicit Holding is for the lines and files no pin covers, such as BRO's `v2.12`, which has no wrangler stream. Two pins that overlap are the same error.
  * **A pin is a floor.** A `require` line is a minimum. The pinned module is raised when the consumer holds an older version than the pinning release requires, and kept when it holds a newer one, with a warning that it is newer than what the pin resolves. It is never a downgrade, and never a blocker.
  * **What a run does.** Shipping the pinning Artifact reads `go.mod` of its tag from the host, takes the version the pinned module has there, which must be a release of the pinned Artifact's stream and exist ([PUSH_TO_REPO](../specs/PUSH_TO_REPO.md#shipping-a-release-with-the-releases-it-pins)), and writes the pinned module in the same run and the same pull request, before `go mod tidy`.

### O13. How is a warning acknowledged?

* **Context:** a deliberate difference between a project and Rancher, such as one line on another minor of a library, raises a warning on real data from the first run, so it needs a way to be said. A finding has a severity and the path of the document it names, and a stable id for its rule.
* **Option A, none:** warnings stay and are counted by `gero doctor`. **Option B, an acknowledgement on the document the finding names:** `acknowledge: [{rule, reason}]`, with the reason required, and an acknowledgement that no longer matches a finding is itself a warning. **Option C, a separate `Acknowledgement` kind,** in one place. **Option D, a user file:** rejected, as it would differ by machine.
* **Decided B, in the envelope** ([CONFIG_SCHEMA](CONFIG_SCHEMA.md#acknowledging-a-warning)): `rule` and `reason` required, `lines` optional, no date. Silent by default and shown with its reason under `-v`. Errors have no id.
* **Why not C:** warnings are raised from central config and the bundle, which do not read a repo's `gero.yaml`, so an acknowledgement kept there would be invisible to them; and a `refs` to a document that later moved into a repo would dangle, where an envelope field moves with its document. A separate kind can be added later beside B, for a document someone else owns.

### O14. How does a repo's branch layout change for some lines only?

* **Context:** a repo may work one way for some Rancher lines and another way for others, and splitting it into two Projects would break the one identity a repo has (`repo.name` is unique, and ownership and pull requests are the repo's). rancher/charts is the case: up to v2.15 each line has its own pair of branches, `dev-v2.X` and `release-v2.X`; from v2.16 every line shares `staging` (dev) and `production` (stable), and a chart's major says which lines a version serves. The v2.16 pair of the old shape exists and mirrors the shared branches; nothing is made there.
* **Evidence:** every other kind already varies by line: a Holding, an Artifact and an Edit take a range of lines, and a Stream takes its own `lines`. The Project is the one kind whose `branches` is a single layout and a single list of stages for all its lines.
* **Option A, one Project for each way of working:** rejected: two documents for one repo. **Option B, per-line fields on each branch line:** `stages` repeats on every line and has no home for what the lines share. **Option C, `branches` as a list of blocks, each covering its own lines.** **Option D, one block whose lines may name the same branches:** the smallest change, but it does not say that the way of working changed, and it fits only while the stages are the same for every line.
* **Decided C** ([CONFIG_SCHEMA](CONFIG_SCHEMA.md#project)). `branches` is one block, as before, or a list of blocks. A block holds `layout`, `stages`, `lines`, an optional `id`, and the pull request fields that follow a line (`title`, `labels`, `botLabels`), which override the Project's. A repo-wide choice stays on the Project beside `repo`: `pullRequests.pushTo` and `pullRequests.branchPrefix`, since a user's override of `pushTo` is for the repo and not for a line.
* **`layout: stageBranches`:** each stage is one branch that every line of the block shares. The block gives `branch` once, a map of stage to branch, and its `lines` are line ids. Which release a line takes on a shared branch is said by the Stream (the floor, below), not by the block: the block says where the releases are, and the Stream which of them a line takes.
* **Coverage:** a line is in exactly one block, and at most one line of the Project resolves to the default branch, across all blocks. A block's coverage is its `lines` list, with no `since` or `until` of its own.
* **One pull request for each branch:** lines that share a branch and take the same release get one pull request on it, not one for each line.
* **`id`:** optional, to name a block in output (`charts-v1`) and in an acknowledgement. Nothing depends on it.
* **What it reaches:** the Project, and two places that read the stages of the layout and so need the line: a `chartVersion` stream takes its stages from the blocks of its lines, and a stream whose lines fall in blocks with different stages lists its own; a Holding's `stage` is checked against the stages of the blocks its `lines` fall in.

### O14 addendum: a chart's major is a floor

* **Superseded (built): Option B.** A `chartVersion` stream's lines give a `floor` in place of a `series`, as a floor relates one release to several lines, which a series does not ([CONFIG_SCHEMA](CONFIG_SCHEMA.md#stream)). The reading and shipping rules below stand.
* **Context:** a chart's major is the lowest Rancher line it serves, the floor of the Rancher range it states, and it stays while the minimum of that range does not move. A line has a floor major: v2.12 has 107, v2.16 111, v2.17 112.
* **Option A, `series` stays, and the `chartVersion` scheme reads it as a floor.** **Option B, a field of its own** (a floor major for each line) for `chartVersion` in place of `series`.
* **Decided A.** The grammar of a series was already the scheme's, so no field is added and only the meaning of `chartVersion`'s series is stated: a line takes its newest release whose major is the highest at or below the major of its series. A series is still written for every line, from what charts assigns; no Rancher rule (such as a major of 95 plus the minor) is in code.
* **Reading is the floor.** A release that serves several lines is one release, shown for each line it serves. A line that has no release at or below its floor has none, and is reported, not guessed. The Rancher range a chart states derives its floor: the range's minimum is the major, through charts' encoding of a Rancher minor, and charts' tooling enforces it.
* **Shipping is the line of the major.** A release goes to the line its major names, and not to every line above it. When that line has ended, it goes to the oldest maintained line above it and keeps its major. Forward-porting a chart with no upper limit into newer lines is the chart's team's act, and `gero` does not do it.
* **The rule held against the two real cases:**
  * *v2.11 and v2.12 (rdp, out of our set of lines):* v2.11 floors at 106 and the chart is on 106. For v2.12, floor 107, the chart has no 107, so the highest at or below it is 106: the same release serves both lines with no special case. Had the chart moved to 107, v2.12 would take 107 and v2.11 would stay on 106.
  * *v2.17 arriving while v2.16 is still maintained:* a chart on 111 serves v2.16 and v2.17 alike (floor 111 and floor 112 both reach 111). When a breaking change needs v2.17 to move, the chart publishes 112: v2.17, floor 112, takes it, and v2.16, floor 111, stays on 111 and keeps getting 111 patches, since 112 is above its floor and never taken.

### O15. Where does a stream with no tags read its releases?

* **Superseded in part (built):** a chart is an Artifact of kind `helmChart`, named by its chart, not a `file` ([CONFIG_SCHEMA](CONFIG_SCHEMA.md#artifact)). The `chart` field of a `chartVersion` Stream is not built yet.
* **Context:** a chart in `rancher/charts` has no tag: a release of it is a version in a list that charts publishes, and what Rancher holds of a system chart is one of those versions. Every other scheme reads git tags.
* **Evidence:** the index on each branch lists a chart's versions with the project's own version (`appVersion`) beside each, and the Rancher range each serves. It is large and read through the raw file host, as the other file reads are. The repo's `release.yaml` on a branch lists only the versions added in the current cycle, which is what a batch of release tracking reads; the index is what Rancher reads.
* **Option A, a `chart` field on the Stream** (the entry name; the index of the stage's branch is implied by the scheme). **Option B, a general `source` on every Stream** (file, key, format), for any list in a file. **Option C, an Artifact of kind `chart`,** with the name there.
* **Decided A.** It is the smallest field that says what the scheme needs. B waits for a second case, such as a list other than a chart index. The Artifact stays a `file`, as the project's own release has, so a Holding of a chart's version is a release holding of an Artifact of the chart's stream like any other.
* **`release.yaml` is not needed** when a release is tracked as it ships (O16): the run that adds the chart version knows it. Only a catch-up of releases already made would read it.
* **What it reaches:** the Stream, its rule (`chart` is required for `chartVersion` and refused for the others), the JSON schema, and the place that lists a stream's releases (the tags of the host today), which becomes a choice by scheme.

### O16. How is a release tracked on `automation-core`?

* **Context:** a charts release is two pull requests. One adds the chart version on the line's dev branch; the other tracks it on `automation-core`, a branch of the same repo that has one file for each line's Rancher patch being prepared (`release/<patch>.yaml`). In it, each chart has the version to ship in that patch and four flags, set by their owners as QA, un-RC and release happen. The ORBS team's `charts:prepareRelease` does the tracking in a batch, after the fact; `gero` does it for each release, as it ships. Charts v1 and charts v2 track the same way.
* **Decided: the tracking pull request is a unit of its own,** not a part of the bump's Edit. It is first a command of its own, then a step that a `ship` into `rancher-charts` can run, through the tool's own chaining. Its place in the order differs by where `gero` runs: on a workstation it can follow the bump in the same run; in CI with tracking issues it can follow the bump's merge.
* **The value.** What is tracked is the chart version the package bump of the same release makes for the line, with the prerelease of its upstream removed: the version it will have after un-RC.
* **An entry.** For each chart of the release (a chart and its CRD chart each have one), the chart's entry is set to that one version: a version already there keeps its flags and gets `ToRelease` true, a new one starts with every flag false and `ToRelease` true. Other charts are left as they are, and so are the flags that their owners set.
* **Open: what the pull request looks like, and what of it is config.** Its title, whether one pull request covers every line of a release, and which parts vary by repo or chart are explored first, and the config shape follows from them. What the graph already gives is asked first: the charts (the `chart` of each `chartVersion` Stream), the lines and the repo. What is new may then be only the branch, the file of a line's open patch (`release/<% line|trimprefix:v %>.*.yaml`) and the entry's shape, written once for the repo.
* **Set aside:** a Holding on a fixed branch, with a file pattern in `at.file`, written by a strategy. Where the tracking is, is one fact of the repo and not of each Holding, and the value is no release that a Holding's form renders. **Rejected:** a stage of the layout, as tracking is not a stage a release passes through; a Project for the branch, as one repo is one Project.

### O17. How is a version the holder owns held?

* **Superseded (built):** the `ownVersion` Holding and its `compute` step are gone. A Holding's `landing` gives its team's `pattern`, the base is kept where charts' branch block's `intake` says, and the chart version is worked out on the read side from the floor the release's chart states ([CONFIG_SCHEMA](CONFIG_SCHEMA.md#holding)). webhook's and remotedialer-proxy's landings were the second case the entry below waited for.
* **Context:** charts' package file has a `version` of its own, the chart's base, beside the URLs of the project's release. It is not a release of any stream: BRO tags `v11.0.5`, and the package holds `110.0.4`. BRO's tooling treats the value in the file as the source of truth and moves it when the release moves: kept for an RC to an RC or to its stable, else the part of the base that matches the part of the upstream that moved goes up by one.
* **Evidence:** `kind: release` says the value is a release of the artifact's stream, so it is parsed with the stream's scheme and compared with the newest release; the base would read as unknown or wrong. `kind: series` (O10) is the precedent of a Holding of a producer that is not a release.
* **Option A, a new kind whose rule is in the kind** (`follows: likeUpstream`), so any Edit that writes it gets the rule. **Option B, a new kind written only by a `compute` step** that names it. **Option C, the strategy writes the value** and the Holding is only read.
* **Decided B, `holds.kind: ownVersion`** ([CONFIG_SCHEMA](CONFIG_SCHEMA.md#holding)). It refs the artifact it is kept beside, as every Holding is of a producer. It is read as it is and never compared with releases: `gero repo status` shows it beside the release held. It has no `form` and no `accept`, and is written only with the result of the one `compute` step of the Edit that names it. The rule is in the step, where it is seen: `{holding: charts-holds-bro-base, rule: followUpstream, base: "<% oldBase %>", from: "<% oldUpstream %>", as: chartBase}`.
* **Why not A yet:** one repo needs it. When a second does, the rule can move into the kind, and the Edits that use it lose a step and change nothing else.
* **Why not C:** where the value is and how it is worked out would both be hidden in code.

### O18. How do several changes go together?

* **Context:** one release can need more than one change, with an order or a gate between them: Rancher's build file after charts (both opened together, Rancher's CI holding the second until charts has merged), a workflow started in another repo, and the release tracking issues of the central repo. Charts' tracking pull request after the bump is a candidate (O16), and charts v2 may need it; the Procedure depends on neither.
* **Not decided, and not built.** The name is `Procedure`, which does not suggest a GitHub Actions workflow. What is fixed now is its boundary, so nothing built before it gets in its way:
  * an Edit writes only its own target's branch, so a change on another branch is another change;
  * what a Procedure orders is a change: the Edits of one route on one target, run together as one pull request (the engine runs them so, [UPDATE_ENGINE](UPDATE_ENGINE.md#edits)), not an Edit alone;
  * **values pass explicitly,** as a workflow's job outputs do: a change declares its outputs by name, from the names its steps make, and a later change reads them by name. Nothing passes on its own. Inside an Edit the names are already explicit (a step's `as`);
  * a change that reads a value of another can also run alone, later, taking it from what the first change merged.
* **Until it is built,** each change is shipped by its own command.
