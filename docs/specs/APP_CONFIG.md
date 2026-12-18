# Application Config

**Status:** implemented, except what [Not built yet](#not-built-yet) lists. The kind and field names are not final: the graph's are frozen, and its group reaches `v1`, before v1.0.0 ([PHASES](../PHASES.md)), while the mechanics' may stay alpha. The files in `config/` are the real configs.

The shape of the YAML that describes the world `gero` operates on, where it lives, and what validation guarantees. How a single invocation finds it is in [CLI_CONFIG](CLI_CONFIG.md) and [WORKSPACE](WORKSPACE.md). The field reference is [CONFIG_SCHEMA](../design/CONFIG_SCHEMA.md), the reasons for the kinds are in [CONFIG_UNITS](../design/CONFIG_UNITS.md), and the real files and defaults are in [`config/README.md`](../../config/README.md); illustrative mocks are in [`mock-repos/`](../../mock-repos/). The types and their rules, and the checks of the set, are `internal/apis/v1alpha3`, the provider that reads a directory is `internal/appconfig`, the graph commands read is `internal/chain` ([CHAIN_MODEL](../design/CHAIN_MODEL.md)), and the engine that ships into the holdings is `internal/bump` ([UPDATE_ENGINE](../design/UPDATE_ENGINE.md)). Config is reachable only through `internal/workspace`.

## Shape

* Every document has `apiVersion`, `kind`, `name` and `spec`, and may have `refs` and `acknowledge` (the warnings of the document that are expected, each with its reason). It is **inspired by Kubernetes resources but not compatible with them**: there is no `metadata`, no `status` and no controller semantics. State lives in tracking issues, not in config.
* The `apiVersion` is a group and a version, and each group is versioned on its own ([GRAPH_AND_MECHANICS](../design/GRAPH_AND_MECHANICS.md#three-kinds-of-document-each-its-own-apiversion)): `graph.gero/v1alpha3` for `Project`, `Stream`, `Artifact`, `Holding`, `RancherLines` and `Teams`; `mechanics.gero/v1alpha3` for `Edit` and `Step`; `config.gero/v1alpha3` for `WorkflowsConfig`. A file may hold documents of every group. `gero/v1alpha2` and older are refused.
* `name` is a lowercase slug, unique within its kind, and is how logs, errors and `refs` name the document. `refs` holds names only, and the key says which kind each name is of.
* Files may hold several YAML documents, and **nothing depends on which file a document is in** or its place in it.
* **Defaults are conservative.** Only no-surprise values are defaulted, and anything that changes release behavior is written out. Stricter release verification (`requiresPrerelease`) is **off by default and opt-in**. A change to a default is a breaking change and bumps `apiVersion`.
* A repo's own config is `gero.yaml`, parsed as real multi-document YAML and dispatched on `kind`.

### Kinds

| Kind | Holds |
|---|---|
| `Project` | A repo as a place: `repo` (who owns it, whether it is outside the organization), `aliases`, `pullRequests`, and `branches` (the layout, the stages, and the branch of each Rancher line) |
| `Stream` | What a project releases: the scheme and tag pattern, the stages, the lines and the version series of each, or for a chart the floor of each, and whether any release serves every line |
| `Artifact` | One thing each release of a stream produces: an image (checked in its registries), a file of the GitHub release, a Helm chart (a file of the release that is a packaged chart, named by its chart), or a Go module (checked on the Go module proxy), all by [IMAGES_EXIST](IMAGES_EXIST.md). A Go module may **pin** another: the version of it that goes with a release is in the release's own `go.mod`. An Artifact may have **parts**: partners of its kind that ship together, such as a chart and its CRD chart; a Holding holds one part, as `artifact/part`, or the whole, each of its locations naming the part held there |
| `Holding` | Where a piece of a producer's release lives in a repo, and how it is written: one or several locations (a file, a key and a format), and a release, a commit, a branch or the series of a stream. A landing that makes a version in the receiving repo, such as a chart in charts, gives its team's `pattern` |
| `Edit` | Extra steps when shipping, around the write of the holdings, a named rule that needs code, and the `env` they run in, such as the Go toolchain the branch pins |
| `Step` | A composite step: steps several Edits share, written once, which an Edit runs at one point with `uses: {name, with}`, giving its `inputs` |
| `RancherLines` | The Rancher lines with their lifecycle dates and Kubernetes range. The phase is derived from the dates and the current time, with an optional `phase` override. No branches: each project maps its own to line ids |
| `Teams` | The teams that manage projects, each an id with the GitHub team it stands for (bare means `@rancher/`, or `@org/team`). Every other place, in config and in the CLI, names a team by its id |
| `WorkflowsConfig` | Which of a repo's workflow templates are rendered onto which of its lines ([WORKFLOWS](../design/WORKFLOWS.md)). Lives in the target repo's `gero.yaml`, not centrally |

There is no `External` kind: a third-party repo is a Project with `repo.external: true`, which gero never ships into.

A Project is named by its document name or its repo's `owner/name` slug, and also by each of its `aliases`: shorthands such as `rk` for `kuberlr-kubectl`, so `gero cd rk` works. An alias is a lowercase slug, so never a slug of a repo, listed once, and unique across the config: it may not be the name of any Project or the alias of another. Aliases are only a way to find a Project; output keeps the name.

### Holdings and edits

A bump has two halves, and each is configured by the project that knows it. The consumer knows its own layout, so it owns the **Holding**: the file and key it keeps a producer's release in, and the form it is written in (`<% image %>:<% tag %>`, a URL, a bare tag). The producer knows what it makes, so it owns the **Artifact** the holding refers to.

* A **holding** has `at` (a file and a key, both templates over `<% line %>`, `<% stage %>` and `<% branch %>`, and a format: `yaml`, `dockerfile`, `gomod` and `regex` are written; or a list of such locations, each with the `lines` its file exists for, so one release held in several files is written in all of them) and `holds` (a `kind` of release, commit, branch or series, the `form`, the `lines` it is for, a `stage`, and `accept`: `stable`, the default, or `all`). A consumer that wants both has two holdings.
* **A route** is a producer and a consumer that holds releases of it. One run of `gero ship` writes every release holding of the route, in one pull request for each target branch ([UPDATE_ENGINE](../design/UPDATE_ENGINE.md)), so a consumer that holds two files of one release is never left half updated. The reverse view, "who holds X" and "what does Y take", is derived from the holdings and can be compiled into the bundle ([CENTRAL_BUNDLE](CENTRAL_BUNDLE.md)).
* **An edit** follows one or more holdings. It has `preEdit` and `postEdit` steps (`run` is a program or script path, or an argument list; never a shell string) with optional `since` and `until`, a range of the consumer's lines for the target branch, and `from`, where the program comes from (the consumer's clone, the producer's repo for a project the active team owns, or the central bundle). Its `action` is the write of its holdings, one commit, and may name a strategy that adds to the write; a step may also be a `strategy`. An Edit that follows a landing has the landing's names in its context. A strategy is a rule in code with its own `with` values. A commit's title may be given with `commitTitle`, and a step may join the next commit with `joinNext` ([CONFIG_SCHEMA](../design/CONFIG_SCHEMA.md#edit)). A strategy's name is checked when the config loads; that it exists and accepts its `with` is checked when the update engine is built ([Validation](#validation)). A strategy named and not built stops a run that needs it before anything is written. A step with `from: producer` or `from: central` is refused when it runs, except that a `from: producer` step of a producer the active team does not own is skipped and reported ([PUSH_TO_REPO](PUSH_TO_REPO.md#shipping-another-teams-release)).
* **A pin** (`refs.pins` on a Go module Artifact) makes a virtual Holding of the pinned module in each consumer, in the same files and for the same lines as the Holding of the pinning one, so shipping wrangler ships the lasso its `go.mod` requires, in one pull request ([CONFIG_UNITS](../design/CONFIG_UNITS.md#o12-how-do-two-packages-say-their-versions-go-together)). An explicit Holding at a place a pin writes, for lines that overlap, is an error.
* **An edit's `env`** is a map of names to templates over `goToolchain`, `line` and `branch`, worked out once for each target and given to every step and strategy of the edit ([CONFIG_SCHEMA](../design/CONFIG_SCHEMA.md#edit)).
* The order of a run is the edits' `preEdit` steps, the action (the write of every holding, then the action's strategies), and the edits' `postEdit` steps. Only steps whose range holds the branch's line run, and one with no range always does.

**One project is the final destination.** A project may set `finalDestination: true`: the project that releases end in, `rancher/rancher`, which the others ship to and which ships to none. At most one project sets it, and it is what a view of how the lines connect starts from ([LINES_RESOLVE](LINES_RESOLVE.md)).

Repo shapes, branch policy, line mapping and the bump model these fields express are product decisions, in [IMPLEMENTATION](../IMPLEMENTATION.md#repo-shapes-and-downstream-bumps).

## Placement

* **Release workflows are rendered into the real branch.** Keyless signing and attestation depend on the OIDC token's workflow source, so the release workflow has to live on the tagged branch itself. (Confirmed by team experience from debugging.)
* **Central repo:** the project list, topology, where things flow between repos, the Rancher line facts, and the configs of projects we do not own (`rancher/charts`, `rancher/rancher`).
* **Target repo:** `gero.yaml` holds **only `WorkflowsConfig`** (which template goes to which lines). Any other kind in a repo's `gero.yaml` is an error.
* **Per-repo lookup:** the repo's `automation-core` branch if it exists, otherwise the default branch.
* **The reconciler reads central config**, and fetches a repo's `gero.yaml` only when it is about to act on that repo. Facts needed just to observe (tag patterns, whether stable requires an RC) stay central.
* **Workflows are rendered from templates the repo owns**, beside its `gero.yaml`, with every value that differs between branches or falls behind taken from the graph or resolved when rendering ([WORKFLOWS](../design/WORKFLOWS.md)). How a repo's CI jobs run comes from the templates that repo provides.
* **Rendered files carry a generated header** naming their template, and a manifest beside them, `.github/workflows/GERO.md`, records the `gero` version, the commits and values they were rendered from, and a hash of each ([WORKFLOWS](../design/WORKFLOWS.md#the-manifest)). `gero workflows verify` detects drift and exits 3 when a copy has drifted, and a dry-run diff is shown before any deploy PR is opened.
* **Avoid:** runtime fetching of config from another branch, branch-to-branch maps hardcoded in shell scripts, and per-branch copies of workflows that could be shared.

## Validation

`gero config validate` runs without credentials and reports every problem at once, each naming the file, the document and the field, and a line for each warning. Validation has three parts, and a config is valid when the first two pass.

**One document alone, in its group's package.** The envelope (a supported `apiVersion`, a known `kind`, a name that is a slug), strict fields, and each kind's own rules: a repo that is `owner/name` with no space; pull request texts that use only the variables they may; a layout, stages and branch forms that agree (a line with a branch for each stage needs `branches.stages`, and at most one line is on the default branch); a stream with a known scheme, tag patterns that are globs, series in the grammar of the scheme that do not overlap, or for a chart a floor for each line and each floor once, and `lines` or `universal`; an artifact that is an image, a file, a Helm chart or a Go module with a name of the right kind, or with parts that each have one and are named once, and a `file` on a Helm chart only; a holding with a file and a key that use only the variables they may, a listed format, a form that uses only modifiers that can be undone, stages only where they mean something, and `since` not after `until`; an edit that does something, with steps that have a program, a range that is in order and a place the program comes from; and `RancherLines` with ids that are lines and listed once, dates in order, a known `phase` and a Kubernetes range.

**The set, in `ValidateSet`.** Names are unique within a kind; every ref is given, is one the kind has, takes one name or a list as the kind says, and names a document of the right kind; repo slugs are unique whatever their case and there is one `finalDestination`; image names are unique within a project; there is one `RancherLines` document and every line a document names is in it; there is one `Teams` document, and every id a `managedBy` names is in it or is `shared` alone; a calver stream is on a project with the `single` layout; a holding of a release refs an artifact, and of an artifact that has parts one part, or the whole with each location naming a part of it and each part held, one of a commit or branch refs the project it is taken from, and one of a series refs a stream that has a series for a line it holds, and a project holds nothing of itself; a holding's stage is a stage of its holder and its stages are stages its producer's streams have; and a step run from the producer has a producer whose `managedBy` names a team, not unset, `shared` or external; an Artifact that pins pins Go modules, none itself and with no cycle; and a place a pin writes has one writer.

**Warnings, never errors.** Each has a stable rule id, and a document can acknowledge a warning of its own with a reason ([CONFIG_SCHEMA](../design/CONFIG_SCHEMA.md#warnings) lists them). A line with no `branch` once it is past development (an omitted branch means the default branch, which is for the line in development), two projects that hold something of each other (the dependency is circular), a project with a branch for each line that holds another stream of an artifact than the final destination does, the locations of a holding that hold different versions (found when a command reads a repo, so `gero repo status` shows it and `config validate` does not), and an acknowledgement that matches nothing. A lifecycle date is meant to be one too ([CONSTRAINTS](../design/CONSTRAINTS.md)), and is not built.

**What depends on a strategy or a format, in the update engine.** Building the engine finds an edit whose strategy does not exist or whose `with` it rejects, and a release holding in a format gero cannot write yet. It is the same construction a run uses; neither `gero config validate` nor `gero doctor` runs it yet.

* **Roles belong to relationships, not projects.** A project can be a producer on one route and a consumer on another (for example a chart repo that consumes an operator and feeds Rancher). Project config has no `role` field; producer and consumer are derived from the holdings.
* **Holdings are explicit.** A release holding is written by a run, and a commit or branch holding is only observed.

**No hard limit on graph shape.** Real workflows are complex, and artificial limits (such as banning every cycle) could block legitimate setups. A circular dependency between two projects is a warning. Graph traversal must be cycle-safe regardless (track visited projects).

## JSON Schemas

The kinds are described as JSON Schema (draft 2020-12) so an editor can validate and complete a config file. They are in [`generated/jsonschema/`](../../generated/jsonschema/): one for each kind, in a directory for its group and version (`graph.gero/v1alpha3/`, `mechanics.gero/v1alpha3/`), and `gero.schema.json`, which holds every kind of every group and picks the one for a document by its `kind`, so it fits a file of several documents of any group. The schema of the user file ([CLI_CONFIG](CLI_CONFIG.md)) is `user-config.schema.json`.

* They are derived from the Go types by `tools/genschema`, which reads the same `yaml` tags the decoder does, so a key and a nesting cannot differ. Descriptions are the Go comments. The allowed values of a field are built from the constants the rules check, in the tool's `hints.go`.
* A schema checks the shape of one document: its keys, types, allowed values and the envelope. It does not check what only the set can, such as a ref that resolves or a unique name, nor the rules that depend on other fields; `gero config validate` does.
* Regenerate with `go run ./tools/genschema` from the repository root. A test fails when the committed files are stale.
* To use one, point the editor's YAML support at the file. The files in `config/` start with a comment the YAML language server reads, for the combined schema on the `main` branch:

  ```yaml
  # yaml-language-server: $schema=https://raw.githubusercontent.com/rancher/orbs-automation/main/generated/jsonschema/gero.schema.json
  ```

  A user file takes `user-config.schema.json` the same way. Other editors are wired in their own settings, and whoever wants that does it.

## Not built yet

* Cycle warnings across more than two projects.
* `gero config show --resolved`.
* `gero config validate` and `gero doctor` building the update engine and reporting its errors.
* Freezing the graph's kind and field names and moving `graph.gero` to `v1`.
* A Go test that validates every file of `config/` against the JSON Schemas.
* The `lifecycle-date` warning.
* Steps with `from: producer` and `from: central`, in `ci:ship` only.

## Open questions

None yet.
