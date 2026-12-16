# Workflows

**Status:** draft, not built. How `gero` renders a repo's GitHub Actions workflows onto its branches, keeps them current, and finds a copy that has drifted: `WorkflowsConfig`, `gero workflows render`, `verify` and `sync`.

It is modelled on the `automation-core` branches of [backup-restore-operator](../projects/backup-restore-operator.md) and [rancher-shell](../projects/rancher-shell.md), and keeps what works there. A value kept by hand for each branch (Go, the k3s versions, the action pins, the ref of `automation-core`) falls behind the branch as Renovate and people edit it, and the next deploy moves the branch back. Here every such value comes from the graph or is resolved when rendering, so `WorkflowsConfig` holds none.

## What `gero` manages

A workflow's logic lives in one of three places:

| Where | For | How a branch gets it |
|---|---|---|
| **Inline on the branch** | Workflows that sign, attest or read Vault: the release workflow above all | Rendered from a template, onto each branch |
| **The repo's `automation-core` branch**, as a reusable workflow or a composite action | Logic shared by every branch: tests, head builds, scans | A rendered stub on each branch calls it, pinned to a commit |
| **The default branch only** | Workflows that GitHub runs only from the default branch: those started by a schedule or a comment (Renovate, port PRs, stale issues) | Not managed |

* **The release workflow is rendered onto the branch it releases.** Keyless signing and attestation take the workflow's source from the OIDC token, so the workflow that signs has to be on the tagged branch ([APP_CONFIG](../specs/APP_CONFIG.md#placement)).
* **A stub is rendered too.** It is small, but it carries the pin of what it calls and the inputs that differ between branches.
* **Default-branch workflows are outside `gero`.** A copy of one on a release branch never runs.

## Where templates live

* **In the project's repo,** on the branch that holds its `gero.yaml`: `automation-core` if the repo has one, else the default branch ([APP_CONFIG](../specs/APP_CONFIG.md#placement)). The team owns its templates and changes them without a `gero` release.
* **`gero` owns the mechanics:** the names a template may read and how each is resolved, the generated header, `verify`, and the pull requests that `sync` opens. That is the split of the graph: the repo owns how something lands in it, and `gero` owns the engine ([GRAPH_AND_MECHANICS](GRAPH_AND_MECHANICS.md)).
* **A template moves into the central bundle only when two repos share it.** It is then named in a `WorkflowsConfig` the way a repo's own is. Nothing is made central before a second repo needs it.

## `WorkflowsConfig`

The only kind a repo's `gero.yaml` may hold, in the group `config.gero/v1alpha3` ([APP_CONFIG](../specs/APP_CONFIG.md)). It says which `gero` renders the templates and which template goes to which lines, and nothing else.

BRO's prototype keeps a config for each branch. As one document:

```yaml
apiVersion: config.gero/v1alpha3
kind: WorkflowsConfig
name: backup-restore-operator
spec:
  gero: {version: v0.x.y}
  workflows:
    - {template: templates/ci.yaml.tmpl}
    - {template: templates/release.yaml.tmpl}
    - {template: templates/head-builds.yaml.tmpl}
    - {template: templates/fossa.yml.tmpl}
```

* **`gero.version`** is the release of `gero` that renders the templates, and so the names they may read. ([Leaning](../README.md#spec-status): it is also the `gero` a rendered workflow installs when it runs `gero`, such as `ci:ship`.)
* **`workflows`** is a list of entries, each with:
  * `template`: the path of the template on the branch that holds `gero.yaml`.
  * `path`: where the rendered file goes on the target branch. With none, `.github/workflows/` and the template's file name without `.tmpl`.
  * `lines`: `since` and `until`, a range of the Project's lines, as a Holding and an Edit's steps take them. An entry with no `lines` goes to every target branch.
* **The target branches** are the branches of the Project's lines (`branches.lines`) ([leaning](../README.md#spec-status): every line not past its end of life). A new line is a new branch in the Project and needs no change here, so an entry with an open range reaches it.
* **Two entries may write one path** only for lines that do not overlap. A template that changes shape over time is two templates:

  ```yaml
      - {template: templates/release-goreleaser.yaml.tmpl, path: .github/workflows/release.yaml, lines: {since: v2.14}}
      - {template: templates/release-legacy.yaml.tmpl,     path: .github/workflows/release.yaml, lines: {until: v2.13}}
  ```

* **Not in it:** the branch names, the Go version, the k3s versions, the action pins, the ref of `automation-core` and a description. Each comes from the graph or from a resolve, below.

## What a template reads

The names a template may read are a closed set, and an unknown one is an error when the config is validated, as for every text `gero` fills ([UPDATE_ENGINE](UPDATE_ENGINE.md)).

| Name | Value | From |
|---|---|---|
| Project, repo, branch, line, series | The target branch and what the graph says of it | `Project`, `Stream` |
| Images and other artifacts | The names a release of the project publishes | `Artifact` |
| Kubernetes range | The line's `min` and `max` | `RancherLines` |
| k3s versions | The newest stable k3s release of a Kubernetes minor of the range ([leaning](../README.md#spec-status): the range's `min` and `max`, the two BRO tests on) | The k3s Streams, resolved when rendering |
| Go | The version the target branch pins, and its minor for an image tag | The branch's `go.mod`, as `{goToolchain}` |
| An action | `owner/repo@<sha> # <version>`: the newest stable release of an action the template names | The action's repo, resolved when rendering |
| The repo's own workflows and actions | The commit of `automation-core` the render was made from | The branch that holds `gero.yaml` |
| `gero` | The version to install | `gero.version` |

* **A value that can fall behind is resolved when a pull request is built,** never stored: what is newest then is what is written.
* **Stable releases only.**
* **The repo's own reusable workflows and actions are pinned to a commit,** not to the `automation-core` branch. A change made once on `automation-core` still reaches every branch, through the pull request of the next `sync`, and a bad push to `automation-core` reaches none until that is merged.

## Renovate

`gero` manages the values it resolves, and Renovate may change them too: it runs on the repos, and `gero` does not turn it off. `gero` adapts:

* **A value newer than the one `gero` rendered is not drift.** `verify` accepts it in a place `gero` resolves, and reports every other change.
* **`sync` never moves a value back.** It writes the newer of what it resolves and what the branch holds.
* **A change Renovate makes elsewhere in a rendered file is drift,** as any hand edit is.

## The rendered file

* **It starts with a generated header** saying it is generated, from which template and commit, by which `gero`, with a hash of its content ([APP_CONFIG](../specs/APP_CONFIG.md#placement)).
* **Rendering the same template with the same values gives the same bytes,** so `verify` can render again and compare.

## Commands

| Command | Does |
|---|---|
| `gero workflows render` | Renders the templates for one branch into a directory, with no git and no pull request. For working on templates |
| `gero workflows verify` | Renders each target branch again with the values its files hold, and exits 3 when a file differs in anything but a newer resolved value ([CLI_FRAMEWORK](../specs/CLI_FRAMEWORK.md)) |
| `gero workflows sync` | Resolves, renders and opens one pull request for each target branch whose files would change |

* **`sync` is a proposal, on the conveyor `gero ship` and `gero repo sync` use.** One pull request for each branch, found again by its marker, superseded and refreshed as those are, with the preview as its dry run ([PUSH_TO_REPO](../specs/PUSH_TO_REPO.md)). It runs on a workstation and in CI as the bot.
* **A scheduled `sync` in CI keeps the branches current,** so a new action release reaches every branch as reviewed pull requests.
* **It acts only on a repo whose project the active team owns** ([CLI_FRAMEWORK](../specs/CLI_FRAMEWORK.md)).

## Out of scope

* **Removing dead copies of default-branch workflows** from release branches. Worth doing; a thread of its own.
* **Syncing files that are not workflows,** such as a `renovate.json` on every branch. That belongs with making a new line's branches ([IMPLEMENTATION](../IMPLEMENTATION.md): "branch for X"), not here.

## Open questions

* **An escape hatch for one branch:** a value a branch needs that the graph does not give. None until a real case needs it.
* **The template syntax.** BRO's templates use names and functions (`jsonArray`, `actionRef`) and no conditions or loops. Whether that is Go's `text/template` with `[[ ]]`, as the prototype has, or the `{name|modifier}` texts of `internal/platform/templates`, is decided with the code.
* **What the header records,** so that `verify` can tell a newer resolved value from a hand edit: the values it resolved, or where each was written.
* **How often the scheduled `sync` runs,** and whether it waits for a release to age before taking it, as Renovate's `minimumReleaseAge` does.
