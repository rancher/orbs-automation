# prev-release-tag

**Status:** implemented.

The command is `gero repo prev-release-tag [NEXT_TAG]`. It names the release a new SemVer tag follows, so a release tool such as goreleaser starts its changelog from the right tag (`GORELEASER_PREVIOUS_TAG`). goreleaser picks the previous tag from the commit graph, and when several tags point at one commit (an RC and the stable cut from it) it can pick the RC: after `v0.0.12-rc.5` and `v0.0.12` on the same commit, it names `v0.0.12-rc.5` as the start of `v0.0.13-rc.1`. This command reads only tag names and SemVer precedence, so tags that share a commit are no special case.

It is not [BRANCH_TAGS](BRANCH_TAGS.md), which names the tags of a head build of a branch and is a faithful port of a script. This one has no script behind it.

## 1. Previous release

### Without `NEXT_TAG`

The previous release is the newest tag on the branch: walking back from HEAD along first parents, the nearest commit that has a SemVer tag. First parents only, unlike `git describe`, so the tags of a branch merged in (a release branch merged back) never count. When that commit has several, the highest by SemVer precedence wins. This is goreleaser's own rule with its bug fixed:

| Tags on the nearest tagged commit | Previous |
|---|---|
| `v0.0.12-rc.5`, `v0.0.12` | `v0.0.12` |
| `v0.0.12` | `v0.0.12` |
| `v0.0.13-rc.1` | `v0.0.13-rc.1` |
| `main-abc1234` only | skipped, the walk goes on to an older commit |
| no SemVer tag reachable | empty |
| the walk reaches the edge of a shallow clone first | error |

A shallow clone (a workflow checkout's default `fetch-depth: 1`) leaves out the commits past its edge, so a walk that reaches the edge without a SemVer tag cannot tell "no previous release" from "not fetched". That is an error saying the checkout needs more history, never an empty answer. A shallow clone whose walk finds a tag before the edge is answered as any other.

HEAD itself counts: run after tagging, the tag just made is the answer. Run it before tagging, or pass the new tag.

### With `NEXT_TAG`

The previous release of `NEXT_TAG` is the highest tag below it by SemVer precedence ([CHECK_SEMVER](CHECK_SEMVER.md) section 3, `Compare`) among:

* **`NEXT_TAG` stable:** the stable tags. Stable goes to stable, and a stable's changelog covers its whole cycle, RCs included.
* **`NEXT_TAG` a prerelease:** the stable tags, and the prereleases of the same `MAJOR.MINOR.PATCH`. The first RC of a version goes from the previous stable, and each later one from the prerelease before it. Prereleases of other versions never count.

| Tags | `NEXT_TAG` | Previous |
|---|---|---|
| `v0.0.12-rc.5`, `v0.0.12` (one commit) | `v0.0.13-rc.1` | `v0.0.12` |
| `v0.0.12`, `v0.0.13-rc.1` | `v0.0.13-rc.2` | `v0.0.13-rc.1` |
| `v0.0.12`, `v0.0.13-rc.1`, `v0.0.13-rc.2` | `v0.0.13` | `v0.0.12` |
| `v1.2.4`, `v1.3.0` | `v1.2.5` | `v1.2.4` |
| `v1.3.0-rc.1` | `v1.3.0-rc.2` | `v1.3.0-rc.1` |
| none, or only higher tags | `v0.1.0` | empty |

* **`NEXT_TAG` need not exist.** It is usually the tag about to be made. When it does exist it is never its own previous release: only tags strictly below it count.
* **Tags that are not SemVer** by `Parse` are skipped: build tags such as `main-abc1234`, one-off QA tags.
* **One leading `v`** is accepted on `NEXT_TAG` and on tags, as `Parse` does, and the previous tag is printed as named in the repository.
* **Order is by version, not date or ancestry.** A patch of an older line (`v1.2.5` after `v1.3.0`) goes from its own line's stable.

## 2. Command

```
gero repo prev-release-tag [NEXT_TAG]
```

1. **Input.** The argument only; an empty one is the same as none. gero reads no environment for it: a workflow on a tag push passes `${{ github.ref_name }}` itself.
2. **Not SemVer.** A `NEXT_TAG` that `Parse` rejects is an error, exit 1.
3. **Tags.** Read from the repository found from the current directory upward. The checkout must have fetched history and tags (`fetch-depth: 0`). No repository is an error. Without `NEXT_TAG`, a walk that reaches the edge of a shallow clone before a SemVer tag is an error, exit 1, naming `fetch-depth: 0`.
4. **Output.** One line on stdout, `prev_release_tag=<tag or empty>`, so a workflow appends it to `$GITHUB_OUTPUT`. No previous release is not an error: `prev_release_tag=` and exit 0.
5. **Context:** either (read-only, no credentials).

## 3. Library

* `internal/platform/semver` gets both rules as pure functions over tag names, no I/O: the highest SemVer tag of a set (the tags of one commit), and, given the parsed next version and every tag, the previous release.
* The git adapter (`internal/platform/git/repo`) gets `NearestTagged(keep func(name string) bool) ([]string, error)`: walking first parents from HEAD, the tag names of the first commit that has a tag `keep` accepts, only those it accepts. Which tags count is the caller's rule, not git's. No commit at all is no tags, not an error. A walk that reaches a shallow commit (one the clone records as shallow, its parents not fetched) or a parent that is missing, before an accepted tag, returns `ErrShallowHistory`.
* `internal/cli/prevreleasetag` picks the mode by the argument, reads tags through an interface it defines, calls the library and renders the line. It is tested with a fake.
* `cmd/repo.go` holds the cobra command and a short `RunE`.

## 4. Test plan

Test first, per [TESTING](TESTING.md) and [`contributing/red-green-commits.md`](../contributing/red-green-commits.md).

* **Library, highest of a set:** the rows of the first table in section 1, and a set with no SemVer tag (none).
* **Git adapter, against temporary repositories:** the nearest tagged commit when HEAD is untagged, HEAD's own tags when it is tagged, several tags on one commit, lightweight and annotated, non-SemVer tags on a nearer commit than a SemVer one, a merge whose second parent is tagged nearer (not counted), no tags, no commits. Against shallow clones: the tag inside the clone found, a tag only past the edge (`ErrShallowHistory`), no tags fetched (`ErrShallowHistory`).
* **Library, with `NEXT_TAG`, table test:** every row of the second table in section 1, plus: a stable `NEXT_TAG` with only prereleases below it (empty), a prerelease `NEXT_TAG` whose own version has higher prereleases only (the previous stable), `NEXT_TAG` present in the tags, tags without `v` mixed with tags with it, non-SemVer tags skipped.
* **CLI, with a fake repository:** no argument (nearest tagged commit), empty argument (same), argument (version rule), non-SemVer argument (error), listing failure returned, empty result rendered as `prev_release_tag=`.
* **`cmd`, wiring only:** the line on stdout for a temporary repository's tags.

## 5. Open questions

* A composite action in `actions/` ([ACTIONS](ACTIONS.md)) that wraps the command, and `release.yaml` setting `GORELEASER_PREVIOUS_TAG` from it.
