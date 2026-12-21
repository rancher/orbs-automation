# Config Schema

**Status:** field reference, built in `internal/apis/v1alpha3`. Each kind of [CONFIG_UNITS](CONFIG_UNITS.md) with its fields, types, defaults and rules. Items marked **(provisional)** take the lean of a choice in CONFIG_UNITS and are revisited when a case needs more. The shapes are written in [`fixture/`](fixture/README.md).

## Every document

| Field | Is | Rules |
|---|---|---|
| `apiVersion` | the schema version | the kind's group and version: `mechanics.gero/v1alpha3` for an Edit and a Step, `config.gero/v1alpha3` for a `WorkflowsConfig`, `graph.gero/v1alpha3` for every other kind; `gero/v1alpha2` and older are refused |
| `kind` | what the document is | one of the kinds below |
| `name` | its identity | a lowercase slug (`a-z`, `0-9`, `-`); unique within its kind; used in logs, errors and `refs` |
| `refs` | references to other documents | names only, a name or a list of names; the key says the target kind; every name must exist |
| `acknowledge` | warnings of this document that are expected | a list of `{rule, reason, lines}`; see [Warnings](#warnings) |
| `spec` | the document's own fields | strict: an unknown field is an error |

Nothing depends on which file a document is in or its place in the file. Several documents may share a file.

## Project

The repo as a place. `refs`: none.

| Field | Type | Default | Rules |
|---|---|---|---|
| `repo.name` | `owner/name` | required | no space; unique across Projects |
| `repo.external` | bool | `false` | the repo is outside our organization: gero never ships into it, and no team owns it, so it expects no `managedBy` |
| `repo.managedBy` | team id, or a list of them | none: unspecified | the team or teams responsible, each an `id` in `Teams`, never a GitHub name. A project is **owned** when the active team ([CLI_CONFIG](../specs/CLI_CONFIG.md)) is any one of them, and gero ships from what it owns; there is no `owned` field. `shared` is a sentinel for every team and is not in `Teams`: no team's context owns it, and any team may ship into it. It stands alone, never in a list |
| `repo.defaultBranch` | string | `main` | |
| `finalDestination` | bool | `false` | at most one Project |
| `pullRequests.title`, `.branchPrefix` | template | none | `branchPrefix` is a lead-in only: `gero` always appends the key `<% source %>-<% tag %>-<% branch|trimprefix:release/ %>` to it ([PUSH_TO_REPO](../specs/PUSH_TO_REPO.md#branches-and-pr-identity)), and `<% key %>` is a read-only variable of the title that no setting can assign. The names it reads are in [the names](#templates-formats-and-paths) |
| `pullRequests.labels`, `.botLabels` | list | none | |
| `pullRequests.pushTo` | `fork` or `upstream` | none | |
| `branches` | a block, or a list of blocks | one `single` block | a list when the repo works one way for some lines and another way for others ([CONFIG_UNITS](CONFIG_UNITS.md#o14-how-does-a-repos-branch-layout-change-for-some-lines-only)) |

A block of `branches`:

| Field | Type | Default | Rules |
|---|---|---|---|
| `id` | name | none | names the block in output and in an acknowledgement; unique within the Project |
| `layout` | `single`, `perLine` or `stageBranches` | `single` | `single`: every release is on the default branch, and `lines` is not given. `perLine`: each line names its own branch. `stageBranches`: each stage is one branch, shared by every line of the block |
| `stages` | list of names | none | for a layout whose stages are branches (charts: `dev`, `stable`); required for `stageBranches` |
| `branch` | a map of stage to string | none | for `stageBranches` only, and required there: the branch of each stage; the keys are the block's `stages` |
| `lines[]` | for `perLine`, `{line, branch}`; for `stageBranches`, a line id | required but for `single` | each line must be in `RancherLines`, and is in exactly one block of the Project |
| `lines[].branch` | see below | omitted | `perLine` only |
| `intake.helmChart.version` | `{file, key, format}` | none | the receiving repo's rule for a `helmChart` landing on the block's branches: where the chart's base version (`MAJOR.MINOR.PATCH`) is read and written. `file` and `key` are templates over `chartPackage`, the landing's package (`packages/<% chartPackage %>/package.yaml`), and `chart`, the chart's name; `format` as a Holding's |
| `pullRequests.title`, `.labels`, `.botLabels` | as on the Project | the Project's | override the Project's for the lines of the block |

`branch` has four forms:

| Written | Means |
|---|---|
| omitted | the default branch, for the line in development; after that a warning |
| `""` | the line has no branch yet; reported as unresolved |
| a string | that branch |
| a map of stage to string | a branch for each stage; the keys must be in the block's `stages` |

At most one line of a Project resolves to the default branch, across all its blocks. Lines of a `stageBranches` block share their branches: one release that two of them take lands once on a branch, in one pull request.

## Stream

What a project releases: the versions and the lines. `refs`: `project` (required).

| Field | Type | Default | Rules |
|---|---|---|---|
| `scheme` | `semver`, `calverLineStage` or `chartVersion` | `semver` | decides how releases are listed, ordered, classified as stable or prerelease, and mapped to a line |
| `tagPattern` | glob | `v*` | which tags are releases |
| `tagExclude` | list of globs | none | tags that match are not releases (`*-hotfix*`) |
| `stages` | list of `{name, prerelease}` | from the scheme | override only; `dev` is a prerelease |
| `lines[].line` | a line id | | must be in `RancherLines` |
| `lines[].series` | text | | `9.x`, `0.9.x`; the grammar belongs to the scheme; series must not overlap within a stream; required for `semver`; none for `calverLineStage`, whose tag carries the line, nor for `chartVersion`, whose lines give a floor |
| `lines[].floor` | number | | for `chartVersion` only, and required there: the major charts gives a chart whose floor is this line (111 for v2.16), charts' encoding of a line as a major, copied from charts' `config/version_rules.json`; each floor once in a stream. A chart version's line is the line whose floor is its major; it serves that line and the later lines its range allows, and a line takes its newest release whose major is the highest at or below its floor |
| `universal` | bool | `false` | any release serves every line; then `lines` is not given; a stream gives its `lines` or is universal |
| `chart` | text | none | for `scheme: chartVersion` only, and required there: the name of the chart's entries in the index charts publishes (`rancher-webhook`), the list the stream's releases are read from, on the branch of the stage |
| `requiresPrerelease` | bool | `false` | a stable follows an RC of its version; a release may override it, explicitly and recorded |
| `allowRetag` | bool | `false` | the stream may have a new tag on a commit that already has the line's newest tag, for a project whose image takes in new packages (RPMs) at build time, so the same code is rebuilt to carry a fix. A tag is still never moved: the new tag has a new, higher version. It is permission only; each such tag is asked for with `gero repo tag --retag`, so it is explicit and recorded |

Scheme defaults for stages: `calverLineStage` gives `dev` (prerelease) and `stable`; `semver` gives none; `chartVersion` takes the stages of the blocks of the project's `branches` its lines fall in, and a stream whose lines fall in blocks with different stages lists its own.

A `chartVersion` stream has no tags to list: its releases are the versions of its `chart` in the index of a stage's branch, and each line gives its floor, the chart major of the line ([CONFIG_UNITS](CONFIG_UNITS.md#o14-addendum-a-charts-major-is-a-floor)). A release that serves several lines is one release, shown for each. Shipping a release goes to the line its major names, or, when that line has ended, to the oldest maintained line above it. One Stream for each chart: the same project holds several. Its Artifact is the chart, a `helmChart`.

## Artifact

One thing each release of a stream produces. `refs`: `stream` (required), `pins` (a name or a list of names, each an Artifact).

| Field | Type | Default | Rules |
|---|---|---|---|
| `kind` | `image`, `file`, `helmChart` or `gomod` | required | |
| `name` | text | required | an image: its repository path. A file: a name template; variables `tag`, `version`. A `helmChart`: the chart's name, as its `Chart.yaml` has it; lowercase letters, digits and dashes. A `gomod`: the module path, no space |
| `parts` | list | none | partners: things of the Artifact's kind that ship together as one release artifact, such as a chart and its CRD chart. Each part takes the fields of the kind (`name`, and `file` or `registries` where the kind has them), and its name is unique in the Artifact. An Artifact with parts gives no `name`, `file` or `registries` of its own, has at least two, and pins nothing. A Holding holds one part, as `artifact/part`, or the whole, each of its locations naming the `part` it holds |
| `file` | text | `<% name %>-<% version %>.tgz` | a `helmChart` only: the file of the GitHub release that is the packaged chart, a name template with the variables `tag`, `version`; written only when the chart's file breaks Helm's convention |
| `lines` | `{since, until}` | every line | the lines that produce it |
| `pins` | `<% file %>` | `{file: go.mod}` | for a `gomod` Artifact with `refs.pins`: the file of a release that says which version of each pinned module goes with it. The key read in it is the pinned Artifact's `name` |
| `registries` | list | by release kind | an image only; `dockerhub`, `prime-staging`, `prime-production`; the default is Docker Hub and Prime staging always, Prime production for a stable |

A `helmChart` is a file of the GitHub release that is a packaged Helm chart: everything said of a file holds of it, and it also names its chart. An image is checked in its registries; a file on the GitHub release **(provisional: exists only)**. A `gomod` exists when its tag is on the repo and the version is listed by the public Go module proxy, which `gero repo images exist` and `gero ship` ask over HTTP ([IMAGES_EXIST](../specs/IMAGES_EXIST.md#go-modules)) **(provisional: the proxy is not configurable; a field can name another later)**.

## Holding

A named rule for where a piece of information lives in a repo, and what it holds of a producer.

`refs`:

| Key | Target | Rules |
|---|---|---|
| `project` | Project | required: the repo whose file it is |
| `artifact` | Artifact | for `holds.kind: release`; of an Artifact with `parts`, one part, as `artifact/part` (`bro-charts/rancher-backup-crd`), or the whole Artifact, whose locations each name the `part` they hold |
| `from` | Project | for `holds.kind: commit` or `branch`: the project whose commit or branch it holds **(provisional)** |
| `stream` | Stream | for `holds.kind: series`: the stream whose series for the holder's line it holds **(provisional)** |

Exactly one of `artifact`, `from` and `stream`, matching `holds.kind`.

`spec.at`: where to look. One location, or a list of locations for one piece of a producer held in several places (Rancher's nested `go.mod` files, or one tag in two files). Every location is tied to the same artifact and `holds` rule. A Holding of a whole Artifact with parts holds each part at the locations that name it, so one Holding lands a chart and its CRD chart.

| Field | Type | Default | Rules |
|---|---|---|---|
| `file` | template | required | variables `line`, `stage`, `branch`, and `chartPackage` for a Holding with a `landing`, so its package's path is written once |
| `key` | template | required | rendered first, then read in the format's own style (below) |
| `lines` | `{since, until}` | every line of the holding | a location only: the lines the file exists for. A location's lines and `holds.lines` overlap; where they do not, the location is not read. The two ranges work on different layers (`holds.lines` is the lines the tie covers; a location's `lines` is where a file exists), and validation warns where they leave a line with no location |
| `format` | name | `yaml` | `yaml`, `dockerfile`, `gomod` or `regex` now; others documented below. `gomod` needs a `release` holding of a `gomod` Artifact **(provisional)** |
| `part` | name | none | for a Holding of a whole Artifact with parts, and required on each of its locations: the part held there; the release's variables (`file`, `url`, `image`) are that part's. Every part is held at one location or more |

`spec.holds`: what it holds.

| Field | Type | Default | Rules |
|---|---|---|---|
| `kind` | `release`, `commit`, `branch` or `series` | required | A `series` holds not a release but the series a stream has for the holder's line (`lines[].series`), written in the `form`, for a file that another tool reads to pick the newest release of that series. It is exact about what it says: the expected text for a line is the form rendered over that line's series. It is read whatever follows it, and written only when an Edit follows it: without one `gero` reports a difference and writes nothing. It has no `stage` or `accept`, and a stream that is `universal` or has no series for a line has nothing to hold **(provisional)** |
| `form` | template | `<% tag %>` for a release, required for a series | for `release` and `series`; how the text is written; the names it reads are in [the names](#templates-formats-and-paths); only modifiers that can be undone |
| `lines` | `{since, until}` | every line the holder and the producer both list | |
| `stage` | stage name | none | the stage branch of the holder where the holding is found |
| `stages` | list of stage names | none | for `commit` or `branch`: which stages of the producer are read; the key uses `<% stage %>` |
| `accept` | `stable` or `all` | `stable` | which releases the holding takes; an RC to a `stable` holding needs an explicit request |

`spec.landing`: what varies for one landing that makes a new version in the receiving repo ([GRAPH_AND_MECHANICS](GRAPH_AND_MECHANICS.md#generic-kinds-the-receiving-repos-rules)). For a `release` Holding of a `helmChart` only, whose holder's branch blocks for its lines give `intake.helmChart`.

| Field | Type | Default | Rules |
|---|---|---|---|
| `pattern` | `followUpstream` or `upstreamPatch` | required | how the chart's team forms its minor and patch. `followUpstream` (BRO's): kept when the upstream's version less its prerelease is unchanged, else the part that matches the part of the upstream that moved goes up by one and the parts after it go to 0. `upstreamPatch` (webhook's, remotedialer-proxy's): `0.<upstream patch>`. Both go to the floor's major and start over when it moves |
| `package` | path | the chart's name | the receiving repo's package of the chart, `chartPackage`: where its package is filed (`packages/<package>/`) and what its tooling is given (`PACKAGE=<package>`), which is not always the chart's name (`rancher-monitoring/prometheus-federator`, of the chart `prometheus-federator`). The Holding gives it because it is the receiving repo's, not the producer's. Relative, segments of lowercase letters, digits and dashes joined by `/` |

A landing's chart version is worked out on the read side, before the plan: its major is the release's floor, the minimum of the `catalog.cattle.io/rancher-version` annotation in the release's chart archive, through the receiving stream's `floor` of that line; its minor and patch are the pattern's, from the base the branch holds now at `intake.helmChart.version` and the upstream the Holding holds now. The names it gives a target's templates: `chart` (the chart's name, its first part's), `chartPackage` (`landing.package`), `chartBase`, `chartVersion` (`<% chartBase %>+up<% version %>`), `heldChartBase` and `heldUpstream` (what the branch holds now). The write sets the base at `intake.helmChart.version` with the Holding's own.

## Edit

One change on one target: what shipping does beyond writing the forms, and in what order ([CONFIG_UNITS](CONFIG_UNITS.md#o4-what-is-the-shape-of-an-edit)). `refs`: `holding`, a list (required): the Holdings it reads and writes.

| Field | Type | Rules |
|---|---|---|
| `preEdit` | list of steps | run in the order written, before anything is written; a step is one of the kinds below |
| `action` | `{name, with, commitTitle}` | the write of the Edit's Holdings, one commit. each Holding writes itself, and `name` is a strategy that adds to that write when it needs more than each Holding's form put at its location (`goBump`), given what the Holdings wrote; it is left out when the Holdings' own write is all; `with` is a map of the strategy's own values, declared by it, each a template over the context; `commitTitle` is the title of the write's commit, in place of the one `gero` makes, and the body is `gero`'s |
| `postEdit` | list of `run` and `strategy` steps | run in the order written, after the action |
| `env` | map of templates | the environment every step and strategy of the Edit runs in, for one target. A name is `[A-Z_][A-Z0-9_]*` and not `GERO_…`, which are the engine's. A value is a template over `goToolchain`, `line` and `branch`; the names of the context are not built for `env`, which is worked out before the first step. An entry that renders empty is left out, so a repo with no go.mod gets no `GOTOOLCHAIN`. Two Edits of one route do not set one name to different values |

A step:

| Kind | Written | Does |
|---|---|---|
| `run` | `{run, since, until, from, commitTitle, joinNext}` | runs a program, or a list of arguments, each a template over the context (`PACKAGE=<% chartPackage %>`; a literal `<%` is written `<%%`); `since` and `until` select lines, `from` where the program comes from |
| `strategy` | `{strategy: {name, with, commitTitle}, joinNext}` | runs a rule in code at that point, with its `with` values. `name` is a strategy gero has (`chartsReleaseEntry`, `chartsRemovePreviousRC`, `setValue`) |
| `uses` | `{uses: {name, with}, since, until}` | runs a composite [Step](#step) at that point: its steps, in order, as if written here, each committing as it says. `with` gives each of the Step's `inputs` a value, a template over the context |

**`setValue`** is a strategy that sets one value in a file, for a value that is no Holding (nothing depends on it, so nothing should report it or sync it by itself), such as the app version in charts' patch of a chart: `with: {file, format, key, value}`, each a template over the context. `format` and `key` are those of a Holding's location (`yaml`, `dockerfile`, `gomod` or `regex`, with the same rules: a regex matches in exactly one place). The file's other text is left as it was. A value already there changes nothing.

A step that changes files makes a commit after it. **`commitTitle`** (a template over the context) is that commit's title in place of the one `gero` makes, and the body is `gero`'s; a strategy step gives it in its `strategy`. **`joinNext: true`** makes no commit after the step: what it changed goes into the next step's commit. The last step of `postEdit` has no next commit and does not join, and neither does a `preEdit` step with no `run` or `strategy` step after it in `preEdit`, whose next commit would be the action's: the action's commit holds the Holdings' write only; a step that joins gives no `commitTitle`, as it makes none.

**The order is fixed:** `preEdit` in the order written; then the action, which writes every Holding of the Edit (a release Holding from the release through its `form`, and a landing's base at its intake), then the strategy of `action`, which adds to that write, all one commit; then `postEdit` in the order written. Nothing runs outside these, and only the action writes a Holding: a file no Holding holds is changed by a step.

**The context** is the release's variables (the variables of `holds.form`) and, for an Edit that follows a landing, the landing's names (`chart`, `chartPackage`, `chartBase`, `chartVersion`, `heldChartBase`, `heldUpstream`). They are there from the first step, for a step's `run` arguments, a `with` value and a `commitTitle`; the pull request title of a project that holds a landing may use the landing's names too.

Rules: `goBump` needs a holding with a `gomod` location. A strategy declares the `with` values it takes.

**`<% goToolchain %>`** is the Go toolchain the target branch pins, read from `go.mod` at the root of the branch: its `toolchain` line (`go1.26.10`); else its `go` line when that has a patch (`go 1.26.3` is `go1.26.3`); else, for `go 1.26`, the newest patch of that minor in the Go release list. A branch with no go.mod has none. A variable is only worked out when an `env` value uses it. It reads the root `go.mod` only; how a repo with several modules could name another is sketched in [MULTI_MODULE](MULTI_MODULE.md). A step run with `GOTOOLCHAIN=go1.26.10` is run by that Go whatever the engineer's own is, which is what keeps generated files from drifting between branches that pin different Go versions.

Commits are the engine's, not a field: shipping commits once for the action and after each step that does not join the next, and skips a commit when nothing changed. `goBump` over a `gomod` Holding is one commit, the action's: the `require` change and `go mod tidy`.

## Step

A composite step: a sequence of steps that several Edits share, written once ([GRAPH_AND_MECHANICS](GRAPH_AND_MECHANICS.md#the-github-actions-analogy)). The Edit keeps what a write takes (its `env`, its action and its commit); a Step is only steps, used at one point of an Edit's `preEdit` or `postEdit`. No `refs`.

| Field | Type | Rules |
|---|---|---|
| `inputs` | list of names | the names an Edit gives the Step with `with`, each required. A name is like `chartBase`, and is no name the context has already (the release's, the target's, a landing's) |
| `steps` | list of steps | at least one; `run` and `strategy` steps, as an Edit's, with `commitTitle`, `joinNext`, `since` and `until`; a Step uses no other Step |

* **Its steps read the context of the Edit that uses it** (the release's names, the target's, its landing's when it follows one) and its `inputs`. A name the using Edit's context does not have is an error at that Edit.
* **It runs as if written in place:** each step commits, or joins the next, as it says; a `joinNext` on the Step's last step joins the step after the `uses`, and is an error where nothing follows it in the Edit.
* **Where it lives** says whose rule it is: charts' Step is in charts' file. Nothing depends on the file.

## Templates, formats and paths

* A template is text with `<% variable %>` parts and optional modifiers after `|`. Spaces inside the delimiters are optional, and `<%%` is a literal `<%`. An unknown variable or modifier is an error when the config loads. Variables come from release and layout facts, never from free text. The syntax is the same in every config text and in workflow templates ([WORKFLOWS](WORKFLOWS.md#template-syntax)).
* **The names.** Each name has one value wherever it exists, and exists from the point its value is known: a name of the release from when the release is chosen, of the target from when its branch is, of the change once it is planned. A place may read every name that exists by then.

  | Group | Name | Is | Example |
  |---|---|---|---|
  | release | `<% tag %>` | the release tag as published | `v0.9.1-rc.2`, `helmtools/v0.1.2` |
  | | `<% prefix %>` | the stream's tag prefix: its `tagPattern` up to and including the last `/`; empty when there is none | `helmtools/` |
  | | `<% bareTag %>` | the tag without the prefix | `v0.1.2` |
  | | `<% version %>` | the tag without the prefix and without a leading `v`, the same as `<% bareTag\|trimprefix:v %>` | `0.9.1-rc.2` |
  | | `<% releaseType %>` | `prerelease` for an RC, `stable` for a release | `prerelease` |
  | | `<% commit %>` | the release's commit | a sha |
  | | `<% source %>` | the producer's config name | `backup-restore-operator` |
  | | `<% sourceRepo %>` | the producer's owner/name | `rancher/backup-restore-operator` |
  | | `<% sourceReleaseURL %>` | where the producer's release is published | `https://github.com/…/releases/tag/v11.0.7` |
  | target | `<% consumer %>` | the consumer's config name | `rancher` |
  | | `<% consumerRepo %>` | the consumer's owner/name | `rancher/rancher` |
  | | `<% line %>` | the Rancher line of the target branch | `v2.16` |
  | | `<% branch %>` | the target branch as named; a title that wants it shorter says `<% branch\|trimprefix:release/ %>` | `release/v2.15` |
  | | `<% goToolchain %>` | the Go toolchain the branch pins ([Edit](#edit)); worked out only where it is used | `go1.26.10` |
  | location | `<% stage %>` | the holding's stage, at one of its locations | `dev` |
  | artifact | `<% image %>` | an image artifact's repository path | `rancher/shell` |
  | | `<% url %>` | a file artifact's download URL | `https://github.com/…/rancher-backup-12.0.0.tgz` |
  | | `<% file %>` | a file artifact's name | `rancher-backup-12.0.0.tgz` |
  | series | `<% series %>`, `<% major %>`, `<% minor %>` | for `holds.kind: series`: the stream's series for the line, its major, and its major and minor (`9.1.x` is `9.1`; a series with no minor has none, which is an error where `<% minor %>` is used) | `9.x`, `9`, `9.1` |
  | landing | `<% chart %>`, `<% chartPackage %>`, `<% chartBase %>`, `<% chartVersion %>`, `<% heldChartBase %>`, `<% heldUpstream %>` | a landing's names ([Holding](#holding)) | `prometheus-federator`, `rancher-monitoring/prometheus-federator`, `110.0.6` |
  | `ship`'s change | `<% changedFiles %>`, `<% changedFrom %>`, `<% changedTo %>` | what the change wrote: its files, their old and their new values | `build.yaml` |
  | | `<% changes %>` | a list of what was changed | |
  | | `<% companions %>` | the releases that go with this one, empty when none | `lasso to v0.2.10` |
  | | `<% key %>` | the branch key `<% source %>-<% tag %>-<% branch\|trimprefix:release/ %>`, read-only: a text can say it, a `branchPrefix` cannot | |
  | | `<% marker %>` | the hidden block that identifies the pull request, in its body only | |
  | `repo sync`'s | `<% holdings %>`, `<% count %>` | the holdings the sync writes, and how many | `rancher-holds-kuberlr`, `1 change` |
  | | `<% command %>`, `<% phase %>`, `<% strategy %>`, `<% edit %>`, `<% changes %>`, `<% key %>`, `<% marker %>` | a step's command and phase, a strategy and its Edit, what changed, the branch key and the marker, as `ship`'s | |
  | `backport`'s | `<% number %>`, `<% title %>`, `<% url %>` | the PR carried | `#12` |
  | | `<% numbers %>`, `<% prs %>`, `<% commits %>`, `<% skipped %>`, `<% conflicts %>` | the PRs of a bundle, the commits picked, the PRs already there, the files resolved by hand | |
  | | `<% key %>`, `<% marker %>` | the branch key and the marker | |

  | Place | Reads |
  |---|---|
  | an Artifact's `name` and `file` | the release's names |
  | a Holding's `at.file` and `at.key` | the target's names, but `<% goToolchain %>`, `<% stage %>`, and `<% chartPackage %>` for a Holding with a `landing` |
  | a branch block's `intake` `file` and `key` | the target's names, but `<% goToolchain %>`, `<% chart %>` and `<% chartPackage %>` |
  | a Holding's `holds.form` | the release's, the target's but `<% goToolchain %>`, and the artifact's; for a series, which is written with no release, the target's but `<% goToolchain %>` and the series' |
  | an Edit's `env` | the release's and the target's |
  | an Edit's `run`, `with` and `commitTitle` | the release's, the target's but `<% goToolchain %>`, the artifact's (its first holding's), and its landing's when it follows one |
  | a Project's `pullRequests.title` and gero's pull request texts of `ship` | the release's, the target's but `<% goToolchain %>`, `ship`'s change's, and the landing's of a project that holds one |
  | gero's texts of `repo sync` and `backport` | the target's but `<% goToolchain %>`, and the command's own; neither is of one release |
  | a Project's `pullRequests.branchPrefix`, and the user file's | the target's but `<% goToolchain %>`: the names every command that makes a branch knows |

  More are added as a case needs them; each is a release, target or layout fact.
* **Modifiers** respell a value where it is used, from that value alone, apply left to right, and come from a small closed set: `upper`, `lower`, `title` (change case), `trimprefix:P`, `trimsuffix:S` (remove a prefix or suffix), `replace:FROM=TO` (replace the whole value when it equals FROM, not a substring), `replaceall:FROM=TO` (replace every occurrence of FROM) and `imagetag` (write every `+` as `_`, as an OCI tag must hold build metadata). `<% line|trimprefix:v %>` turns `v2.16` into `2.16`, and `<% stage|replace:stable=prod %>` turns `stable` into `prod` and leaves `dev` alone. `imagetag` follows the OCI convention, and an image tagged otherwise says how: k3s publishes `v1.35.12+k3s1` as the image `v1.35.12-k3s1`, so a workflow template writes `<% k3s:$k8sMin|replaceall:+=- %>`. The template says how pieces are put together, and a modifier how one piece is spelled. A value asked of the host is a resolver's, not a modifier's, and only workflow templates have resolvers ([WORKFLOWS](WORKFLOWS.md#template-syntax)).
* **Reading as well as writing.** A `form` is rendered to write a value and matched against the text to read one, so it may use only modifiers that can be undone: `trimprefix`, `trimsuffix` and `replace`. `upper`, `lower`, `title`, `replaceall` and `imagetag` lose information and are for `at`, which is only ever rendered.
* A format reads the text at a key and replaces it, leaving the rest of the file unchanged, comments included.

| Format | `key` is | Listed |
|---|---|---|
| `yaml` | a path in `yq` syntax: keys, quoted keys for a dot inside one, `[n]` for a list item; a leading dot is optional. A value that starts with `%` (a build's placeholder, `tag: %TAG%`) is read as the text it is, though it is not YAML | now |
| `dockerfile` | an `ARG` or `ENV` name | now |
| `json`, `toml` | the same path syntax as `yaml` | documented |
| `env` | a variable name in a `KEY=value` file | documented |
| `makefile` | a variable name in `VAR = value` or `VAR ?= value` | documented |
| `gomod` | a module path: the version on its `require` line in `go.mod` | now |
| `regex` | a pattern with exactly one capture group, matching in exactly one place; `(?m)` is implied | now |

## Teams

The teams that manage a Project, and the one place a GitHub team name is written. `refs`: none. One document holds the set, as `RancherLines` does, and it lists only teams that manage a Project in the config.

| Field | Type | Default | Rules |
|---|---|---|---|
| `teams[].id` | slug | required | listed once; not `shared`. The only name for a team in `managedBy`, in the `team` setting and in `--managed-by`, and in every message and report |
| `teams[].github` | string | required | the team on GitHub. Bare (`rancher-squad-frameworks`) means `@rancher/rancher-squad-frameworks`; `@org/team` names a team of another organization (`@SUSE/scc-team`). It may hold underscores and dots, which an `id` may not |

Nothing past loading the config reads `github`: the logic works on ids, so a team renamed on GitHub changes one line here. A team's CODEOWNERS entries seed its Projects' `managedBy` once, when a Project is added, and are not read again: paths in CODEOWNERS are not modelled, and a repo's `managedBy` may differ from them.

## Unchanged kinds

There is no `External` kind: a third-party repo is a Project with `repo.external: true`.

* **`RancherLines`:** a line's id, dates, Kubernetes range and optional phase override ([config/README](../../config/README.md))
* **`WorkflowsConfig`:** which of a repo's workflow templates go to which of its lines, kept in the repo ([WORKFLOWS](WORKFLOWS.md))

## Rules across documents

* Names are unique within a kind; every `refs` name exists and is of the kind its key says
* Repo slugs are unique; at most one `finalDestination`; at most one line of a Project resolves to the default branch
* Every line named is in `RancherLines`; a stream's series do not overlap
* A holding's `from`, `artifact` or `stream` matches its `holds.kind`; its templates use only the variables and modifiers allowed where they are written; its `format` is listed
* A selector's `since` is not after its `until`
* Projects that hold something of one another in a cycle, of two or of any longer ring, are a warning: the dependency is circular. It is one warning for each set of projects that all reach one another through their holdings, naming them in the order of the cycle, and it is raised on the last Holding of that cycle in the order read, the one that closes it
* A repo that is `external` has no `managedBy`: no team manages a repo outside the organization
* Every id in a `managedBy` is an `id` of `Teams`, or is `shared` alone; a list holds no id twice; there is one `Teams` document
* Repo slugs are unique whatever their case; an image name is unique within a project; there is one `RancherLines` document
* A calver stream is on a project whose layout is `single`; a project holds nothing of itself
* A holding's `stage` is a stage of the blocks of its holder's `branches` that its lines fall in, and its `stages` are stages of the producer's streams
* A line is in exactly one block of a Project's `branches`; a block's `id` is unique within the Project; a `stageBranches` block gives a branch for each of its stages
* The locations of one Holding should hold the same version for a line; a difference is a warning (a repo's nested modules out of step). A project's locations at the same file and key, in one Holding or several, do not overlap in lines; a `gomod` or `file` name is unique within a stream, not a project (the same module, or the same file of a release, is one Artifact for each minor)
* A project with lines in a `perLine` or `stageBranches` block that holds an artifact (matched by its image name or module path) which the `finalDestination` also holds (a project is not compared with itself) should hold the same stream for each of those lines; a difference is a warning. A `single` block is not compared
* An Artifact that `pins` is `gomod`, and so is each one it pins; none pins itself, and the pins have no cycle. A pin makes a virtual Holding of the pinned Artifact for each Holding of the pinning one ([CONFIG_UNITS](CONFIG_UNITS.md#o12-how-do-two-packages-say-their-versions-go-together)), and it is an error when an explicit Holding, or another pin's, is at the same file and key of the same project on overlapping lines
* An Edit's names: every name a `with` value, a `run` argument or a `commitTitle` uses is a release variable, or a landing's name for an Edit that follows a landing; a pull request title uses a pull request variable, or a landing's name for a project that holds one
* A `gomod` Artifact's `name` is a module path; a Holding with `format: gomod` holds a `gomod` Artifact; a `goBump` Edit has at least one such Holding
* A step run `from: producer` needs a producer whose `managedBy` names at least one team: not unset, not `shared`, and not external, since no team could run it. Whether the active team owns the producer is known only when a command runs: a producer it does not own has its `from: producer` steps skipped
* A lifecycle date raises a warning, never an error ([CONSTRAINTS](CONSTRAINTS.md))

## Warnings

A warning never makes a document invalid. It names its rule by a stable id, shown at the end of the finding in brackets (`... is circular [circular-holding]`); an id is never renamed, because a document will name it to acknowledge the warning ([O13](CONFIG_UNITS.md#o13-how-is-a-warning-acknowledged)).

| Rule | Raised when | Built |
|---|---|---|
| `circular-holding` | projects hold something of one another in a cycle, of any length | yes |
| `default-branch-past-development` | a line with no `branch` is past development, so it is read from the default branch | yes |
| `unknown-key` | a user file has a key it does not know (the user file is not a document, so it cannot be acknowledged) | yes |
| `locations-differ` | the locations of one Holding hold different versions for a line: it reads the files of a repo at a ref, only when a command asks (not when the graph is built), so `gero repo status` raises it on the Consumers row, not `config validate`; a document can acknowledge it, and validation does not call that acknowledgement unused, since it cannot see the warning | yes |
| `stream-differs-from-destination` | a project with lines in a `perLine` or `stageBranches` block holds another stream of an artifact (matched by its kind and name) than the `finalDestination` for a line; on the holder's Holding, naming the line | yes |
| `streams-overlap` | two streams of one project have tag patterns that could both match a tag: what one writes before its first wildcard is the start of what the other writes (`v*` and `v3.8.*`), and a tag that both match is a release of the one read first; on the later stream, at `spec.tagPattern`. It does not look at `tagExclude`, so it may warn of two streams that an exclusion keeps apart, which can be acknowledged | yes |
| `series-differs` | a `series` holding reads a series that is not the stream's series for the line (v2.15 holds `v9` where the stream says `8.x`); it reads the files of a repo at a ref, so only when a command asks, and the finding names the Holding's Edit and suggests a pull request that writes the expected text, when it has one; `gero repo status` raises it on the Series section | yes |
| `release-differs` | a release holding reads another release than the newest stable one of its stream for the line (a sync would write it); it reads the files of a repo at a ref, so only when a command asks, and a document can acknowledge it for a line to hold one back on purpose | yes |
| `acknowledgement-unused` | an acknowledgement matches no warning of its document | yes |
| `lifecycle-date` | a release is shipped to a line past a lifecycle date | no |
| `branch-prefix-redundant-var` | a `branchPrefix`, in a project or in the user file, uses `<% branch %>`, which the key `gero` appends already says | yes |
| `branch-prefix-braces` | the user file's `branchPrefix` is written in the older `{name}` syntax; `gero` reads it as `<% name %>` | yes |

The names of the rules not built are provisional until they are.

### Acknowledging a warning

A document says a warning of its own is expected with an `acknowledge` list in its envelope, on any kind:

```yaml
kind: Holding
name: bro-holds-wrangler-3-7
acknowledge:
  - rule: stream-differs-from-destination
    lines: {since: v2.16, until: v2.16}
    reason: BRO main stays on wrangler 3.7 until the v12 release
```

| Field | Rules |
|---|---|
| `rule` | required; the id of a rule of a document (`circular-holding`, `default-branch-past-development`, `stream-differs-from-destination`, `locations-differ`, `streams-overlap`); the unknown key of a user file and `acknowledgement-unused` cannot be acknowledged |
| `reason` | required, and not only space: it is what a reader of the config is told |
| `lines` | `{since, until}`, optional; limits it to warnings about those lines, ends included. With no `lines` it covers every warning of the rule on the document, whether it is about a line or not; with `lines` it covers only a warning about a line in the range |

* An acknowledgement matches a warning of the same document and rule. One on another document does not
* An acknowledged warning is not a warning: it is not counted by `gero doctor` and not shown by `gero config validate`, which shows it with its reason under `-v`
* An acknowledgement that matches no warning is itself a warning, `acknowledgement-unused`
* It lives in the central config, because warnings are raised from it and from the bundle; a repo's own `gero.yaml` is not read for it
