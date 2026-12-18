# check-semver

The command is `gero semver check`. `check` is the lenient script port described here. Strict SemVer operations, if they come, are separate verbs under `gero semver` and do not change `check` ([CLI_FRAMEWORK](CLI_FRAMEWORK.md) section 2).

**Status:** implemented.

Port of the `check-semver` bash script that ORBS repos carry. The goal is to prove the script can live in `gero`, not to delete the original. The behavior is a **faithful port**: same input, same output keys and order, same results, with one deliberate exception for `IS_SEMVER` (section 2). Tag classification as a shared library is also called for by the [release rules](../IMPLEMENTATION.md#release-rules).

## 1. What the scripts do today

The script exists in two variants. Both take the same input and agree on the keys they share.

* **Two-key variant** (`.github/scripts/check-semver`, e.g. scc-operator, backup-restore-operator): prints `HAS_PRERELEASE` and `HAS_BUILD_META`.
* **Three-key variant** (`actions/check-semver` in rancher-shell): prints `IS_SEMVER` first, then the same two lines, computed the same way.

Input is one tag, from the first argument or else `GITHUB_REF_NAME`. The script strips one leading `v` and prints, in this order, exit 0:

```
IS_SEMVER=<true|false>        (three-key variant only)
HAS_PRERELEASE=<true|false>
HAS_BUILD_META=<true|false>
```

* `IS_SEMVER` is true when the tag matches `^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`.
* `HAS_PRERELEASE` is true when the tag matches `^[0-9]+\.[0-9]+\.[0-9]+-`.
* `HAS_BUILD_META` is true when the tag contains a `+` anywhere.
* With no tag it prints an error to stderr and exits 1.
* It never rejects the input: `foo` prints `false` for every key and exits 0. `IS_SEMVER=false` does not stop the other two lines; the script says to treat them as unreliable then.

Quirks of the `HAS_PRERELEASE` regex: `1.2.3-` counts as a prerelease, `01.2.3-rc` is accepted despite the leading zero, `V1.2.3` is not stripped and `vv1.2.3` loses only one `v`, and `+` anywhere counts as build metadata even in text that is not a version.

`IS_SEMVER` exists for one decision: a release workflow fires on any `v*` tag, and only `HAS_PRERELEASE=false` used to gate the Prime production push, so a malformed tag with no `-` (`vtest`, `v2.15`, `v2.15.0.1`) counted as stable. With `IS_SEMVER`, the push also needs it true. Its regex is the semver.org one rewritten for bash's POSIX ERE, which has no `\d` or `(?:`, and in the rewrite it lost one rule: it accepts a numeric prerelease identifier with a leading zero (`1.2.3-01`), which SemVer forbids. It also has no bound on number size. The two regexes can disagree: `1.2.3-` and `01.2.3-rc` are `IS_SEMVER=false` with `HAS_PRERELEASE=true`.

## 2. Faithful port

`gero semver check` ports the three-key variant, which is a superset of the two-key one. What makes it a faithful port; each point matches the script exactly, except point 3:

1. **Input.** The argument, else `GITHUB_REF_NAME`. An empty argument falls through to the variable. Extra arguments are ignored.
2. **Prefix.** One leading lowercase `v` is stripped. Uppercase `V` is not, and `vv1.2.3` loses one `v`. The SemVer FAQ says `v1.2.3` is not itself a semantic version and calls a `v` prefix a common convention, so it gives no rule for `V`; the script's behavior stands.
3. **`IS_SEMVER`.** Whether the tag, with one leading `v`, is SemVer 2.0.0 by `Parse` (section 3). This ports what the script's regex is for, not the regex: the regex is loose only because of ERE (section 1). `Parse` differs from it on a numeric prerelease identifier with a leading zero (`1.2.3-01`, `1.2.3-rc.01`) and on numbers too large for 64 bits, which `Parse` rejects. A prerelease tag is `HAS_PRERELEASE=true` and never stable, so only the oversized numbers can change the decision `IS_SEMVER=true` and `HAS_PRERELEASE=false`, and they change it to not stable.
4. **`HAS_PRERELEASE`.** The same regex, `^[0-9]+\.[0-9]+\.[0-9]+-`, applied after stripping, whatever `IS_SEMVER` says.
5. **`HAS_BUILD_META`.** True when the tag contains a `+` anywhere, whatever `IS_SEMVER` says.
6. **Output.** Exactly three `KEY=value` lines on stdout, `IS_SEMVER`, `HAS_PRERELEASE`, `HAS_BUILD_META` in that order, values `true` or `false`, so a workflow can append them to `$GITHUB_OUTPUT`. Nothing else is printed.
7. **No validation.** Any text is accepted, SemVer or not. One-off QA builds, hotfixes and similar non-SemVer tags are legitimate input and exit 0.
8. **Missing tag.** Neither argument nor `GITHUB_REF_NAME`: an error on stderr and exit 1.

**Two-key consumers.** The output is always the three lines; there is no flag for the two-key form. A workflow that replaced the two-key variant reads its outputs by key from `$GITHUB_OUTPUT`, so the extra `IS_SEMVER` key is set and never read. Such a workflow either upgrades and ignores `IS_SEMVER`, or keeps pinning a `gero` and `classify-tag` from before it ([ACTIONS](ACTIONS.md)); both keep working.

```
gero semver check [tag]
```

* **Context:** either (read-only, no credentials).
* The command reads the environment and passes the string down. The library never reads it.
* **Layering** ([PROJECT_LAYOUT](PROJECT_LAYOUT.md)). `cmd/semver.go` holds the cobra command and a short `RunE`. The logic is in `internal/cli/checksemver`, with no cobra: `ResolveTag(args, getenv) (string, error)` picks the tag (argument, else `GITHUB_REF_NAME`, else `ErrNoTag`), `Classify(tag) semver.Info` wraps the library call, and `Render(info semver.Info) string` formats it as the three `KEY=value` lines. `cmd/` cannot import `internal/platform/semver`, so `checksemver.Classify` is the only place the command calls the library, and `Render` is a pure formatter over `Info`.

## 3. Library

`internal/platform/semver` has two halves. `Classify`, below, is the script port and accepts any text; it calls `Parse` only for `IsSemver`. The rest (`Parse`, `Version`, `Compare`, `Series`, `NextStable` and `NextPrerelease`) reads a tag with the SemVer grammar, for ordering, series and choosing the next tag, and is what `repo tag`, `repo status` and the release rules use. `Classify` is a pure function, shaped like:

```go
type Info struct {
    Input         string
    Version       string // Input with one leading "v" stripped
    IsSemver      bool // Parse(Input) succeeded
    HasPrerelease bool
    HasBuildMeta  bool

    // Always zero: the SemVer grammar is read by Parse, not by Classify.
    Major, Minor, Patch uint64
    Prerelease          string
    BuildMeta           string
}

func Classify(tag string) Info
```

* The call reproduces the script (section 2). `Parse` reads the SemVer 2.0.0 grammar. `IsSemver` passes `Input`, not `Version`, to `Parse`: `Parse` strips the `v` itself, so passing `Version` would strip twice and accept `vv1.2.3`.
* No I/O, no environment, no error return: non-SemVer is a result, not a failure.
* Implemented with the stdlib `regexp`, with no dependency. The script's `HAS_PRERELEASE` regex must be reproduced exactly, which a strict SemVer library would not do.
* It is the one place the script's classification lives. Self-update uses it to tell a pre-release `gero`, and the commands that order or choose tags use `Parse` instead of reimplementing the shell check.

## 4. Test plan

Test first, per [TESTING](TESTING.md) and [`contributing/red-green-commits.md`](../contributing/red-green-commits.md).

**`internal/platform/semver`, table test of `Classify`.** The results are the script's, including the ones the SemVer grammar would give otherwise (in bold). The SemVer column is `Parse`; the rows where it differs from the script's regex are in italics:

| Input | SemVer | Pre | Build |
|---|---|---|---|
| `1.2.3` | true | false | false |
| `v1.2.3` | true | false | false |
| `0.0.0` | true | false | false |
| `1.2.3-rc.1` | true | true | false |
| `v1.2.3-beta` | true | true | false |
| `1.2.3+build.1` | true | false | true |
| `1.2.3-rc.1+build.1` | true | true | true |
| `1.2.3+build-5` | true | false | true |
| `1.2.3-hotfix-1` | true | true | false |
| `1.2.3-01` | *false* | true | false |
| `1.2.3-rc.01` | *false* | true | false |
| `99999999999999999999.0.0` | *false* | false | false |
| `1.2.3-` | false | **true** | false |
| `01.2.3-rc` | false | **true** | false |
| `1.2.3-rc..1` | false | **true** | false |
| `1.2.3+` | false | false | **true** |
| `1.2.3+a+b` | false | false | **true** |
| `hotfix+urgent` | false | false | **true** |
| `1.2-rc.1` | false | false | false |
| `1.2.3.4-rc` | false | false | false |
| `1.2.3_rc` | false | false | false |
| `V1.2.3-rc` | false | false | false |
| `vv1.2.3` | false | false | false |
| `vv1.2.3-rc` | false | false | false |
| `qa-build-42` | false | false | false |
| `` (empty) | false | false | false |

**`internal/cli/checksemver`, plain table tests (a fake `getenv`, no cobra, no `t.Setenv`):**

* `ResolveTag`: no argument with `GITHUB_REF_NAME` set uses it. Both set: argument wins. Empty argument with the variable set: uses the variable. Extra arguments are ignored. Neither set: `ErrNoTag`.
* `Render`: given an `Info`, exactly the three lines, key order included, and nothing else. The other `Info` fields never reach the output. A non-SemVer tag gets the three lines too.

**`cmd`, wiring only, through the root command (captured stdout, error):**

* Argument given: the three lines on stdout, and extra arguments are accepted.
* Neither argument nor `GITHUB_REF_NAME`: empty stdout and an error, which `Execute` turns into exit 1.

## 5. Open questions

None yet.
