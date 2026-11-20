# Config Units

**Status:** decisions, built in `gero/v1alpha2`. Why the config is split into small kinds, and the choices behind them. [CONFIG_SCHEMA](CONFIG_SCHEMA.md) is the field reference, [CHAIN_MODEL](CHAIN_MODEL.md) is the graph built from the kinds, and the [fixture](fixture/README.md) writes more projects in this shape. Breaking changes are acceptable while the version is `gero/v1alpha2`.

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
* A tag may carry a path prefix (`helmtools/v0.1.2`, as Go requires for a module in a subdirectory). `{tag}` is the tag as published; `{prefix}`, `{bareTag}` and `{version}` split it ([CONFIG_SCHEMA](CONFIG_SCHEMA.md#templates-formats-and-paths))
* A module's major version (`/v3`) is part of its path and not of its tag, so each major is its own Stream (`tagPattern: "v3.*"`) and its own `gomod` Artifact. Moving a consumer to the next major is a new path, so a new Holding, not a bump
* A line of a consumer stays on one minor of a library and takes only its patches, so each minor is its own Stream (`tagPattern: "v3.8.*"`, `universal`) and its own Artifact, even when the module path is the same. The same goes for k3s, which PromFed holds as the newest patch of the minor each end of its test range is on: a Stream and a file Artifact for each minor, a Holding for each minor and end with `lines`, and `repo sync` moves the patch ([REPO_SYNC](../specs/REPO_SYNC.md)). Which line holds which minor is a fact about the consumer (BRO and Rancher hold different minors for one line), so it is written on the consumer's Holdings with `lines`, not on the Stream. `gero ship` reads the line from the consumer's Holding, follows it to its Artifact and Stream, and checks it against the `finalDestination`'s Holding and file ([PUSH_TO_REPO](../specs/PUSH_TO_REPO.md#choosing-the-route-when-a-consumer-takes-several-streams)). Writing the same line to minor map on every consumer is a repetition. Whether a Holding could say it follows the destination's lines instead is an open question, and not needed until the repetition hurts. The library's own Kubernetes ranges are not in the config
* **The toolchain a step runs with is a fact of the target, so it is `env` on the Edit.** Branches pin different Go versions (BRO's older lines are on 1.26, and an engineer's own Go may be newer), and a step that runs on the wrong one can fail silently and commit incomplete generated files. The Edit writes the environment it needs as templates over a closed set of variables read from the target (`env: {GOTOOLCHAIN: "{goToolchain}"}`), and every step and strategy of the Edit gets it, a `go generate`, a script that runs `go`, and goBump's `go mod tidy` alike. It is not on the Project, which would fix it for every Edit, and not in the strategy, which only goBump has. Another tool is another variable in the same set ([CONFIG_SCHEMA](CONFIG_SCHEMA.md#edit-provisional-shape))
* **A Holding's locations agree.** The locations of one Holding should hold the same version for a line; a difference is a warning (a repo's nested modules out of step). `replace` directives in a `go.mod` are not modelled
* **Line consistency is derived from the layout.** A Project with `branches.layout: perLine` is compared with the `finalDestination` (Rancher): for a module or image both hold, the stream it holds for a line should be the stream Rancher holds for that line, and a difference is a warning. A holder with `layout: single` has no lines of its own and is not compared. It needs no field: it follows from the layouts and the Holdings
* **Commits are the engine's, one for each step.** Shipping commits after the Holding writes and after each Edit step or strategy phase, and skips a commit when a step changed nothing. There is no setting for it; a Holding, Edit or strategy does not decide where a commit falls
* The second stage is `stable`; a scheme supplies a project's default stages, and a project writes `stages:` only to override
* A Holding is one document with two blocks: `at` is where to look, and `holds` is what it holds of a producer and how the text is written. Every location has exactly one such tie. Split the kind if a case needs one location tied to two producers. The reverse, one producer held at several locations, is a list: `at` is a location or a list of locations, each with its own `file`, `key`, `format` and optional `lines`, all tied to the same artifact and `holds`
* The `form` is a template, and a key is rendered from its template first, then read as a path in the file's own style: for `yaml` that is the path syntax `yq` uses (`.global.kubectl.tag`, `.chart-versions."2.16"`, `.additionalCharts[0].url`). A key in a YAML flow mapping needs quoting when it contains `[`
* The schema lists only the formats a project needs now and documents the others, so adding one is a new row, not a new idea. Every format must let a tool read the text at a key and replace it, leaving the rest of the file unchanged, comments included
* Templates take modifiers (`{line|trimprefix:v}`, `{stage|replace:stable=prod}`) from a small closed set, so a respelled value needs no map of its own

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

None of these is forced by the shell and SCC to Rancher baseline, which the shape expresses field for field. Each takes its lean until the charts bump is built, then is revisited.

### O4. What is the shape of an Edit?

* **Context:** writing a holding is automatic when gero ships: render the form, put it at the location. What is left for an Edit is a rule or a step.
* **Evidence:** charts' bump carries a strategy and a package (`chartsPackageBump`). Rancher's regeneration after any change to `build.yaml` is a step that belongs to the consumer's file, not to one holding (O11).
* **Option A, steps only.** **Option B, steps and a named strategy** for a rule that needs code. **Option C, no Edit kind:** steps and strategy on the holding.
* **Lean B.** No multi-edit shape is needed.
* **Second case: `goBump`.** A Go module consumer needs more than the written line: `go mod tidy` follows the `require` change. It is an Edit with `strategy: goBump`, over a Holding with `format: gomod`, and takes no values of its own. Commits are the engine's, so the `require` change and the tidy are two commits with nothing in the strategy about it ([`examples/gomod.yaml`](fixture/examples/gomod.yaml)). It is given the clone's directory, the step runner (so a program runs as a step's does, by name from an allow-list) and what its edit's holdings wrote, runs `go mod tidy` once in the directory of each `go.mod` written, and reports a change only for a module whose `go.mod` or `go.sum` tidy changed. A `goBump` Edit needs a holding with a `gomod` location.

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
* **Added: `refs.stream` for a series.** `prometheus-federator` holds kuberlr as a major only (`v9`), per line, and its own tooling picks the newest release of it, so the file names no release and no artifact (an image Artifact of a perLine stream is many releases). It is the series the stream has for the line, in another spelling. `holds.kind: series` refs the stream, and its `form` is written over `{series}`, `{major}` and `{minor}` (`v{major}`). The other kinds stay as strict as they were: this one is exact about a series, and says nothing of which release the tool will pick. A read value that is not the stream's series for the line is the `series-differs` warning, with a suggested pull request when the Holding has an Edit.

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
  * **Virtual holdings.** For each Holding of the pinning Artifact in a consumer, and each Artifact it pins, the consumer has a **virtual** Holding of the pinned one, with the files (`at`) and lines of the Holding it comes from, the pinned Artifact's module path as the key, `{bareTag}` as the form and `accept: all`. The consumer writes nothing about the pinned module, and `bro-holds-lasso` and `rancher-holds-lasso` are not needed where a wrangler Holding covers the lines. A virtual Holding has no document: it is a result of the pin and the Holding, whether kept in memory or worked out when asked. A file of the Holding that does not require the pinned module is skipped when it is read, and is not an error. A virtual Holding follows the Edits of the Holding it comes from, so one `goBump` Edit covers wrangler and lasso.
  * **The pin owns what it covers.** An explicit Holding of the pinned Artifact that overlaps a virtual one (the same holder, file and key, on overlapping lines) is an error, naming both. An explicit Holding is for the lines and files no pin covers, such as BRO's `v2.12`, which has no wrangler stream. Two pins that overlap are the same error.
  * **A pin is a floor.** A `require` line is a minimum. The pinned module is raised when the consumer holds an older version than the pinning release requires, and kept when it holds a newer one, with a warning that it is newer than what the pin resolves. It is never a downgrade, and never a blocker.
  * **What a run does.** Shipping the pinning Artifact reads `go.mod` of its tag from the host, takes the version the pinned module has there, which must be a release of the pinned Artifact's stream and exist ([PUSH_TO_REPO](../specs/PUSH_TO_REPO.md#shipping-a-release-with-the-releases-it-pins)), and writes the pinned module in the same run and the same pull request, before `go mod tidy`.

### O13. How is a warning acknowledged?

* **Context:** a deliberate difference between a project and Rancher, such as one line on another minor of a library, raises a warning on real data from the first run, so it needs a way to be said. A finding has a severity and the path of the document it names, and a stable id for its rule.
* **Option A, none:** warnings stay and are counted by `gero doctor`. **Option B, an acknowledgement on the document the finding names:** `acknowledge: [{rule, reason}]`, with the reason required, and an acknowledgement that no longer matches a finding is itself a warning. **Option C, a separate `Acknowledgement` kind,** in one place. **Option D, a user file:** rejected, as it would differ by machine.
* **Decided B, in the envelope** ([CONFIG_SCHEMA](CONFIG_SCHEMA.md#acknowledging-a-warning)): `rule` and `reason` required, `lines` optional, no date. Silent by default and shown with its reason under `-v`. Errors have no id.
* **Why not C:** warnings are raised from central config and the bundle, which do not read a repo's `gero.yaml`, so an acknowledgement kept there would be invisible to them; and a `refs` to a document that later moved into a repo would dangle, where an envelope field moves with its document. A separate kind can be added later beside B, for a document someone else owns.

### O14. How does a repo's branch layout change for some lines only?

* **Context:** a repo may work one way for some Rancher lines and another way for others, and splitting it into two Projects would break the one identity a repo has (`repo.name` is unique, and ownership and pull requests are the repo's). rancher/charts is the case: its charts process changes from v2.16.
* **Evidence:** every other kind already varies by line: a Holding, an Artifact and an Edit take a range of lines, and a Stream takes its own `lines`, so two Streams over disjoint lines are already legal. The Project is the one kind whose `branches` is a single layout and a single list of stages for all its lines.
* **Option A, one Project for each way of working:** rejected: two documents for one repo. **Option B, per-line fields on each branch line:** `stages` repeats on every line and has no home for what the lines share. **Option C, `branches` as a list of blocks, each covering its own lines.**
* **Lean C.** `branches` may be written as today (one block) or as a list. A block holds `layout`, `stages`, `lines` and an optional `id`, with the pull request fields that follow a line (`title`, `labels`, `botLabels`). A repo-wide choice stays on the Project beside `repo`: `pullRequests.pushTo` and `pullRequests.branchPrefix`, since a user's override of `pushTo` is for the repo and not for a line.
* **Coverage:** a line is in exactly one block, and at most one line of the Project resolves to the default branch, across all blocks. A block's coverage is its `lines` list, with no `since` or `until` of its own.
* **`id`:** optional, to name a block in output (`charts v1`) and in an acknowledgement. Nothing depends on it.
* **What it reaches:** the Project alone. Holdings, Artifacts, Edits and Streams are already per line. Two places read the stages of the layout and need the line: a `chartVersion` stream takes its stages from the layout, so a stream spanning blocks with different stages lists its stages itself or is split; and a Holding's `stage` is checked against the stages of the blocks its `lines` fall in.
* **Not built, and not needed until a process that differs by line is modelled.** Reading `branches` and the pull request conventions is one accessor each (`Layout`, `Stages`, `PullRequests` of `chain.Project`), which would take a line.

### O15. Where does a stream with no tags read its releases?

* **Context:** a chart in `rancher/charts` has no tag: a release of it is a version in a list that charts publishes, and what Rancher holds of a system chart is one of those versions. Every other scheme reads git tags.
* **Evidence:** the index on each branch lists a chart's versions with the project's own version (`appVersion`) beside each, and the Rancher range each serves. It is large and read through the raw file host, as the other file reads are. The release list of the repo (`release.yaml`) is only what charts keeps, and the index is what Rancher reads.
* **Option A, a `chart` field on the Stream** (the entry name; the index of the stage's branch is implied by the scheme). **Option B, a general `source` on every Stream** (file, key, format), for any list in a file. **Option C, an Artifact of kind `chart`,** with the name there.
* **Lean A.** It is the smallest field that says what the scheme needs, and a general source is not needed by a second case yet. The Artifact stays a `file`, as the project's own release has, so a Holding of a chart's version is a release holding of an Artifact of the chart's stream like any other. The user decides before the scheme is built.
* **What it reaches:** the Stream, its rule (`chart` is required for `chartVersion` and refused for the others), the JSON schema, and the place that lists a stream's releases (the tags of the host today), which becomes a choice by scheme.

### O14 addendum: stage branches shared by lines, and a major that is a floor

* **Shared stage branches.** From v2.16 charts has a branch for each stage (`staging`, `production`) that every line shares; a line is told apart by the version prefix of what is in it. A block of `branches` for these lines therefore gives the branch of each stage once, with no branch for each line, and says that a line selects its charts by version and not by branch. `layout: perLine` does not say that, so the block's layout needs a form for it.
* **A major is a floor.** A chart's major is the lowest Rancher line it serves and stays while no breaking change needs a new one: with charts on 111 and 112, v2.16 takes 111; a chart that stays on 111, v2.17 takes 111 too; a chart that moves to 112, v2.17 takes 112 (the same rule says why a chart on v2.12 has the major it had on v2.11). A Stream series that is a fixed major for a line cannot say that. The natural place is the Stream: a line gives a floor major, and the release a line takes is the newest at or below it. The block says where the charts are; the Stream says which of them a line takes. They change together, so they are specified together.
* **The rule held against the two real cases.** A line has a floor major (v2.12 has 107, v2.16 has 111, v2.17 112), and a chart gives that line its newest release whose major is the highest one at or below the floor.
  * *v2.11 and v2.12 (rdp, out of our set of lines):* v2.11 floors at 106 and the chart is on 106. For v2.12, floor 107, the chart has no 107, so the highest at or below it is 106: the same release serves both lines with no special case. Had the chart moved to 107, v2.12 would take 107 and v2.11 would stay on 106.
  * *v2.17 arriving while v2.16 is still maintained (out of scope for now):* a chart on 111 serves v2.16 and v2.17 alike (floor 111 and floor 112 both reach 111). When a breaking change needs v2.17 to move, the chart publishes 112: v2.17, floor 112, takes it, and v2.16, floor 111, stays on 111 and keeps getting 111 patches, since 112 is above its floor and never taken. A line that has no release at or below its floor has none, and is reported, not guessed.
  * *What the rule asks of a read:* a release that serves several lines is one release, shipped once and shown for each line it serves; the Rancher range each index entry carries is the chart owner's statement, to be compared with the floors and not used to derive them.
* **Not decided:** the fields of either. The lines up to v2.15 are 1:1 and need neither.

