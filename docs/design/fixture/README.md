# Fixture: the units, written out

**Status:** working fixture. The projects in the shape of [CONFIG_UNITS](../CONFIG_UNITS.md): the seven of the baseline, the frameworks team's wrangler and lasso, and examples in [`examples/`](examples/). The Go tests load it (`internal/apis/v1alpha3`, `internal/appconfig`, `internal/chain`), so it is the contract the loader meets, and it loads whole. A Holding is one document with an `at` block (a location or a list) and a `holds` block. The files at the root are the same as the real config in [`config/`](../../../config/), headers included, as of the Go module work; `examples/` is only here. A shape is written here first and synced into `config/` once it is built.

| File | Documents |
|---|---|
| `kuberlr-kubectl.yaml` | Project, Stream, Artifact |
| `shell.yaml` | Project, Stream, Artifact |
| `scc-operator.yaml` | Project, Stream, Artifact |
| `backup-restore-operator.yaml` | Project, Stream, 2 Artifacts (the image, and the chart and its CRD chart as the parts of one `helmChart`), 4 Holdings (kuberlr, wrangler 3.7 and 3.3, lasso) |
| `rancher-assets.yaml` | Project, Stream, Artifact, Holding |
| `rancher-charts.yaml` | Project (with charts' `intake`), one chart Stream of floors, one Holding of both chart URLs that is a landing, Edit, Step |
| `rancher.yaml` | Project, Stream, Artifact, 9 Holdings (build.yaml, charts branch, wrangler for each minor, lasso), Edit |
| `wrangler.yaml` | Project (managed by another team), a Stream and `gomod` Artifact for each tracked minor (v3.8, v3.7, v3.6, v3.3) |
| `lasso.yaml` | Project (managed by another team), one Stream and `gomod` Artifact for v0.2 |
| `rancher.lines.yaml` | RancherLines, as in the real config |
| `teams.yaml` | Teams, as in the real config |
| `examples/library.yaml` | a library, two services holding it in their Dockerfiles |
| `examples/monorepo.yaml` | per-package tags, an image pinned in a Dockerfile |
| `examples/gomod.yaml` | a prefix-tagged Go module held by Assets' `go.mod` with a `goBump` Edit |
| `examples/pinned.yaml` | two Go modules that go together: one Artifact pins another, a service holds one, and the pin makes a virtual Holding of the other in the same files |
| `examples/external.yaml` | a third-party SDK as an external Project, tracked by a Holding in BRO's chart values |

## The questions the tools must answer

| # | Question | Units it reads |
|---|---|---|
| 1 | What does this branch of a repo hold of each producer, and where? | Project (branch for a line), Holding |
| 2 | Is each held version stable? | Holding (`holds`, `form`), Artifact, Stream (scheme, stages) |
| 3 | Does each held version belong to its own line? | Stream (series), Holding |
| 4 | Which release of a producer should a branch hold? | Stream (scheme, lines), Holding (`accept`, `lines`) |
| 5 | Who consumes this producer? | Holdings that name its artifacts (derived) |
| 6 | Is a release complete? | Artifact (images in registries, files on the GitHub release) |
| 7 | What would shipping do? | Holding, Edit, Project (PR conventions) |
| 8 | Which line is a branch, and which branch is a line? | Project (branches), RancherLines |
| 9 | Is the config consistent? | every `refs`, names, series overlap |

## Walking the commands through the units

| Command | Needs |
|---|---|
| `repo info` | Project, Stream, Artifacts |
| `repo tag` | Stream (scheme, `requiresPrerelease`), Project (branches) |
| `repo status` | Project, Stream, and Holdings for what each consumer holds |
| `lines resolve` | RancherLines, Project (branches), Stream (series), Holdings |
| `repo images exist` | Artifacts of `kind: image`, and the registry rule by release kind |
| `ship` | Holding, Edit, Project (PR conventions, push target) |
| `config validate` | every `refs`, names, series overlap |

Every command finds what it needs. None needs a field that only exists on a Project today.
