# Chain Model

**Status:** implemented. The resolved model that commands and `ship` read, in `internal/chain`, built from the documents of [CONFIG_SCHEMA](CONFIG_SCHEMA.md). Where it sits is in [LAYERS](LAYERS.md).

## Why a package of its own

The kinds are small documents joined by `refs`: a Project does not know its Streams, a Stream does not know its Artifacts, a Holding is found by a project and an artifact. A command asks across them: which branch is line v2.15 of this project on, which line does this tag belong to, which images must exist, who holds a release of this project. No one document can answer, and the types in `internal/apis` stay data with their own rules, so the answers are given by a graph built once.

* Built from an `appconfig.Config` that already passed every rule, so it does not validate and never fails to build
* Read-only: nothing in it changes after `Build`
* Domain layer: it imports `apis`, `appconfig` and `platform`, and nothing of `cli` or `ui`
* Each type wraps its document (`Doc`) and adds links and answers; a command never needs to walk `refs` by name
* Only this package reads a `Doc`: lint refuses it anywhere else, tests included, so a command asks the type, and a missing answer is added here

## Shape

| Type | Holds | Answers |
|---|---|---|
| `Graph` | every Project, the lines, every Holding | a Project by name, by `owner/name` slug, or by a clone's remotes; every holding; the lines in order; a line by its id, `Line(id)` |
| `Project` | the Project document, its Streams, the Holdings it makes and the Holdings made of it | `ManagedBy`, `Owned(team)`, `Shared`, `Named(key)`, `DefaultBranch`, `Branch(line)`, `BranchOfLine(line, stage)`, `LineOfBranch(branch)`, `ResolveLineOrBranch(text)`, `ReleaseBranches`, `ReleaseTargets`, `ReleaseTargetsOf(line)`, `ListsLine(line)`, `LineID(line)`, `StreamListsLine(line)`, `LinesInTags`, `SeriesOf(line)`, `OnlyStream`, `StreamOf(tag)`, `ReleaseVersion(tag)`, `DestinationHoldings(line)`, `RoutesFrom`, `RoutesInto`, `Held`, `Sourced`, `FloorOf(line)`, `HelmChartIntake(line)`, `ReleaseTagParts(tag)` |
| `Stream` | the Stream document, its Project and Artifacts | `LineOf(tag)`, `Series(line)`, `Floor(line)`, `Stages`, `Serves(line)`, `TagMatches(tag)`, `HasRelease(value)`, `BareTag(tag)`, `Version(tag)` |
| `Artifact` | the Artifact document and its Stream; a part of one with parts is an Artifact of its own, named `artifact/part` | `Registries(stable)`, `AppliesTo(line)`, `Ranged`, `FileName` |
| `Holding` | the Holding document, its holder and producer Projects, its Artifact or `from` | `AppliesTo(line)`, `HoldsLine(line)`, `Kind`, `Stage`, `Form`, `AcceptsAll`, `Locations`, `ArtifactAt(location)`, `Landing`, `Edits` |
| `Route` | the release holdings one consumer has of one stream of a producer, as `chain.Route{Producer, Consumer, Stream, Holdings}` | `AppliesTo(line)`, `Edits` |
| `Edit` | the Edit document, the Holdings it follows and the Steps it may use | `Steps(line)`, each `uses` replaced by the used Step's steps; `Strategy`, `With` |

## Answers, and where each came from

The rules the graph applies, each in `internal/chain`.

| Answer | Rule |
|---|---|
| `Project.ManagedBy` | the team ids of `managedBy` as written, one or several; none when unset, and none for an external repo |
| `Project.Owned(team)` | `managedBy` is or lists the team id given, which is the active team of the CLI settings ([CLI_CONFIG](../specs/CLI_CONFIG.md)); never for `shared`, for an unset `managedBy` or for an external repo |
| `Project.Shared` | `managedBy` is `shared`: no team owns it and every team may ship into it |
| `Project.Branch(line)` | the line's branch as written; omitted gives the default branch (and says so), `""` gives none yet, a stage map gives a branch for each stage |
| `Project.BranchOfLine(line, stage)` | the same, for a line id written with or without `v`, any case; a `single` layout gives the default branch for every line; a stage picks from the stage map |
| `Project.LineOfBranch(branch)` | the first line whose branch (or a stage's branch) is the branch |
| `Project.ReleaseBranches` | the default branch for `single`, else the distinct branches of the lines, in order |
| `Project.ResolveLineOrBranch(text)` | what a person typed to say where a release is made: a line, with or without the `v`, or a release branch of the project. It gives the branch and the line the branch is of. A line must be one the project lists or one a stream gives a series; text that is neither, or a line with no branch yet, is an error naming the lines the project has |
| `Project.ReleaseTargets` | the release branches of the project, as `chain.ReleaseTarget{Line, Series, Stage, Branch, IsDefault}`: a row for each listed line, and for each stage of a line that has a branch for each. A `single` layout has the one branch, with a row for each line its streams list, or one row of no line when they list none |
| `Project.ReleaseTargetsOf(line)` | the rows of `ReleaseTargets` for one line, written with or without the `v`, in any case |
| `Project.SeriesOf(line)` | the series the first stream that gives the line one writes for it |
| `Graph.Line(id)` | the line of the lines document the id names, with or without the `v`, in any case |
| `Project.LineID(line)` | the id the project lists the line under, for a line typed with or without the `v`, in any case; none when it does not list it. Like `ListsLine` it knows only the lines listed for branches |
| `Project.LinesInTags` | a `single` layout with a stream that lists lines: the project finds its lines in its tags, and `ReleaseTargets` has a row for each |
| `Project.ListsLine(line)` | the project lists the line itself for its branches. A `single` layout lists none, though `BranchOfLine` answers for every line |
| `Project.StreamListsLine(line)` | a stream of the project lists the line itself, which a `universal` stream does not |
| `Project.OnlyStream` | the project's one stream; an error wrapping `ErrNoStream` or `ErrSeveralStreams` when it has none or more than one |
| `Project.StreamOf(tag)`, `Project.ReleaseVersion(tag)` | the first stream whose pattern the tag matches and none of whose excludes it matches (two streams of a project whose patterns could both match a tag are a `streams-overlap` warning); the version of the release, which is the tag without that stream's prefix and without a leading `v`, or the tag without its `v` when no stream matches |
| `Project.RoutesFrom`, `Project.RoutesInto` | the release holdings made of the project, or that it has, grouped into a route for each project at the other end and each stream of the artifact, in the order the holdings are read. A commit or a branch holding is no route. The update engine wraps each route with what it needs to run it and leaves out one whose holdings cannot be used |
| `Route.AppliesTo(line)`, `Route.Edits` | one of the holdings is for the line (`Holding.AppliesTo`); the edits that follow the holdings, each once, in the order read (`chain.EditsOf` is the same for any holdings) |
| `Project.Named(key)` | the key is the project's config name, its `owner/name` slug or one of its aliases, whatever the case. The rules for names make these unique, so it agrees with how `Graph.Project` finds a project |
| `Project.DestinationHoldings(line)` | the holdings of a release of the project in the final destination that are for the line |
| `Stream.HasRelease(value)` | the value is a tag of the stream, or a tag without the prefix a Go module goes without |
| `Stream.BareTag(tag)`, `Stream.Version(tag)` | the tag without the prefix its pattern puts before the version, and that without a leading `v`. `chain.BareTag(pattern, tag)` and `chain.Version(pattern, tag)` are the same for a pattern alone |
| `Stream.Series(line)` | the series written for the line; there is none for `calverLineStage`, whose tag carries the line |
| `Stream.Floor(line)` | the floor written for the line of a `chartVersion` stream, the chart major of the line |
| `Project.FloorOf(line)`, `Project.HelmChartIntake(line)` | the floor a chart stream of the project gives a line; where its branch block of the line keeps a `helmChart`'s base |
| `Project.ReleaseTagParts(tag)` | a tag's prefix and the tag without it, by the pattern of the stream it is of |
| `Holding.Landing`, `Holding.ArtifactAt(location)` | the pattern of the holding's landing, empty for none; the part held at a location of a Holding of a whole Artifact with parts, else its Artifact |
| `Artifact.FileName` | the name template of a release's file: a `helmChart`'s `file`, else a file's `name` |
| `Stream.LineOf(tag)` | the line whose series holds the tag, by the scheme's grammar; for a chart version, the line whose floor is its major; a `universal` stream has no line of its own; a calver tag names it |
| `Stream.Stages` | the stages written, else the scheme's: `calverLineStage` gives `dev` (a prerelease) and `stable`, `chartVersion` takes the branch layout's stages, `semver` gives none |
| `Stream.Serves(line)` | `universal`, or the line is one of the stream's lines |
| `Artifact.Registries(stable)` | the registries written, else Docker Hub and Prime staging, and Prime production for a stable ([CONFIG_UNITS](CONFIG_UNITS.md), registries are code) |
| `Artifact.AppliesTo(line)` | the artifact's `lines` range holds the line; a line that does not read as one counts as in range |
| `Artifact.Pins` and `Artifact.PinnedBy` | the Artifacts this one pins, as written in `refs.pins`, and the ones that pin it; an edge of the graph between Artifacts, and none when no Artifact pins ([CONFIG_UNITS](CONFIG_UNITS.md#o12-how-do-two-packages-say-their-versions-go-together)) |
| `Holding.Virtual`, `Holding.PinnedBy` | a virtual Holding is the one a pin makes in a consumer: the pinned Artifact, the files and lines of the Holding it comes from (`PinnedBy`), and no document of its own |
| `Holding.Pinned` | the virtual Holdings of the pinned Artifacts of a Holding, which a run that ships its Artifact writes beside it, and which follow its Edits |
| `Holding.HoldsLine(line)` | the holding's own `holds.lines` range holds the line, which is narrower than `AppliesTo` |
| `Holding.Stage`, `Holding.Form`, `Holding.AcceptsAll` | the stage and the form as written, and whether `holds.accept` is `all`, so that a prerelease is taken too |
| `Holding.Locations` | the places the holding is looked for, in the order written, as `chain.Location{File, Key, Format}` with `AppliesTo(line)` for the lines the file exists for. File and Key are templates, rendered by the update engine |
| `Artifact.Ranged` | the artifact's `lines` range is set, so it is for some lines only |
| `Holding.AppliesTo(line)` | the holding's `holds.lines` range holds the line, and the line is one the holder and the producer both list |
| `Edit.Steps(line)` | the pre and post steps whose `since` and `until` hold the line, as `chain.Step` (the graph's own type, so `bump` and `steprun` do not import the API version); a `uses` step is the used Step's steps, each carrying the inputs the `uses` gives (`Given`), and in the `uses`' range when it has none of its own |
| `Line.PhaseAt` | in `apis/lines`, shared by every version |

A virtual Holding is built with the graph, from each Holding of a pinning Artifact and each Artifact it pins, so a route, a target, a check and the validation of overlaps see it as a Holding like any other: it is a route out of the pinned Artifact's project, and `RoutesFrom` lists it. What is not worked out from the config is the release it holds: that is the version in the pinning release's file, read when a run ships ([UPDATE_ENGINE](UPDATE_ENGINE.md#a-release-that-pins-another)).

No answer is stored in the config that can be worked out from it. There is no implicit image: an Artifact is written for each thing a release produces.

## What is not here

* Writing a holding (render its form, put it at its place) is the update engine's, which reads this graph
* A named strategy of an Edit (`goBump`, `chartsReleaseEntry`) is code the engine runs; the graph only names it
* Validation: the engine of [CONFIG_ENGINE](CONFIG_ENGINE.md) did it before the graph was built

## One adapter

`chain` is the only domain package that reads a version of the API. The names the domain uses (layouts, what a holding holds, `accept`, registry roles) are `chain` constants; the scheme and stage names belong to `tagscheme` and `calver`; and `names_test.go` checks each is the name the config accepts. A new version changes `appconfig`, `chain` and `chainload`. The `oneversion` rule in `.golangci.yml` denies `apis/v1alpha3` anywhere else, except in tests. What every version shares, such as a line and its dates, is in `apis/lines`.

## The graph as nodes and edges

The config is a network: the documents are nodes, and a `refs` name is a foreign key from one to another. The kinds play three roles. **Structural** kinds are the things: a Project, which is a repository, and an Artifact, which is what a release produces. **Relationship** kinds join things and carry the state of the join: a Holding joins a holder to a producer, a Stream joins a project's lines to its tags, and an Edit joins the mechanics to a Holding. **Metadata** kinds are joined by nothing; others read them: RancherLines, Teams and Step. A role is the main job of a kind, not of each of its fields: a Project carries a join of its own, `branches.lines`, from a line to a branch. The graph reads them so, with typed edges and the queries a graph has, not one hand-walked grouping for each command.

Read as a relational database, the entities are the tables, a Holding is the junction table, and the graph is the join across them. `gero config resolve graph er` draws those tables and how they relate, before any data ([CONFIG_GRAPH](../specs/CONFIG_GRAPH.md#er)): the place to start for a reader new to the model.

* **A node is named `kind:name`**: `project:rancher`, `artifact:lasso`, `holding:rancher-wrangler`, `edit:go-bump`. The prefix keeps a Project and an Artifact of one name apart, and a name reads the same in a finding, a test and a diagram.
* **An edge is one of three kinds**, each with the document it was made from as its payload:

| Kind | From, to | Payload | Made by |
|---|---|---|---|
| `holds` | holder Project, producer Project | the Holding | every Holding, whatever it holds, and each virtual Holding a pin makes |
| `pins` | pinning Artifact, pinned Artifact | none | `refs.pins` |
| `follows` | Edit, Holding | the Edit | `refs.holding` of an Edit, and the virtual Holdings of the pins of those Holdings |

* **Membership is not an edge, and the line is the key the joins meet on.** A Stream of a Project and an Artifact of a Stream stay parent links (`Stream.Project`, `Artifact.Stream`): they say what a thing is part of, and no question of the config is asked by walking them as a path. A release reaches a branch through a join on the line: the Stream gives the line of a tag, `branches.lines` the branch of the line, and a Holding applies to a line that both its ends have. The line, from RancherLines, is the value they share.
* **A virtual Holding is a derived edge**, built with the graph, and is returned beside the written ones with `Holding.Virtual` set. A caller that wants only what the documents say filters on it.
* **`Graph.Edges(kinds...)`** returns the edges of those kinds, or all of them: the `holds` edges first, the Holdings written in the order read and then the virtual ones, then `pins` by Project and its Artifacts, then `follows` by Edit in the order read, so the same config always gives the same edges. It builds no index of its own: it reads the links `Build` already made. `Graph.Cycles(kind)`, `Graph.Reachable(from, kinds...)` and `Graph.Path(from, to, kinds...)` ask the queries below of those edges.
* **`Route` is a grouping of `holds` edges**: the release holdings one consumer has of one stream of a producer. `RoutesFrom` and `RoutesInto` are that grouping and agree with `Edges(holds)`.

### Queries

The queries are not written for the config. They come from `internal/platform/graph`, a directed graph over any comparable node with a payload on each edge, which knows nothing of gero ([LAYERS](LAYERS.md)). The same package is used before the graph exists, by the rules across documents, where the nodes are names.

| Query | Answers |
|---|---|
| `Cycles` | one cycle for each set of nodes that can all reach one another: the shortest way round from the first node of the set, in the order the nodes were added; a node that points at itself is one |
| `Reachable(from)` | every node a path from `from` reaches, in the order first found, without `from` unless it is on a cycle |
| `Path(from, to)` | whether a path exists, and the shortest one |

* **A cycle is found whatever its length.** Two projects that hold something of each other, and three that hold in a ring, are the same finding; a rule is not written for the pair.
* **Order is a property.** Nodes and edges are visited in the order they were added, so a path, a cycle and a reachable list are the same on every run.
* **Nothing is mutated by a query.** A graph is built, then asked.

### One way to follow a ref

A kind's refs are declared once, in `refKeys` of the version package: each key's target kind, whether it is required, and whether it takes one name or a list. The rules across documents and the join `Build` makes both follow a ref through the one resolver built from that table, so a key added to a kind is added in one place, and `Build` never reads a ref by position of its own. A test fails when `chain` reads `Refs` anywhere but through the resolver.
