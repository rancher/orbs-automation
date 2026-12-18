# Workflows

**Status:** draft, partly built: `WorkflowsConfig`, `gero workflows render` and `sync`, resolvers, the header and the manifest. How `gero` renders a repo's GitHub Actions workflows onto its branches, keeps them current, and finds a copy that has drifted: `WorkflowsConfig`, `gero workflows render`, `verify` and `sync`.

It is modelled on the `automation-core` branches of [backup-restore-operator](../projects/backup-restore-operator.md) and [rancher-shell](../projects/rancher-shell.md), and keeps what works there. A value kept by hand for each branch (Go, the k3s versions, the action pins, the ref of `automation-core`) falls behind the branch as Renovate and people edit it, and the next deploy moves the branch back. Here every such value comes from the graph or is resolved when rendering, so `WorkflowsConfig` holds none.

## What `gero` manages

A workflow and its logic live in one of three places:

| Where | For | How a branch gets it |
|---|---|---|
| **The workflow, on the branch** | Every workflow a branch runs: CI, head builds, the release, scans | Rendered in full from a template, onto each branch |
| **The repo's `automation-core` branch**, as composite actions | The steps shared by every branch | The rendered workflows call them, pinned to a commit |
| **The default branch only** | Workflows that GitHub runs only from the default branch: those started by a schedule or a comment (Renovate, port PRs, stale issues) | Not managed |

* **The release workflow is rendered onto the branch it releases.** Keyless signing and attestation take the workflow's source from the OIDC token, so the workflow that signs has to be on the tagged branch ([APP_CONFIG](../specs/APP_CONFIG.md#placement)).
* **The rest are rendered in full too,** not kept as reusable workflows on `automation-core` called from a rendered stub. In a template every action can be pinned by a resolver, and the repo's own actions at `automationCore`; a reusable workflow's own pins would be kept by hand, and the actions it calls would roll with `@automation-core`. Values a branch differs by are read directly, with no inputs to pass through, and the file on the branch is what runs.
* **Jobs two workflows of a branch share** are written once, in the workflow rendered for them, which takes `workflow_call`; the other calls it as `./.github/workflows/<file>`, the copy on the same commit. BRO's release workflow runs its CI this way.
* **Default-branch workflows are outside `gero`.** A copy of one on a release branch never runs.

## Where templates live

* **In the project's repo,** on the branch that holds its `gero.yaml`: `automation-core` if the repo has one, else the default branch ([APP_CONFIG](../specs/APP_CONFIG.md#placement)). The team owns its templates and changes them without a `gero` release.
* **`gero` owns the mechanics:** the names a template may read and how each is resolved, the generated header and manifest, `verify`, and the pull requests that `sync` opens. That is the split of the graph: the repo owns how something lands in it, and `gero` owns the engine ([GRAPH_AND_MECHANICS](GRAPH_AND_MECHANICS.md)).
* **A template is shared only when two repos need it,** as a feature of its own, built then ([Open questions](#open-questions)). It is then named in a `WorkflowsConfig` the way a repo's own is. Nothing is made central before a second repo needs it.

## `WorkflowsConfig`

The only kind a repo's `gero.yaml` may hold, in the group `config.gero/v1alpha3` ([APP_CONFIG](../specs/APP_CONFIG.md)). It says which template goes to which lines, and nothing else.

BRO's prototype keeps a config for each branch. As one document:

```yaml
apiVersion: config.gero/v1alpha3
kind: WorkflowsConfig
name: backup-restore-operator
spec:
  workflows:
    - {template: templates/ci.yaml.tmpl}
    - {template: templates/release.yaml.tmpl}
    - {template: templates/head-builds.yaml.tmpl}
    - {template: templates/fossa.yml.tmpl}
```

* **It names no `gero` version.** The templates are the repo's, the `gero` that renders is whichever runs `sync`, and the `gero` a rendered workflow installs is resolved when rendering, as every other value is ([What a template reads](#what-a-template-reads)).
* **`workflows`** is a list of entries, each with:
  * `template`: the path of the template on the branch that holds `gero.yaml`.
  * `path`: where the rendered file goes on the target branch. With none, `.github/workflows/` and the template's file name without `.tmpl`.
  * `lines`: `since` and `until`, a range of the Project's lines, as a Holding and an Edit's steps take them. An entry with no `lines` goes to every target branch.
* **`manifest`**: `false` to render no [manifest](#the-manifest) on the target branches. With none, it is rendered.
* **The target branches** are the branches of the Project's lines (`branches.lines`) that are not past their end of life. An ended line's branch is left as it is. A new line is a new branch in the Project and needs no change here, so an entry with an open range reaches it.
* **A path whose workflow GitHub reads from the default branch must be rendered onto the default branch.** GitHub starts a workflow on `schedule`, `workflow_run`, `issues`, `issue_comment`, `repository_dispatch` and the other events its docs mark so only from the copy on the default branch, and shows the Run workflow button of a `workflow_dispatch` one only when the default branch has it; the button then runs the copy on the branch chosen ([GitHub: events that trigger workflows](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows)). A `push`, `pull_request` or tag workflow runs from its own branch's copy, so it may go to any lines. The check is on the path, not the entry: two entries that write one path for different lines, such as a `workflow_dispatch` workflow in two flavours, need only one of them to reach the default branch's line, as the button then runs the flavour of the branch chosen. `gero` refuses a path that a template on one of these events writes when no entry writes it for the default branch's line, so the file is never rendered where it cannot start.
* **Two entries may write one path** only for lines that do not overlap. A template that changes shape over time is two templates:

  ```yaml
      - {template: templates/release-goreleaser.yaml.tmpl, path: .github/workflows/release.yaml, lines: {since: v2.14}}
      - {template: templates/release-legacy.yaml.tmpl,     path: .github/workflows/release.yaml, lines: {until: v2.13}}
  ```

* **Not in it:** the branch names, the Go version, the k3s versions, the action pins, the ref of `automation-core` and a description. Each comes from the graph or from a resolve, below.

## Template syntax

A template is the workflow file as written, with placeholders in `<% %>`. A placeholder is the same as in every text `gero` fills: a head, then modifiers after a pipe, applied left to right, from a closed set ([`internal/platform/templates`](../../internal/platform/templates/templates.go)). The head is a name, or in a workflow template a resolver and its input:

```
<% head [| modifier[:arg]]... %>
head = name              a value of the target: line, branch, goMinor, automationCore, …
     | resolver:input    a value asked of the host: action:, k3s:
input = literal | $name
```

```yaml
jobs:
  lint:
    runs-on: ubuntu-latest
    container:
      image: ghcr.io/rancher/ci-image/go<% goMinor %>
    steps:
      - uses: <% action:actions/checkout@v7 %>
      - uses: rancher/backup-restore-operator/actions/sync-bin-deps@<% automationCore %>
  test:
    strategy:
      matrix:
        k3s:
          - '<% k3s:$k8sMin|replaceall:+=- %>'
          - '<% k3s:$k8sMax|replaceall:+=- %>'
```

* **`<% %>` collides with nothing a workflow holds:** not GitHub's `${{ }}`, not a YAML flow map, not bash's `[[ ]]`, `${x%y}` or heredocs. A value that starts with a placeholder is still valid YAML unquoted, so an editor can read a template. Spaces inside are optional: `<%line%>` is `<% line %>`. `<%%` is a literal `<%`.
* **One syntax everywhere.** `<% %>` is the syntax of every text `gero` fills, in config and in templates. A user's own file may still hold a `branchPrefix` in the older `{name}` syntax: it is read as `<% name %>`, with a warning, since the file is not `gero`'s to rewrite ([CLI_CONFIG](../specs/CLI_CONFIG.md)).
* **No conditions, loops or function calls.** A template differs between branches only through the names it reads. A text that needs logic belongs in a script or an action on `automation-core`.
* **`gero` transforms only placeholders.** Everything outside `<% %>` is written as it is, `uses:` lines included: `uses: actions/checkout@v7` stays `@v7`. `gero` may read the workflow to refuse one, as it does a default-branch workflow that would not reach the default branch, but it never rewrites what the template says in GitHub's own syntax.
* **Modifiers are pure:** each respells the value before it from that value alone, with nothing asked of the host ([CONFIG_SCHEMA](CONFIG_SCHEMA.md)).
* **A resolver asks the host,** written `resolver:input`, and the modifiers after it respell what it resolved. Resolvers are a closed set, and only workflow templates have them:
  * `action:<owner>/<repo>[/path]@<accepts>` is the action pinned to the newest stable release `accepts` takes, with the release as a note: `uses: <% action:actions/checkout@v7 %>` writes `uses: actions/checkout@<sha> # v7.0.1`, the form Renovate reads.
  * `k3s:<minor>` is the newest stable k3s release of a Kubernetes minor, such as `v1.35.12+k3s1`. k3s publishes it as the image `v1.35.12-k3s1`, which `<% k3s:$k8sMin|replaceall:+=- %>` writes; `imagetag` writes the OCI convention, `v1.35.12_k3s1`.
* **A resolver's input is a literal, unless it is a `$name`:** `k3s:1.34` asks for 1.34, and `k3s:$k8sMin` for the line's lowest minor. The input is a whole literal or one name, never a mix of the two. Each resolver checks the value it gets, wherever it came from, and an input that is a name without its `$` is an error that says to write it.
* **The repo's own actions are written as the repo wants them:** `@<% automationCore %>` pins them to the commit the render is made from, when the upstream has it, with the branch it tracks as a note, and `@automation-core` rolls with the branch. `uses: rancher/backup-restore-operator/actions/sync-bin-deps@<% automationCore %>` writes `uses: rancher/backup-restore-operator/actions/sync-bin-deps@<sha> # tracking automation-core`, so a reader of the file sees where the commit comes from.
* **A value that turns a version or a branch into a commit carries a note,** and the value itself is written bare, so a note never lands inside a quoted string. Where it goes depends on the field the value is written in:
  * **In a field on one line,** the note is a comment at the end of that line, after any quote: `ref: '<% automationCore %>'` writes `ref: '<sha>' # tracking automation-core`. Two notes on one line are joined with `; `.
  * **In a block scalar,** such as a `run: |` script, an end-of-line comment would be part of the script. The note is a comment line above the line that opens the block, at its indent, naming the value it explains: `# <sha>: tracking automation-core` above `run: |`. A block with several notes gets a line for each, in order, once.
  * Modifiers respell the value, not its note.
* **A template is checked when the config is validated:** its placeholders parse, and it reads only the names below.
* **The rendered file is parsed as YAML** before it is written.
* **Every value is safe as a bare YAML value,** so a forgotten quote cannot turn the version `1.20` into the number `1.2`.

## What a template reads

The names a template may read are a closed set, kept with the other places' names ([`names.go`](../../internal/platform/templates/names.go)), and an unknown one is an error when the config is validated.

| Name | Value | From |
|---|---|---|
| `project`, `repo` | The project and its `owner/name` | `Project` |
| `line`, `branch` | The target line and branch | `Project.branches.lines` |
| `series`, `major`, `minor` | The series the project's Stream has for the line | `Stream` |
| `k8sMin`, `k8sMax` | The line's Kubernetes range, such as `1.35` | `RancherLines` |
| `goToolchain`, `goMinor` | The toolchain the target branch pins, such as `go1.25.3`, and its minor, `1.25` | The branch's `go.mod` |
| `automationCore` | The commit of `automation-core` the render is made from, when the upstream's branch holds it, noted `tracking <branch>` with that branch; else the branch's name, `automation-core`, with no note, so a rendered ref always resolves | The branch that holds `gero.yaml` |
| `geroVersion` | The newest stable release of `gero`, for a workflow that installs it | Resolved when rendering |

| Resolver | Input | Value |
|---|---|---|
| `action` | An action and the version it accepts, such as `actions/checkout@v7` | The action at the commit of its newest stable release that the version takes, noted with the release |
| `k3s` | A Kubernetes minor, such as `1.34` or `$k8sMin` | The newest stable k3s release of that minor, from the k3s Streams |

* **A value that can fall behind is resolved when a pull request is built,** never stored: what is newest then is what is written. That is every resolver, `automationCore` and `geroVersion`.
* **Stable releases only.**
* **The repo's own actions are pinned to a commit,** not to the `automation-core` branch. A change made once on `automation-core` still reaches every branch, through the pull request of the next `sync`, and a bad push to `automation-core` reaches none until that is merged.

## Renovate

`gero` manages the values it resolves, and Renovate may change them too: it runs on the repos, and `gero` does not turn it off. `gero` adapts:

* **A value newer than the one `gero` rendered is not drift.** `verify` accepts it in a place `gero` resolves (a resolver, `automationCore`, `geroVersion`), and reports every other change.
* **`sync` never moves a value back.** It writes the newer of what it resolves and what the branch holds.
* **A change Renovate makes elsewhere in a rendered file is drift,** as any hand edit is.

## The rendered file

* **It starts with a short generated header:** that `gero` generated it, from which template, that Renovate PRs updating its versions and pins are allowed and expected ([Renovate](#renovate)), and that its logic and structure are changed in the template, not in the file. With the manifest on, the header points to it, and the rest of what made the file is recorded there, not in each file ([APP_CONFIG](../specs/APP_CONFIG.md#placement)):

  ```yaml
  # Generated by gero from templates/ci.yaml.tmpl.
  # Renovate PRs that update versions and pins here are allowed and expected.
  # Do not change the workflow's logic or structure here: change the template
  # and render it again.
  # See .github/workflows/GERO.md for what made it.
  ```

* **Rendering the same template with the same values gives the same bytes,** so `verify` can render again and compare. Nothing rendered holds the time.

## The manifest

`.github/workflows/GERO.md`, beside the files it describes, on every target branch, unless the `WorkflowsConfig` sets `manifest: false`. GitHub runs only the `.yml` and `.yaml` files of the directory, so it is never taken for a workflow.

* **It is for people.** A reviewer of a `sync` pull request, or anyone reading the branch, sees what made each file and why a value moved. `verify` does not read it; a lock file that a command reads would be YAML, of its own.
* **It records as much as helps explain the files:**
  * the `gero` that rendered them;
  * the project, the line and the branch. Not the branch's commit, which moves with every commit to the branch: what was read of it, the `go.mod` toolchain, is under the values resolved;
  * where `gero.yaml` and the templates came from: the branch and its commit, which is `automationCore`;
  * the central config: the bundle release, or the directory;
  * each file: its path, its template, the template's blob at that commit, and the SHA-256 of what was rendered;
  * each value resolved: every name a template read, and every resolver as written with its input's value, an action with the release and commit it was pinned to.
* **It is rewritten as a lock file is:** only when what it describes changes, a rendered file, a file added or removed, a name's value or a value resolved. What rendered them, a newer `gero`, a new commit of `automation-core` or a new bundle, is no reason alone: a render that makes the same files leaves the branch's manifest as it is, so what it names is what last changed them.
* **It lists every file `gero` owns on the branch,** with a header comment that it is generated and not edited by hand.

```markdown
<!-- Generated by gero. Do not edit: gero rewrites it when what it lists changes. -->
# Workflows rendered by gero

[gero](https://github.com/rancher/orbs-automation) renders the workflows below from templates. Change a template, not the file it renders.

| | |
|---|---|
| gero | v0.9.2 |
| Project | backup-restore-operator (rancher/backup-restore-operator) |
| Line | v2.15 |
| Branch | release/v11.x |
| Templates | gero.yaml of automation-core at `6c358b4…` |
| Central config | bundle v2026.12.3 |

## Files

| File | Template | Template blob | SHA-256 |
|---|---|---|---|
| `.github/workflows/ci.yaml` | `templates/ci.yaml.tmpl` | `2a5a68a…` | `e2000af…` |

## Values

| Name | Value |
|---|---|
| `goMinor` | `1.27` |
| `k8sMin` | `1.34` |

## Resolved

| What | Resolved to |
|---|---|
| `action:actions/checkout@v7` | v7.0.1 at `3d3c42e…` |
| `k3s:$k8sMin` (1.34) | `v1.34.13+k3s1` |
| The Go toolchain of the branch's go.mod | `go1.27.5` |
```

* **The central config is named, never its path:** a bundle release, the bundle built into `gero`, a bundle file, or a local directory. A path differs from machine to machine, and is no one else's business.

## Commands

| Command | Does |
|---|---|
| `gero workflows render [project] <line>` | Renders the templates for one line or branch into the clone, or a directory with `--out`, with no pull request. For working on templates |
| `gero workflows verify` | Renders each target branch again with the values its files hold, and exits 3 when a file differs in anything but a newer resolved value ([CLI_FRAMEWORK](../specs/CLI_FRAMEWORK.md)) |
| `gero workflows sync [project] [line]` | Resolves, renders and opens one pull request for each target branch whose files would change, or for the one line or branch named, taking its arguments as `render` does |

* **They read the repo's clone,** found as every command finds a repo ([CLI_CONFIG](../specs/CLI_CONFIG.md)): `gero.yaml` and the templates from the upstream's `automation-core` (or default) branch, and each target branch's files from the upstream's branch.
* **`render --config-ref <rev>` and `sync --config-ref <rev>` read `gero.yaml` and the templates from a commit of the clone instead,** not fetched: a local branch with a template change, `HEAD`, a fork's branch. The two always come from one tree, as `gero.yaml` names the templates by their paths in it.
* **`automationCore` is a commit only when the upstream has it.** The upstream's `automation-core` (or default) branch is fetched, and a commit it holds, such as an older one, is what `automationCore` is. A commit only the clone or a fork has is not: `automationCore` is then the branch's name, `automation-core`, so every rendered ref resolves on the host, to the upstream's actions, and `render` and the `sync` pull request say so. Such a `sync` pull request works once the upstream's `automation-core` holds the change, so the pull requests to the release branches can be opened beside the one to `automation-core`; the next `sync` pins them to a commit. The target branch is still the upstream's. No setting or environment variable gives a default, as the commit to test differs from repo to repo.
* **`sync` is a proposal, on the conveyor `gero ship` and `gero repo sync` use.** One pull request for each branch, found again by its marker, superseded and refreshed as those are, with the preview as its dry run ([PUSH_TO_REPO](../specs/PUSH_TO_REPO.md)). It runs on a workstation and in CI as the bot.
* **A `sync` pull request writes every rendered file and the manifest in one commit,** and its body lists the files it changes. A branch whose files already match what `sync` renders gets none.
* **`sync` leaves in place a file that the branch's manifest lists and no entry writes any more,** such as a template dropped from `gero.yaml`, or one whose `lines` no longer reach the branch, and its pull request names each as no longer rendered, for a reviewer to remove.
* **A scheduled `sync` in CI keeps the branches current,** so a new action release reaches every branch as reviewed pull requests.
* **It acts only on a repo whose project the active team owns** ([CLI_FRAMEWORK](../specs/CLI_FRAMEWORK.md)).

## Out of scope

* **Removing dead copies of default-branch workflows** from release branches. Worth doing; a thread of its own.
* **Syncing files that are not workflows,** such as a `renovate.json` on every branch. That belongs with making a new line's branches ([IMPLEMENTATION](../IMPLEMENTATION.md): "branch for X"), not here.

## Open questions

* **An escape hatch for one branch:** a value a branch needs that the graph does not give. None until a real case needs it.
* **The images a project publishes as names:** a project may publish several, so a name for each, or none until a template needs one.
* **What `verify` needs to tell a newer resolved value from a hand edit:** whether rendering again with the values a file holds is enough, or it needs the values `gero` resolved, or where each was written, kept in a YAML lock file beside the manifest.
* **Whether `sync` deletes a file it no longer renders in its pull request,** read from a YAML lock file rather than the manifest, which is for people.
* **Shared templates,** built as a feature of their own when two repos share one: whether they ship in a bundle of their own beside the config bundle, so each is picked by its own rule, and whether a repo asks for a minimum release of them, as the config bundle is picked, or an exact one. A `WorkflowsConfig` field that says which comes with that feature.
* **How often the scheduled `sync` runs,** and whether it waits for a release to age before taking it, as Renovate's `minimumReleaseAge` does.
