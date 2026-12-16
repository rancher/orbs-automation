package v1alpha3

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rancher/orbs-automation/internal/platform/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// doc writes a document of a kind, with its refs and spec as flow or block YAML.
func doc(kind, name, refs, spec string) string {
	d := "apiVersion: " + APIVersionOf(kind) + "\nkind: " + kind + "\nname: " + name + "\n"
	if refs != "" {
		d += "refs: " + refs + "\n"
	}
	if spec != "" {
		d += "spec:\n" + spec
	}
	return d
}

const (
	projectSpec  = "  repo: {name: acme/a}\n"
	streamSpec   = "  scheme: semver\n  universal: true\n"
	artifactSpec = "  kind: image\n  name: acme/a\n"
	holdingSpec  = "  at: {file: f.yaml, key: .a}\n  holds: {kind: release}\n"
)

// validateSet decodes the documents, which must all be valid alone, and checks
// them as a set.
func validateSet(t *testing.T, docs ...string) config.Report {
	t.Helper()
	objs, rep := decodeReport(t, strings.Join(docs, "---\n"))
	require.NoError(t, rep.Err(), "each document is valid alone")
	require.NotEmpty(t, objs)
	var set config.Report
	ValidateSet(objs, rulesCtx, &set)
	return set
}

// hasSetError reports whether an error finding on the labelled document has the
// path and a message that contains want.
func hasSetError(rep config.Report, label, path, want string) bool {
	for _, f := range rep.Findings {
		if f.Severity == config.Error && f.Label == label && f.Path == path && strings.Contains(f.Msg, want) {
			return true
		}
	}
	return false
}

func TestAValidSetHasNoFindings(t *testing.T) {
	rep := validateSet(t,
		doc("Project", "p", "", projectSpec),
		doc("Project", "q", "", "  repo: {name: acme/b}\n"),
		doc("Stream", "s", "{project: q}", streamSpec),
		doc("Artifact", "a", "{stream: s}", artifactSpec),
		doc("Holding", "h", "{project: p, artifact: a}", holdingSpec),
		doc("Edit", "e", "{holding: [h]}", "  postEdit:\n    - {run: x}\n"),
	)

	assert.Empty(t, rep.Findings)
}

func TestTheFixtureIsAValidSet(t *testing.T) {
	sets := map[string][]string{"fixture": nil}
	err := filepath.WalkDir(fixtureDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".yaml" {
			return err
		}
		if filepath.Base(filepath.Dir(path)) == "examples" {
			sets[path] = nil // each example is a set with the fixture it builds on
		} else {
			sets["fixture"] = append(sets["fixture"], path)
		}
		return nil
	})
	require.NoError(t, err)
	for name := range sets {
		if name != "fixture" {
			sets[name] = append([]string{name}, sets["fixture"]...)
		}
	}

	for name, files := range sets {
		t.Run(filepath.Base(name), func(t *testing.T) {
			require.NotEmpty(t, files)
			var docs []string
			for _, f := range files {
				raw, err := os.ReadFile(f)
				require.NoError(t, err)
				docs = append(docs, string(raw))
			}

			rep := validateSet(t, docs...)

			// BRO holds wrangler 3.7 on v2.16, where Rancher holds 3.8: BRO is out of
			// step, which the fixture leaves visible. Nothing else is found.
			require.Len(t, rep.Findings, 1, "%v", rep.Findings)
			f := rep.Findings[0]
			assert.Equal(t, config.Warning, f.Severity)
			assert.Equal(t, RuleStreamDiffersFromDestination, f.Rule)
			assert.Equal(t, `Holding "bro-holds-wrangler-3-7"`, f.Label)
			assert.Equal(t, "v2.16", f.Line)
		})
	}
}

func TestNamesAreUniqueWithinAKind(t *testing.T) {
	rep := validateSet(t,
		doc("Project", "p", "", projectSpec),
		doc("Project", "p", "", "  repo: {name: acme/b}\n"),
	)

	assert.True(t, hasSetError(rep, `Project "p"`, "name", "twice"), "%v", rep.Findings)
}

func TestTheSameNameInTwoKindsIsFine(t *testing.T) {
	rep := validateSet(t,
		doc("Project", "x", "", projectSpec),
		doc("Stream", "x", "{project: x}", streamSpec),
	)

	assert.Empty(t, rep.Findings)
}

func TestRefsRules(t *testing.T) {
	p := doc("Project", "p", "", projectSpec)
	s := doc("Stream", "s", "{project: p}", streamSpec)
	a := doc("Artifact", "a", "{stream: s}", artifactSpec)
	h := doc("Holding", "h", "{project: p, artifact: a}", holdingSpec)
	tests := []struct {
		name        string
		docs        []string
		label, path string
		want        string
	}{
		{"a stream with no project", []string{p, doc("Stream", "s", "", streamSpec)}, `Stream "s"`, "refs.project", "required"},
		{"an artifact with no stream", []string{p, s, doc("Artifact", "a", "", artifactSpec)}, `Artifact "a"`, "refs.stream", "required"},
		{"a holding with no project", []string{p, s, a, doc("Holding", "h", "{artifact: a}", holdingSpec)}, `Holding "h"`, "refs.project", "required"},
		{"an edit with no holding", []string{p, s, a, h, doc("Edit", "e", "", "  postEdit:\n    - {run: x}\n")}, `Edit "e"`, "refs.holding", "required"},
		{"a stream whose project is missing", []string{doc("Stream", "s", "{project: nope}", streamSpec)}, `Stream "s"`, "refs.project", `no Project named "nope"`},
		{"a stream whose project is of another kind", []string{doc("Project", "q", "", projectSpec), doc("Stream", "s", "{project: p}", streamSpec), doc("Artifact", "p", "{stream: s}", artifactSpec)}, `Stream "s"`, "refs.project", `no Project named "p"`},
		{"an artifact whose stream is missing", []string{p, doc("Artifact", "a", "{stream: nope}", artifactSpec)}, `Artifact "a"`, "refs.stream", `no Stream named "nope"`},
		{"a holding whose artifact is missing", []string{p, s, doc("Holding", "h", "{project: p, artifact: nope}", holdingSpec)}, `Holding "h"`, "refs.artifact", `no Artifact named "nope"`},
		{"a holding whose from is missing", []string{p, doc("Holding", "h", "{project: p, from: nope}", "  at: {file: f.yaml, key: .a}\n  holds: {kind: commit}\n")}, `Holding "h"`, "refs.from", `no Project named "nope"`},
		{"an edit whose second holding is missing", []string{p, s, a, h, doc("Edit", "e", "{holding: [h, nope]}", "  postEdit:\n    - {run: x}\n")}, `Edit "e"`, "refs.holding[1]", `no Holding named "nope"`},
		{"a key that is not a ref of the kind", []string{p, doc("Stream", "s", "{project: p, colour: red}", streamSpec)}, `Stream "s"`, "refs.colour", "not a ref of a Stream"},
		{"a ref on a project", []string{doc("Project", "p", "{stream: s}", projectSpec)}, `Project "p"`, "refs.stream", "not a ref of a Project"},
		{"two projects for a stream", []string{p, doc("Project", "q", "", "  repo: {name: acme/b}\n"), doc("Stream", "s", "{project: [p, q]}", streamSpec)}, `Stream "s"`, "refs.project", "one name"},
		{"an empty name", []string{p, doc("Stream", "s", "{project: ''}", streamSpec)}, `Stream "s"`, "refs.project", "required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep := validateSet(t, tt.docs...)

			assert.True(t, hasSetError(rep, tt.label, tt.path, tt.want), "want an error on %s at %s containing %q, got %v", tt.label, tt.path, tt.want, rep.Findings)
		})
	}
}

func TestRepoSlugsAreUnique(t *testing.T) {
	rep := validateSet(t,
		doc("Project", "p", "", projectSpec),
		doc("Project", "q", "", projectSpec),
	)

	assert.True(t, hasSetError(rep, `Project "q"`, "spec.repo.name", `already the repo of Project "p"`), "%v", rep.Findings)
}

func TestAnAliasIsNotTheNameOrAnAliasOfAnotherProject(t *testing.T) {
	tests := []struct {
		name, want string
		other      string
	}{
		{"the name of another project", `already the name of Project "q"`, "  repo: {name: acme/b}\n"},
		{"the alias of another project", `already an alias of Project "q"`, "  repo: {name: acme/b}\n  aliases: [rk]\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			alias := "rk"
			if strings.Contains(tt.want, "name") {
				alias = "q"
			}
			rep := validateSet(t,
				doc("Project", "q", "", tt.other),
				doc("Project", "p", "", projectSpec+"  aliases: ["+alias+"]\n"),
			)

			assert.True(t, hasSetError(rep, `Project "p"`, "spec.aliases[0]", tt.want), "%v", rep.Findings)
		})
	}
}

func TestAtMostOneProjectIsTheFinalDestination(t *testing.T) {
	rep := validateSet(t,
		doc("Project", "p", "", projectSpec+"  finalDestination: true\n"),
		doc("Project", "q", "", "  repo: {name: acme/b}\n  finalDestination: true\n"),
	)

	assert.True(t, hasSetError(rep, `Project "q"`, "spec.finalDestination", `already Project "p"`), "%v", rep.Findings)
}

func TestOneFinalDestinationIsFine(t *testing.T) {
	rep := validateSet(t,
		doc("Project", "p", "", projectSpec+"  finalDestination: true\n"),
		doc("Project", "q", "", "  repo: {name: acme/b}\n"),
	)

	assert.Empty(t, rep.Findings)
}

func TestLinesNamedAreInRancherLines(t *testing.T) {
	lines := doc("RancherLines", "rancher", "", "  lines:\n    - id: v2.16\n    - id: v2.15\n")
	p := doc("Project", "p", "", projectSpec)
	s := doc("Stream", "s", "{project: p}", streamSpec)
	a := doc("Artifact", "a", "{stream: s}", artifactSpec)
	h := doc("Holding", "h", "{project: p, artifact: a}", holdingSpec)
	tests := []struct {
		name        string
		docs        []string
		label, path string
	}{
		{"a branch line", []string{lines, doc("Project", "p", "", projectSpec+"  branches:\n    layout: perLine\n    lines: [{line: v2.99, branch: x}]\n")}, `Project "p"`, "spec.branches.lines[0].line"},
		{"a stream line", []string{lines, p, doc("Stream", "s", "{project: p}", "  lines: [{line: v2.99, series: 9.x}]\n")}, `Stream "s"`, "spec.lines[0].line"},
		{"an artifact since", []string{lines, p, s, doc("Artifact", "a", "{stream: s}", artifactSpec+"  lines: {since: v2.99}\n")}, `Artifact "a"`, "spec.lines.since"},
		{"a holding until", []string{lines, p, s, a, doc("Holding", "h", "{project: p, artifact: a}", "  at: {file: f.yaml, key: .a}\n  holds: {kind: release, lines: {until: v2.99}}\n")}, `Holding "h"`, "spec.holds.lines.until"},
		{"an edit since", []string{lines, p, s, a, h, doc("Edit", "e", "{holding: h}", "  postEdit:\n    - {run: x, since: v2.99}\n")}, `Edit "e"`, "spec.postEdit[0].since"},
		{"a line with no lines document", []string{p, doc("Stream", "s", "{project: p}", "  lines: [{line: v2.16, series: 9.x}]\n")}, `Stream "s"`, "spec.lines[0].line"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep := validateSet(t, tt.docs...)

			assert.True(t, hasSetError(rep, tt.label, tt.path, "is not in RancherLines"), "want an error on %s at %s, got %v", tt.label, tt.path, rep.Findings)
		})
	}
}

func TestLinesInRancherLinesAreFine(t *testing.T) {
	rep := validateSet(t,
		doc("RancherLines", "rancher", "", "  lines:\n    - id: v2.16\n"),
		doc("Project", "p", "", projectSpec+"  branches:\n    layout: perLine\n    lines: [{line: v2.16, branch: x}]\n"),
		doc("Stream", "s", "{project: p}", "  lines: [{line: v2.16, series: 9.x}]\n"),
		doc("Artifact", "a", "{stream: s}", artifactSpec+"  lines: {since: v2.16, until: v2.16}\n"),
	)

	assert.Empty(t, rep.Findings)
}

// hasSetWarning reports whether a warning on the labelled document has the path
// and a message that contains want.
func hasSetWarning(rep config.Report, label, path, want string) bool {
	for _, f := range rep.Warnings() {
		if f.Label == label && f.Path == path && strings.Contains(f.Msg, want) {
			return true
		}
	}
	return false
}

func TestAHoldingRefsWhatItsKindHolds(t *testing.T) {
	p := doc("Project", "p", "", projectSpec)
	q := doc("Project", "q", "", "  repo: {name: acme/b}\n")
	s := doc("Stream", "s", "{project: q}", streamSpec)
	a := doc("Artifact", "a", "{stream: s}", artifactSpec)
	commit := "  at: {file: f.yaml, key: .a}\n  holds: {kind: commit}\n"
	branch := "  at: {file: f.yaml, key: .a}\n  holds: {kind: branch}\n"
	series := "  at: {file: f.yaml, key: .a}\n  holds: {kind: series, form: \"v{major}\"}\n"
	own := "  at: {file: f.yaml, key: .version}\n  holds: {kind: ownVersion}\n"
	tests := []struct {
		name, holding, path, want string
	}{
		{"a series with no stream", doc("Holding", "h", "{project: p}", series), "refs.stream", "required"},
		{"a series with an artifact", doc("Holding", "h", "{project: p, stream: s, artifact: a}", series), "refs.artifact", "series"},
		{"a series with a from", doc("Holding", "h", "{project: p, stream: s, from: q}", series), "refs.from", "series"},
		{"a release with a stream", doc("Holding", "h", "{project: p, artifact: a, stream: s}", holdingSpec), "refs.stream", "release"},
		{"a commit with a stream", doc("Holding", "h", "{project: p, from: q, stream: s}", commit), "refs.stream", "commit"},
		{"a release with no artifact", doc("Holding", "h", "{project: p}", holdingSpec), "refs.artifact", "required"},
		{"a release with a from", doc("Holding", "h", "{project: p, artifact: a, from: q}", holdingSpec), "refs.from", "release"},
		{"a commit with no from", doc("Holding", "h", "{project: p}", commit), "refs.from", "required"},
		{"a commit with an artifact", doc("Holding", "h", "{project: p, from: q, artifact: a}", commit), "refs.artifact", "commit"},
		{"a branch with no from", doc("Holding", "h", "{project: p}", branch), "refs.from", "required"},
		{"a branch with an artifact", doc("Holding", "h", "{project: p, from: q, artifact: a}", branch), "refs.artifact", "branch"},
		{"an own version with no artifact", doc("Holding", "h", "{project: p}", own), "refs.artifact", "required"},
		{"an own version with a from", doc("Holding", "h", "{project: p, artifact: a, from: q}", own), "refs.from", "ownVersion"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep := validateSet(t, p, q, s, a, tt.holding)

			assert.True(t, hasSetError(rep, `Holding "h"`, tt.path, tt.want), "want an error at %s containing %q, got %v", tt.path, tt.want, rep.Findings)
		})
	}
}

func TestASeriesHoldingNeedsAStreamWithASeries(t *testing.T) {
	lines := doc("RancherLines", "rancher", "", "  lines:\n    - id: v2.16\n    - id: v2.15\n")
	p := doc("Project", "p", "", projectSpec)
	q := doc("Project", "q", "", "  repo: {name: acme/b}\n")
	perLine := doc("Stream", "s", "{project: q}", "  lines: [{line: v2.16, series: 9.x}, {line: v2.15, series: 8.x}]\n")
	universal := doc("Stream", "s", "{project: q}", streamSpec)
	series := "  at: {file: f.yaml, key: .a}\n  holds: {kind: series, form: \"v{major}\"}\n"
	h := doc("Holding", "h", "{project: p, stream: s}", series)

	rep := validateSet(t, lines, p, q, perLine, h)
	assert.Empty(t, rep.Findings, "a series of a stream with series per line is fine")

	rep = validateSet(t, lines, p, q, universal, h)
	assert.True(t, hasSetError(rep, `Holding "h"`, "refs.stream", "series"), "a universal stream has no series to hold, got %v", rep.Findings)

	rep = validateSet(t, lines, p, doc("Stream", "s", "{project: p}", "  lines: [{line: v2.16, series: 9.x}]\n"), h)
	assert.True(t, hasSetError(rep, `Holding "h"`, "refs.stream", "own project"), "a project holds nothing of itself, got %v", rep.Findings)

	rep = validateSet(t, lines, p, q, perLine, doc("Holding", "h", "{project: p, stream: s}", "  at: {file: f.yaml, key: .a}\n  holds: {kind: series, form: \"{minor}\"}\n"))
	assert.True(t, hasSetError(rep, `Holding "h"`, "spec.holds.form", "minor"), "{minor} of a series with no minor, got %v", rep.Findings)

	minorOfV214 := doc("Stream", "s", "{project: q}", "  lines: [{line: v2.16, series: 9.x}, {line: v2.15, series: 7.1.x}]\n")
	rep = validateSet(t, lines, p, q, minorOfV214, doc("Holding", "h", "{project: p, stream: s}", "  at: {file: f.yaml, key: .a}\n  holds: {kind: series, form: \"{minor}\", lines: {until: v2.15}}\n"))
	assert.Empty(t, rep.Findings, "a series with no minor is for a line the holding is not for")
}

func TestAHoldingOfTheRightRefsIsFine(t *testing.T) {
	rep := validateSet(t,
		doc("Project", "p", "", projectSpec),
		doc("Project", "q", "", "  repo: {name: acme/b}\n"),
		doc("Stream", "s", "{project: q}", streamSpec),
		doc("Artifact", "a", "{stream: s}", artifactSpec),
		doc("Holding", "hr", "{project: p, artifact: a}", holdingSpec),
		doc("Holding", "hc", "{project: p, from: q}", "  at: {file: f.yaml, key: .a}\n  holds: {kind: commit}\n"),
		doc("Holding", "ho", "{project: p, artifact: a}", "  at: {file: f.yaml, key: .version}\n  holds: {kind: ownVersion}\n"),
	)

	assert.Empty(t, rep.Findings)
}

func TestProjectsThatHoldSomethingOfEachOtherAreAWarning(t *testing.T) {
	set := []string{
		doc("Project", "p", "", projectSpec),
		doc("Project", "q", "", "  repo: {name: acme/b}\n"),
		doc("Stream", "sp", "{project: p}", streamSpec),
		doc("Stream", "sq", "{project: q}", streamSpec),
		doc("Artifact", "ap", "{stream: sp}", artifactSpec),
		doc("Artifact", "aq", "{stream: sq}", "  kind: image\n  name: acme/b\n"),
		doc("Holding", "p-holds-q", "{project: p, artifact: aq}", holdingSpec),
	}

	t.Run("one way is fine", func(t *testing.T) {
		assert.Empty(t, validateSet(t, set...).Findings)
	})
	t.Run("both ways is a warning on the later holding", func(t *testing.T) {
		rep := validateSet(t, append(set, doc("Holding", "q-holds-p", "{project: q, artifact: ap}", holdingSpec))...)

		assert.NoError(t, rep.Err(), "a circular dependency is not an error")
		assert.True(t, hasSetWarning(rep, `Holding "q-holds-p"`, "refs", "circular"), "%v", rep.Findings)
		assert.Len(t, rep.Warnings(), 1)
		assert.Equal(t, RuleCircularHolding, rep.Warnings()[0].Rule)
	})
	t.Run("through a commit it is too", func(t *testing.T) {
		rep := validateSet(t, append(set, doc("Holding", "q-tracks-p", "{project: q, from: p}", "  at: {file: f.yaml, key: .a}\n  holds: {kind: commit}\n"))...)

		assert.True(t, hasSetWarning(rep, `Holding "q-tracks-p"`, "refs", "circular"), "%v", rep.Findings)
	})
	t.Run("a project that holds its own is not", func(t *testing.T) {
		rep := validateSet(t, append(set, doc("Holding", "p-holds-p", "{project: p, artifact: ap}", holdingSpec))...)

		assert.Empty(t, rep.Warnings())
	})
}

func TestProjectsThatHoldInARingAreAWarning(t *testing.T) {
	ring := func(extra ...string) []string {
		set := []string{
			doc("Project", "p", "", projectSpec),
			doc("Project", "q", "", "  repo: {name: acme/b}\n"),
			doc("Project", "r", "", "  repo: {name: acme/c}\n"),
			doc("Stream", "sp", "{project: p}", streamSpec),
			doc("Stream", "sq", "{project: q}", streamSpec),
			doc("Stream", "sr", "{project: r}", streamSpec),
			doc("Artifact", "ap", "{stream: sp}", artifactSpec),
			doc("Artifact", "aq", "{stream: sq}", "  kind: image\n  name: acme/b\n"),
			doc("Artifact", "ar", "{stream: sr}", "  kind: image\n  name: acme/c\n"),
			doc("Holding", "p-holds-q", "{project: p, artifact: aq}", holdingSpec),
			doc("Holding", "q-holds-r", "{project: q, artifact: ar}", holdingSpec),
		}
		return append(set, extra...)
	}

	t.Run("a line of three is fine", func(t *testing.T) {
		assert.Empty(t, validateSet(t, ring()...).Warnings())
	})
	t.Run("a ring of three is one warning on the holding that closes it", func(t *testing.T) {
		rep := validateSet(t, ring(doc("Holding", "r-holds-p", "{project: r, artifact: ap}", holdingSpec))...)

		assert.NoError(t, rep.Err(), "a circular dependency is not an error")
		require.Len(t, rep.Warnings(), 1, "%v", rep.Findings)
		w := rep.Warnings()[0]
		assert.Equal(t, `Holding "r-holds-p"`, w.Label)
		assert.Equal(t, RuleCircularHolding, w.Rule)
		assert.Contains(t, w.Msg, "circular")
		assert.Contains(t, w.Msg, `"p"`)
		assert.Contains(t, w.Msg, `"q"`)
		assert.Contains(t, w.Msg, `"r"`)
	})
	t.Run("a way back that is shorter is the same warning, not another", func(t *testing.T) {
		rep := validateSet(t, ring(
			doc("Holding", "r-holds-p", "{project: r, artifact: ap}", holdingSpec),
			doc("Holding", "q-holds-p", "{project: q, artifact: ap}", holdingSpec),
		)...)

		require.Len(t, rep.Warnings(), 1, "%v", rep.Findings)
		assert.Equal(t, `Holding "q-holds-p"`, rep.Warnings()[0].Label, "the last of the set to be read, which is the one of the pair too")
	})
	t.Run("two rings apart are two warnings", func(t *testing.T) {
		rep := validateSet(t, ring(
			doc("Holding", "r-holds-p", "{project: r, artifact: ap}", holdingSpec),
			doc("Project", "s", "", "  repo: {name: acme/d}\n"),
			doc("Project", "u", "", "  repo: {name: acme/e}\n"),
			doc("Stream", "ss", "{project: s}", streamSpec),
			doc("Stream", "su", "{project: u}", streamSpec),
			doc("Artifact", "as", "{stream: ss}", "  kind: image\n  name: acme/d\n"),
			doc("Artifact", "au", "{stream: su}", "  kind: image\n  name: acme/e\n"),
			doc("Holding", "s-holds-u", "{project: s, artifact: au}", holdingSpec),
			doc("Holding", "u-holds-s", "{project: u, artifact: as}", holdingSpec),
		)...)

		assert.Len(t, rep.Warnings(), 2, "%v", rep.Findings)
	})
}

func TestALineWithNoBranchAfterDevelopmentIsAWarning(t *testing.T) {
	lines := doc("RancherLines", "rancher", "", `  lines:
    - id: v2.16
    - id: v2.15
      dates: {ga: 2026-08-27, eom: 2027-02-27}
    - id: v2.14
      dates: {ga: 2026-04-30, eom: 2026-10-30}
`)
	project := func(branchLines string) string {
		return doc("Project", "p", "", projectSpec+"  branches:\n    layout: perLine\n    lines: ["+branchLines+"]\n")
	}

	tests := []struct {
		name, lines, want string
	}{
		{"a line in development", "{line: v2.16}", ""},
		{"a line at ga", "{line: v2.15}", "ga"},
		{"a line at eom", "{line: v2.14}", "eom"},
		{"a line at ga with a branch", "{line: v2.15, branch: release/v2.15}", ""},
		{"a line at ga with no branch yet", "{line: v2.15, branch: \"\"}", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep := validateSet(t, lines, project(tt.lines))

			assert.NoError(t, rep.Err())
			if tt.want == "" {
				assert.Empty(t, rep.Findings)
				return
			}
			assert.True(t, hasSetWarning(rep, `Project "p"`, "spec.branches.lines[0].branch", tt.want), "%v", rep.Findings)
			assert.Equal(t, RuleDefaultBranchPastDevelopment, rep.Warnings()[0].Rule)
		})
	}
}

func TestOnlyOneRancherLinesDocument(t *testing.T) {
	one := doc("RancherLines", "rancher", "", "  lines:\n    - id: v2.16\n")
	two := doc("RancherLines", "other", "", "  lines:\n    - id: v2.15\n")

	rep := validateSet(t, one, two)

	assert.True(t, hasSetError(rep, `RancherLines "other"`, "spec", "only one RancherLines"), "%v", rep.Findings)
}

func TestRepoSlugsAreUniqueWhateverTheirCase(t *testing.T) {
	rep := validateSet(t,
		doc("Project", "p", "", projectSpec),
		doc("Project", "q", "", "  repo: {name: ACME/A}\n"),
	)

	assert.True(t, hasSetError(rep, `Project "q"`, "spec.repo.name", `already the repo of Project "p"`), "%v", rep.Findings)
}

func TestAnImageNameIsUniqueWithinAProject(t *testing.T) {
	base := []string{
		doc("Project", "p", "", projectSpec),
		doc("Project", "q", "", "  repo: {name: acme/b}\n"),
		doc("Stream", "s1", "{project: p}", streamSpec),
		doc("Stream", "s2", "{project: p}", streamSpec+"  tagPattern: \"w*\"\n"),
		doc("Stream", "t", "{project: q}", streamSpec),
		doc("Artifact", "a1", "{stream: s1}", artifactSpec),
	}

	t.Run("in another stream of the project", func(t *testing.T) {
		rep := validateSet(t, append(base, doc("Artifact", "a2", "{stream: s2}", artifactSpec))...)

		assert.True(t, hasSetError(rep, `Artifact "a2"`, "spec.name", `already an artifact of Project "p"`), "%v", rep.Findings)
	})
	t.Run("in another project is fine", func(t *testing.T) {
		rep := validateSet(t, append(base, doc("Artifact", "a2", "{stream: t}", artifactSpec))...)

		assert.Empty(t, rep.Findings)
	})
	t.Run("a file and an image of one name are not the same", func(t *testing.T) {
		rep := validateSet(t, append(base, doc("Artifact", "a2", "{stream: s2}", "  kind: file\n  name: acme/a\n"))...)

		assert.Empty(t, rep.Findings)
	})
}

func TestAModuleNameIsUniqueWithinAStreamNotAProject(t *testing.T) {
	const module = "  kind: gomod\n  name: github.com/rancher/wrangler/v3\n"
	base := []string{
		doc("Project", "p", "", projectSpec),
		doc("Stream", "s1", "{project: p}", streamSpec),
		doc("Stream", "s2", "{project: p}", streamSpec+"  tagPattern: \"w*\"\n"),
		doc("Artifact", "m1", "{stream: s1}", module),
	}

	t.Run("one module in the streams of two minors is fine", func(t *testing.T) {
		rep := validateSet(t, append(base, doc("Artifact", "m2", "{stream: s2}", module))...)

		assert.Empty(t, rep.Findings)
	})
	t.Run("twice in one stream is not", func(t *testing.T) {
		rep := validateSet(t, append(base, doc("Artifact", "m2", "{stream: s1}", module))...)

		assert.True(t, hasSetError(rep, `Artifact "m2"`, "spec.name", `already an artifact of Stream "s1"`), "%v", rep.Findings)
	})
}

func TestAFileNameIsUniqueWithinAStreamNotAProject(t *testing.T) {
	const file = "  kind: file\n  name: k3s\n"
	base := []string{
		doc("Project", "p", "", projectSpec),
		doc("Stream", "s1", "{project: p}", streamSpec),
		doc("Stream", "s2", "{project: p}", streamSpec+"  tagPattern: \"w*\"\n"),
		doc("Artifact", "f1", "{stream: s1}", file),
	}

	t.Run("one file in the streams of two minors is fine", func(t *testing.T) {
		rep := validateSet(t, append(base, doc("Artifact", "f2", "{stream: s2}", file))...)

		assert.Empty(t, rep.Findings)
	})
	t.Run("twice in one stream is not", func(t *testing.T) {
		rep := validateSet(t, append(base, doc("Artifact", "f2", "{stream: s1}", file))...)

		assert.True(t, hasSetError(rep, `Artifact "f2"`, "spec.name", `already an artifact of Stream "s1"`), "%v", rep.Findings)
	})
}

func TestAHelmChartIsUniqueInItsStream(t *testing.T) {
	const chart = "  kind: helmChart\n  name: rancher-backup\n"
	base := []string{
		doc("Project", "p", "", projectSpec),
		doc("Stream", "s1", "{project: p}", streamSpec),
		doc("Stream", "s2", "{project: p}", streamSpec+"  tagPattern: \"w*\"\n"),
		doc("Artifact", "c1", "{stream: s1}", chart),
	}

	t.Run("one chart in the streams of two minors is fine", func(t *testing.T) {
		rep := validateSet(t, append(base, doc("Artifact", "c2", "{stream: s2}", chart))...)

		assert.Empty(t, rep.Findings)
	})
	t.Run("twice in one stream is not", func(t *testing.T) {
		rep := validateSet(t, append(base, doc("Artifact", "c2", "{stream: s1}", chart))...)

		assert.True(t, hasSetError(rep, `Artifact "c2"`, "spec.name", `already an artifact of Stream "s1"`), "%v", rep.Findings)
	})
}

func TestAHoldingHoldsOnePartOfAPartneredArtifact(t *testing.T) {
	charts := "  kind: helmChart\n  parts: [{name: rancher-backup}, {name: rancher-backup-crd}]\n"
	base := []string{
		doc("Project", "p", "", projectSpec),
		doc("Project", "q", "", "  repo: {name: acme/q}\n"),
		doc("Stream", "s", "{project: p}", streamSpec),
		doc("Artifact", "a", "{stream: s}", charts),
		doc("Artifact", "one", "{stream: s}", "  kind: helmChart\n  name: one\n"),
	}

	t.Run("a part by artifact/part", func(t *testing.T) {
		rep := validateSet(t, append(base, doc("Holding", "h", "{project: q, artifact: a/rancher-backup-crd}", holdingSpec))...)

		assert.Empty(t, rep.Findings)
	})
	t.Run("the whole, each location naming the part it holds", func(t *testing.T) {
		whole := "  at:\n    - {file: f.yaml, key: .a, part: rancher-backup}\n    - {file: f.yaml, key: .b, part: rancher-backup-crd}\n  holds: {kind: release}\n"
		rep := validateSet(t, append(base, doc("Holding", "h", "{project: q, artifact: a}", whole))...)

		assert.Empty(t, rep.Findings)
	})
	for _, tt := range []struct{ name, ref, spec, path, want string }{
		{"the whole, a location naming no part", "a", "  at:\n    - {file: f.yaml, key: .a}\n    - {file: f.yaml, key: .b, part: rancher-backup-crd}\n  holds: {kind: release}\n", "spec.at[0].part", "required"},
		{"the whole, a location naming a part it does not have", "a", "  at:\n    - {file: f.yaml, key: .a, part: rancher-backup}\n    - {file: f.yaml, key: .b, part: nope}\n  holds: {kind: release}\n", "spec.at[1].part", `no part "nope"`},
		{"the whole, a part held nowhere", "a", "  at:\n    - {file: f.yaml, key: .a, part: rancher-backup}\n  holds: {kind: release}\n", "spec.at", `"rancher-backup-crd"`},
		{"a part on a Holding of one part", "a/rancher-backup", "  at: {file: f.yaml, key: .a, part: rancher-backup}\n  holds: {kind: release}\n", "spec.at.part", "whole Artifact with parts"},
		{"a part on a Holding of an Artifact with none", "one", "  at: {file: f.yaml, key: .a, part: one}\n  holds: {kind: release}\n", "spec.at.part", "whole Artifact with parts"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rep := validateSet(t, append(base, doc("Holding", "h", "{project: q, artifact: "+tt.ref+"}", tt.spec))...)

			assert.True(t, hasSetError(rep, `Holding "h"`, tt.path, tt.want), "%v", rep.Findings)
		})
	}
	for _, tt := range []struct{ name, ref, want string }{
		{"a part it does not have", "a/nope", `no part "nope"`},
		{"a part of an Artifact with none", "one/one", "has no parts"},
		{"a part of an Artifact that is missing", "nope/x", `no Artifact named "nope"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rep := validateSet(t, append(base, doc("Holding", "h", "{project: q, artifact: "+tt.ref+"}", holdingSpec))...)

			assert.True(t, hasSetError(rep, `Holding "h"`, "refs.artifact", tt.want), "%v", rep.Findings)
		})
	}
	t.Run("a part's name is unique in its stream", func(t *testing.T) {
		rep := validateSet(t, append(base, doc("Artifact", "b", "{stream: s}", "  kind: helmChart\n  name: rancher-backup\n"))...)

		assert.True(t, hasSetError(rep, `Artifact "b"`, "spec.name", `already an artifact of Stream "s"`), "%v", rep.Findings)
	})
}

func TestALandingIsOfAHelmChartOnBranchesWithAnIntake(t *testing.T) {
	charts := func(intake string) string {
		return doc("Project", "charts", "", "  repo: {name: acme/charts}\n  branches: {layout: perLine, lines: [{line: v2.16, branch: dev-v2.16}]"+intake+"}\n")
	}
	const intake = ", intake: {helmChart: {version: {file: \"packages/{chart}/package.yaml\", key: version}}}"
	base := []string{
		doc("RancherLines", "rancher", "", "  lines:\n    - id: v2.16\n"),
		doc("Project", "p", "", projectSpec),
		doc("Stream", "s", "{project: p}", streamSpec),
		doc("Artifact", "chart", "{stream: s}", "  kind: helmChart\n  name: c\n"),
		doc("Artifact", "img", "{stream: s}", artifactSpec),
	}
	landing := "  at: {file: f.yaml, key: .a}\n  holds: {kind: release}\n  landing: {pattern: upstreamPatch}\n"

	t.Run("a chart on branches with an intake", func(t *testing.T) {
		rep := validateSet(t, append(base, charts(intake), doc("Holding", "h", "{project: charts, artifact: chart}", landing))...)

		assert.Empty(t, rep.Findings)
	})
	t.Run("what is no chart", func(t *testing.T) {
		rep := validateSet(t, append(base, charts(intake), doc("Holding", "h", "{project: charts, artifact: img}", landing))...)

		assert.True(t, hasSetError(rep, `Holding "h"`, "spec.landing", "helmChart"), "%v", rep.Findings)
	})
	t.Run("branches with no intake", func(t *testing.T) {
		rep := validateSet(t, append(base, charts(""), doc("Holding", "h", "{project: charts, artifact: chart}", landing))...)

		assert.True(t, hasSetError(rep, `Holding "h"`, "spec.landing", "intake.helmChart"), "%v", rep.Findings)
	})
}

func TestALandingsNamesAreForItsEditsAndItsHoldersTitle(t *testing.T) {
	base := []string{
		doc("RancherLines", "rancher", "", "  lines:\n    - id: v2.16\n"),
		doc("Project", "p", "", projectSpec),
		doc("Stream", "s", "{project: p}", streamSpec),
		doc("Artifact", "chart", "{stream: s}", "  kind: helmChart\n  name: c\n"),
		doc("Artifact", "img", "{stream: s}", artifactSpec),
		doc("Project", "charts", "", "  repo: {name: acme/charts}\n  pullRequests: {title: \"[{branch}] {chart} {chartVersion}\"}\n  branches: {layout: perLine, lines: [{line: v2.16, branch: dev-v2.16}], intake: {helmChart: {version: {file: \"packages/{chart}/package.yaml\", key: version}}}}\n"),
		doc("Holding", "lands", "{project: charts, artifact: chart}", "  at: {file: f.yaml, key: .a}\n  holds: {kind: release}\n  landing: {pattern: upstreamPatch}\n"),
		doc("Holding", "plain", "{project: charts, artifact: img}", "  at: {file: g.yaml, key: .a}\n  holds: {kind: release}\n"),
	}
	uses := "  postEdit:\n    - {strategy: {name: x, with: {v: \"{chartBase}\", c: \"{chart}\", h: \"{heldChartBase}\", u: \"{heldUpstream}\"}}}\n"

	t.Run("an Edit of the landing and its holder's title", func(t *testing.T) {
		rep := validateSet(t, append(base, doc("Edit", "e", "{holding: lands}", uses))...)

		assert.Empty(t, rep.Findings)
	})
	t.Run("an Edit of no landing", func(t *testing.T) {
		rep := validateSet(t, append(base, doc("Edit", "e", "{holding: plain}", uses))...)

		assert.True(t, hasSetError(rep, `Edit "e"`, "spec.postEdit[0].strategy.with.v", "chartBase"), "%v", rep.Findings)
	})
	t.Run("a step that makes a landing's name again", func(t *testing.T) {
		rep := validateSet(t, append(base, doc("Edit", "e", "{holding: lands}", "  preEdit:\n    - {load: {holding: lands, as: chartBase}}\n  postEdit:\n    - {run: x}\n"))...)

		assert.True(t, hasSetError(rep, `Edit "e"`, "spec.preEdit[0].load.as", "chartBase"), "%v", rep.Findings)
	})
}

func TestAProjectDoesNotHoldSomethingOfItself(t *testing.T) {
	p := doc("Project", "p", "", projectSpec)
	s := doc("Stream", "s", "{project: p}", streamSpec)
	a := doc("Artifact", "a", "{stream: s}", artifactSpec)

	t.Run("a release", func(t *testing.T) {
		rep := validateSet(t, p, s, a, doc("Holding", "h", "{project: p, artifact: a}", holdingSpec))

		assert.True(t, hasSetError(rep, `Holding "h"`, "refs.artifact", "its own project"), "%v", rep.Findings)
	})
	t.Run("a commit", func(t *testing.T) {
		rep := validateSet(t, p, doc("Holding", "h", "{project: p, from: p}", "  at: {file: f.yaml, key: .a}\n  holds: {kind: commit}\n"))

		assert.True(t, hasSetError(rep, `Holding "h"`, "refs.from", "its own project"), "%v", rep.Findings)
	})
}

func TestACalverStreamNeedsASingleLayoutProject(t *testing.T) {
	lines := doc("RancherLines", "rancher", "", "  lines:\n    - id: v2.16\n")
	calver := doc("Stream", "s", "{project: p}", "  scheme: calverLineStage\n  lines: [{line: v2.16}]\n")

	t.Run("per line", func(t *testing.T) {
		rep := validateSet(t, lines, doc("Project", "p", "", projectSpec+"  branches:\n    layout: perLine\n    lines: [{line: v2.16, branch: x}]\n"), calver)

		assert.True(t, hasSetError(rep, `Stream "s"`, "spec.scheme", "layout single"), "%v", rep.Findings)
	})
	t.Run("single", func(t *testing.T) {
		rep := validateSet(t, lines, doc("Project", "p", "", projectSpec), calver)

		assert.Empty(t, rep.Findings)
	})
}

func TestTheStagesAHoldingNamesAreStagesOfTheProjectsInvolved(t *testing.T) {
	charts := doc("Project", "charts", "", "  repo: {name: acme/charts}\n  branches:\n    layout: perLine\n    stages: [dev, stable]\n    lines: [{line: v2.16, branch: {dev: d, stable: s}}]\n")
	assets := doc("Project", "assets", "", "  repo: {name: acme/assets}\n")
	assetsStream := doc("Stream", "assets", "{project: assets}", "  scheme: calverLineStage\n  lines: [{line: v2.16}]\n")
	chartStream := doc("Stream", "chart", "{project: charts}", "  scheme: chartVersion\n  lines: [{line: v2.16, floor: 111}]\n")
	chartArtifact := doc("Artifact", "chart-file", "{stream: chart}", "  kind: file\n  name: chart-{version}.tgz\n")
	holder := doc("Project", "holder", "", "  repo: {name: acme/holder}\n  branches:\n    layout: perLine\n    stages: [dev, stable]\n    lines: [{line: v2.16, branch: {dev: d, stable: s}}]\n")
	plain := doc("Project", "plain", "", "  repo: {name: acme/plain}\n")
	lines := doc("RancherLines", "rancher", "", "  lines:\n    - id: v2.16\n")
	at := "  at: {file: f.yaml, key: '.a.{stage}'}\n"

	t.Run("a stage of the holder", func(t *testing.T) {
		h := doc("Holding", "h", "{project: holder, artifact: chart-file}", at+"  holds: {kind: release, stage: dev}\n")

		assert.Empty(t, validateSet(t, lines, charts, holder, chartStream, chartArtifact, h).Findings)
	})
	t.Run("a stage the holder does not have", func(t *testing.T) {
		h := doc("Holding", "h", "{project: holder, artifact: chart-file}", at+"  holds: {kind: release, stage: nightly}\n")

		rep := validateSet(t, lines, charts, holder, chartStream, chartArtifact, h)

		assert.True(t, hasSetError(rep, `Holding "h"`, "spec.holds.stage", `"nightly" is not a stage of branches.stages`), "%v", rep.Findings)
	})
	t.Run("a stage of a holder with none", func(t *testing.T) {
		h := doc("Holding", "h", "{project: plain, artifact: chart-file}", at+"  holds: {kind: release, stage: dev}\n")

		rep := validateSet(t, lines, charts, chartStream, chartArtifact, plain, h)

		assert.True(t, hasSetError(rep, `Holding "h"`, "spec.holds.stage", "branches.stages"), "%v", rep.Findings)
	})
	t.Run("stages of the producer", func(t *testing.T) {
		h := doc("Holding", "h", "{project: assets, from: charts}", at+"  holds: {kind: commit, stages: [dev, stable]}\n")

		assert.Empty(t, validateSet(t, lines, charts, chartStream, assets, assetsStream, h).Findings)
	})
	t.Run("a stage the producer does not have", func(t *testing.T) {
		h := doc("Holding", "h", "{project: assets, from: charts}", at+"  holds: {kind: commit, stages: [dev, beta]}\n")

		rep := validateSet(t, lines, charts, chartStream, assets, assetsStream, h)

		assert.True(t, hasSetError(rep, `Holding "h"`, "spec.holds.stages[1]", `"beta" is not a stage of Project "charts"`), "%v", rep.Findings)
	})
}

func TestAStepFromTheProducerNeedsAProducerATeamManages(t *testing.T) {
	holder := doc("Project", "p", "", projectSpec)
	step := "  postEdit:\n    - {run: x, from: producer}\n"
	build := func(producer string) []string {
		return []string{
			doc("Teams", "rancher", "", "  teams: [{id: orbs, github: orbs}, {id: rst, github: cloudnative-security}]\n"),
			holder,
			doc("Project", "q", "", producer),
			doc("Stream", "s", "{project: q}", streamSpec),
			doc("Artifact", "a", "{stream: s}", artifactSpec),
			doc("Holding", "h", "{project: p, artifact: a}", holdingSpec),
			doc("Edit", "e", "{holding: h}", step),
		}
	}

	t.Run("a team manages it", func(t *testing.T) {
		assert.Empty(t, validateSet(t, build("  repo: {name: acme/b, managedBy: orbs}\n")...).Findings)
	})
	t.Run("a list of teams manages it", func(t *testing.T) {
		assert.Empty(t, validateSet(t, build("  repo: {name: acme/b, managedBy: [orbs, rst]}\n")...).Findings)
	})
	for name, repo := range map[string]string{
		"no team":         "  repo: {name: acme/b}\n",
		"shared":          "  repo: {name: acme/b, managedBy: shared}\n",
		"outside the org": "  repo: {name: acme/b, external: true}\n",
	} {
		t.Run(name, func(t *testing.T) {
			rep := validateSet(t, build(repo)...)

			assert.True(t, hasSetError(rep, `Edit "e"`, "spec.postEdit[0].from", `no team manages Project "q"`), "%v", rep.Findings)
		})
	}
}

func TestAGoBumpEditNeedsAHoldingInTheGoModFormat(t *testing.T) {
	base := []string{
		doc("Project", "p", "", projectSpec),
		doc("Project", "q", "", "  repo: {name: acme/b}\n"),
		doc("Stream", "s", "{project: p}", streamSpec),
		doc("Artifact", "a", "{stream: s}", "  kind: gomod\n  name: github.com/acme/a\n"),
	}
	yamlHolding := doc("Holding", "yaml-holds", "{project: q, artifact: a}", holdingSpec)
	goHolding := doc("Holding", "go-holds", "{project: q, artifact: a}", "  at: {file: go.mod, key: github.com/acme/a, format: gomod}\n  holds: {kind: release, form: \"{bareTag}\"}\n")
	mixedHolding := doc("Holding", "mixed-holds", "{project: q, artifact: a}", "  at:\n    - {file: other.yaml, key: .a}\n    - {file: go.mod, key: github.com/acme/a, format: gomod}\n  holds: {kind: release, form: \"{bareTag}\"}\n")
	edit := func(holdings, strategy string) string {
		return doc("Edit", "e", "{holding: "+holdings+"}", "  action: {name: "+strategy+"}\n")
	}

	t.Run("over a holding in the yaml format", func(t *testing.T) {
		rep := validateSet(t, append(base, yamlHolding, edit("yaml-holds", "goBump"))...)

		assert.True(t, hasSetError(rep, `Edit "e"`, "refs.holding", "gomod"), "%v", rep.Findings)
	})
	t.Run("over a holding in the gomod format", func(t *testing.T) {
		rep := validateSet(t, append(base, goHolding, edit("go-holds", "goBump"))...)

		assert.Empty(t, rep.Findings)
	})
	t.Run("over a holding with one location of each", func(t *testing.T) {
		rep := validateSet(t, append(base, mixedHolding, edit("mixed-holds", "goBump"))...)

		assert.Empty(t, rep.Findings)
	})
	t.Run("over several, one of them in the gomod format", func(t *testing.T) {
		rep := validateSet(t, append(base, yamlHolding, goHolding, edit("[yaml-holds, go-holds]", "goBump"))...)

		assert.Empty(t, rep.Findings)
	})
	t.Run("another strategy has no such need", func(t *testing.T) {
		rep := validateSet(t, append(base, yamlHolding, edit("yaml-holds", "chartsReleaseEntry"))...)

		assert.Empty(t, rep.Findings)
	})
}

// pinWorld is a producer with a stream and two Go modules, the first of which pins
// the second, and one more producer a Go module of its own.
func pinWorld(extra ...string) []string {
	const gomod = "  kind: gomod\n  name: github.com/acme/"
	docs := []string{
		doc("Project", "wr", "", "  repo: {name: acme/wr}\n"),
		doc("Project", "la", "", "  repo: {name: acme/la}\n"),
		doc("Stream", "wr", "{project: wr}", streamSpec),
		doc("Stream", "la", "{project: la}", streamSpec),
		doc("Artifact", "la-mod", "{stream: la}", gomod+"la\n"),
		doc("Artifact", "la-img", "{stream: la}", artifactSpec),
	}
	return append(docs, extra...)
}

func TestAPinOfAGoModuleOnAGoModuleIsValid(t *testing.T) {
	rep := validateSet(t, pinWorld(doc("Artifact", "wr-mod", "{stream: wr, pins: la-mod}", "  kind: gomod\n  name: github.com/acme/wr\n"))...)

	assert.Empty(t, rep.Findings)
}

func TestAPinNeedsAnArtifactThatExistsAndIsAGoModule(t *testing.T) {
	const wr = "  kind: gomod\n  name: github.com/acme/wr\n"

	rep := validateSet(t, pinWorld(doc("Artifact", "wr-mod", "{stream: wr, pins: la-img}", wr))...)
	assert.True(t, hasSetError(rep, `Artifact "wr-mod"`, "refs.pins[0]", "gomod"), "%v", rep.Findings)

	rep = validateSet(t, pinWorld(doc("Artifact", "wr-mod", "{stream: wr, pins: nope}", wr))...)
	assert.True(t, hasSetError(rep, `Artifact "wr-mod"`, "refs.pins[0]", `no Artifact named "nope"`), "%v", rep.Findings)
}

func TestAnArtifactCannotPinItselfOrCircle(t *testing.T) {
	const wr = "  kind: gomod\n  name: github.com/acme/wr\n"

	rep := validateSet(t, pinWorld(doc("Artifact", "wr-mod", "{stream: wr, pins: wr-mod}", wr))...)
	assert.True(t, hasSetError(rep, `Artifact "wr-mod"`, "refs.pins[0]", "itself"), "%v", rep.Findings)

	world := pinWorld(
		doc("Artifact", "wr-mod", "{stream: wr, pins: la-pin}", wr),
		doc("Artifact", "la-pin", "{stream: la, pins: wr-mod}", "  kind: gomod\n  name: github.com/acme/lb\n"),
	)
	rep = validateSet(t, world...)
	assert.True(t, hasSetError(rep, `Artifact "wr-mod"`, "refs.pins", "cycle"), "%v", rep.Findings)
	assert.True(t, hasSetError(rep, `Artifact "la-pin"`, "refs.pins", "cycle"), "%v", rep.Findings)
}

// pinned is a consumer that holds a Go module that pins another: bro holds
// wr-mod for v2.15 and newer, and the pin makes a virtual Holding of la-mod there.
func pinned(extra ...string) []string {
	const gomodAt = "  at: {file: go.mod, key: github.com/acme/%s, format: gomod}\n  holds: {kind: release, form: \"{bareTag}\", accept: all, lines: %s}\n"
	docs := []string{
		doc("RancherLines", "rancher", "", "  lines:\n    - id: v2.16\n    - id: v2.15\n    - id: v2.14\n"),
		doc("Project", "wr", "", "  repo: {name: acme/wr}\n"),
		doc("Project", "la", "", "  repo: {name: acme/la}\n"),
		doc("Project", "bro", "", "  repo: {name: acme/bro}\n  branches:\n    layout: perLine\n    lines: [{line: v2.16}, {line: v2.15, branch: r15}, {line: v2.14, branch: r14}]\n"),
		doc("Stream", "wr", "{project: wr}", streamSpec),
		doc("Stream", "la", "{project: la}", streamSpec),
		doc("Artifact", "la-mod", "{stream: la}", "  kind: gomod\n  name: github.com/acme/la\n"),
		doc("Artifact", "wr-mod", "{stream: wr, pins: la-mod}", "  kind: gomod\n  name: github.com/acme/wr\n"),
		doc("Holding", "bro-holds-wr", "{project: bro, artifact: wr-mod}", fmt.Sprintf(gomodAt, "wr", "{since: v2.15}")),
	}
	return append(docs, extra...)
}

func explicitLasso(name, file, lines string) string {
	return doc("Holding", name, "{project: bro, artifact: la-mod}",
		"  at: {file: "+file+", key: github.com/acme/la, format: gomod}\n  holds: {kind: release, form: \"{bareTag}\", accept: all, lines: "+lines+"}\n")
}

func TestAPinWithNoExplicitHoldingOfThePinnedModuleIsValid(t *testing.T) {
	rep := validateSet(t, pinned()...)

	assert.Empty(t, rep.Findings)
}

func TestAnExplicitHoldingThatOverlapsAVirtualOneIsAnError(t *testing.T) {
	rep := validateSet(t, pinned(explicitLasso("bro-holds-la", "go.mod", "{}"))...)

	require.Error(t, rep.Err())
	assert.True(t, hasSetError(rep, `Holding "bro-holds-la"`, "spec.at", "virtual"), "%v", rep.Findings)
	assert.True(t, hasSetError(rep, `Holding "bro-holds-la"`, "spec.at", `"bro-holds-wr"`), "it names the Holding the pin comes from: %v", rep.Findings)
}

func TestAnExplicitHoldingForTheLinesNoPinCoversIsValid(t *testing.T) {
	rep := validateSet(t, pinned(explicitLasso("bro-holds-la", "go.mod", "{until: v2.14}"))...)

	assert.Empty(t, rep.Findings, "the wrangler Holding is for v2.15 and newer")
}

func TestAnExplicitHoldingOfAnotherFileIsValid(t *testing.T) {
	rep := validateSet(t, pinned(explicitLasso("bro-holds-la", "tool/go.mod", "{}"))...)

	assert.Empty(t, rep.Findings)
}

func TestTwoPinsOfOneModuleInOnePlaceOverlap(t *testing.T) {
	rep := validateSet(t, pinned(
		doc("Stream", "wr2", "{project: wr}", streamSpec+"  tagPattern: \"w*\"\n"),
		doc("Artifact", "wr2-mod", "{stream: wr2, pins: la-mod}", "  kind: gomod\n  name: github.com/acme/wr2\n"),
		doc("Holding", "bro-holds-wr2", "{project: bro, artifact: wr2-mod}", "  at: {file: go.mod, key: github.com/acme/wr2, format: gomod}\n  holds: {kind: release, form: \"{bareTag}\", accept: all, lines: {until: v2.15}}\n"),
	)...)

	require.Error(t, rep.Err())
	assert.True(t, hasSetError(rep, `Holding "bro-holds-wr2"`, "refs.artifact", "virtual"), "%v", rep.Findings)
}

func TestTwoPinsOfOneModuleForDifferentLinesDoNotOverlap(t *testing.T) {
	rep := validateSet(t, pinned(
		doc("Stream", "wr2", "{project: wr}", streamSpec+"  tagPattern: \"w*\"\n"),
		doc("Artifact", "wr2-mod", "{stream: wr2, pins: la-mod}", "  kind: gomod\n  name: github.com/acme/wr2\n"),
		doc("Holding", "bro-holds-wr2", "{project: bro, artifact: wr2-mod}", "  at: {file: go.mod, key: github.com/acme/wr2, format: gomod}\n  holds: {kind: release, form: \"{bareTag}\", accept: all, lines: {until: v2.14}}\n"),
	)...)

	assert.Empty(t, rep.Findings)
}

func TestEveryTeamAManagedByNamesIsInTeams(t *testing.T) {
	teams := doc("Teams", "rancher", "", "  teams:\n    - {id: orbs, github: orbs}\n    - {id: rst, github: cloudnative-security}\n")
	project := func(by string) string { return doc("Project", "p", "", "  repo: {name: acme/a, managedBy: "+by+"}\n") }

	for name, by := range map[string]string{"one": "orbs", "a list": "[orbs, rst]", "shared alone": "shared"} {
		t.Run(name+" is known", func(t *testing.T) {
			assert.Empty(t, validateSet(t, teams, project(by)).Findings)
		})
	}
	t.Run("an id that is not in Teams", func(t *testing.T) {
		rep := validateSet(t, teams, project("[orbs, hostbusters]"))

		assert.True(t, hasSetError(rep, `Project "p"`, "spec.repo.managedBy[1]", "hostbusters is not in Teams"), "%v", rep.Findings)
	})
	t.Run("a project that names no team needs no Teams", func(t *testing.T) {
		assert.Empty(t, validateSet(t, doc("Project", "p", "", projectSpec)).Findings)
	})
	t.Run("no Teams document at all", func(t *testing.T) {
		rep := validateSet(t, project("orbs"))

		assert.True(t, hasSetError(rep, `Project "p"`, "spec.repo.managedBy[0]", "orbs is not in Teams"), "%v", rep.Findings)
	})
}

func TestThereIsOneTeamsDocument(t *testing.T) {
	teams := func(name string) string {
		return doc("Teams", name, "", "  teams: [{id: orbs, github: orbs}]\n")
	}

	rep := validateSet(t, teams("rancher"), teams("other"))

	assert.True(t, hasSetError(rep, `Teams "other"`, "spec", "only one Teams document"), "%v", rep.Findings)
}
