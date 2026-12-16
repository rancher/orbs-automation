package v1alpha3

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// editNamesSet is a holder with a release holding and an ownVersion holding of one
// artifact, and the Edit given.
func editNamesSet(t *testing.T, refs, spec string) []string {
	t.Helper()
	return []string{
		doc("Project", "p", "", projectSpec),
		doc("Project", "q", "", "  repo: {name: acme/b}\n"),
		doc("Stream", "s", "{project: q}", streamSpec),
		doc("Artifact", "a", "{stream: s}", artifactSpec),
		doc("Holding", "h-url", "{project: p, artifact: a}", holdingSpec),
		doc("Holding", "h-base", "{project: p, artifact: a}", "  at: {file: f.yaml, key: .version}\n  holds: {kind: ownVersion}\n"),
		doc("Edit", "e", refs, spec),
	}
}

const (
	loadBase    = "    - {load: {holding: h-base, as: oldBase}}\n"
	loadURL     = "    - {load: {holding: h-url, as: oldUp}}\n"
	computeBase = "    - {compute: {holding: h-base, rule: followUpstream, base: \"{oldBase}\", from: \"{oldUp}\", as: chartBase}}\n"
)

func TestAnEditWhoseNamesComeBeforeTheyAreUsedIsFine(t *testing.T) {
	rep := validateSet(t, editNamesSet(t, "{holding: [h-url, h-base]}",
		"  preEdit:\n"+loadBase+loadURL+computeBase+
			"    - {strategy: {name: removeIt, with: {base: \"{oldBase}\", tag: \"{tag}\", charts: [\"{subject}\", \"{subject}-crd\"]}}}\n"+
			"  action: {name: bumpIt, with: {chartBase: \"{chartBase}\", version: \"{version}\"}}\n"+
			"  postEdit:\n    - {run: [make, prepare, \"PACKAGE={subject}\", \"BASE={chartBase}\"]}\n")...)

	assert.Empty(t, rep.Findings)
}

func TestAPullRequestTitleMayUseTheNamesTheProjectsEditsMake(t *testing.T) {
	withTitle := func(title string) []string {
		docs := editNamesSet(t, "{holding: [h-url, h-base]}", "  preEdit:\n"+loadBase+loadURL+computeBase)
		docs[0] = doc("Project", "p", "", projectSpec+"  pullRequests: {title: \""+title+"\"}\n")
		return docs
	}

	t.Run("a name an Edit of the project makes", func(t *testing.T) {
		assert.Empty(t, validateSet(t, withTitle("[{branch}] {chartBase}+up{version}")...).Findings)
	})
	t.Run("a name nothing makes", func(t *testing.T) {
		rep := validateSet(t, withTitle("[{branch}] {nope}")...)

		assert.True(t, hasSetError(rep, `Project "p"`, "spec.pullRequests.title", "nope"), "%v", rep.Findings)
	})
	t.Run("a name only another project's Edit makes", func(t *testing.T) {
		docs := withTitle("{chartBase}")
		docs = append(docs, doc("Project", "other", "", "  repo: {name: acme/other}\n  pullRequests: {title: \"{chartBase}\"}\n"))

		rep := validateSet(t, docs...)

		assert.True(t, hasSetError(rep, `Project "other"`, "spec.pullRequests.title", "chartBase"), "%v", rep.Findings)
		assert.False(t, hasSetError(rep, `Project "p"`, "spec.pullRequests.title", "chartBase"))
	})
}

func TestAnEditsNamesAndHoldingsRules(t *testing.T) {
	tests := []struct {
		name, refs, spec, path, want string
	}{
		{"a load of a holding the Edit does not ref", "{holding: [h-base]}",
			"  preEdit:\n" + loadURL + loadBase + "    - {compute: {holding: h-base, rule: r, base: \"{oldBase}\", as: c}}\n",
			"spec.preEdit[0].load.holding", "refs"},
		{"a compute of a release holding", "{holding: [h-url, h-base]}",
			"  preEdit:\n    - {compute: {holding: h-url, rule: r, as: c}}\n" + computeBase,
			"spec.preEdit[0].compute.holding", "ownVersion"},
		{"an ownVersion that nothing computes", "{holding: [h-url, h-base]}",
			"  action: {name: s}\n",
			"refs.holding", "h-base"},
		{"an ownVersion computed twice", "{holding: [h-url, h-base]}",
			"  preEdit:\n" + loadBase + loadURL + computeBase + "    - {compute: {holding: h-base, rule: r, as: again}}\n",
			"spec.preEdit[3].compute.holding", "twice"},
		{"a name used before the step that makes it", "{holding: [h-url, h-base]}",
			"  preEdit:\n    - {compute: {holding: h-base, rule: r, base: \"{oldBase}\", as: c}}\n" + loadBase,
			"spec.preEdit[0].compute.base", "oldBase"},
		{"a strategy value with a name nothing makes", "{holding: [h-url]}",
			"  action: {name: s, with: {chartBase: \"{nope}\"}}\n",
			"spec.action.with.chartBase", "nope"},
		{"an item of a strategy's list with a name nothing makes", "{holding: [h-url]}",
			"  action: {name: s, with: {charts: [a, \"{nope}\"]}}\n",
			"spec.action.with.charts[1]", "nope"},
		{"a step's strategy value with a name made after it", "{holding: [h-url]}",
			"  preEdit:\n    - {strategy: {name: s, with: {up: \"{oldUp}\"}}}\n" + loadURL,
			"spec.preEdit[0].strategy.with.up", "oldUp"},
		{"a name made twice", "{holding: [h-url, h-base]}",
			"  preEdit:\n" + loadBase + "    - {load: {holding: h-url, as: oldBase}}\n    - {compute: {holding: h-base, rule: r, as: c}}\n",
			"spec.preEdit[1].load.as", "twice"},
		{"a step's argument with a name nothing makes", "{holding: [h-url]}",
			"  postEdit:\n    - {run: [make, \"PACKAGE={nope}\"]}\n",
			"spec.postEdit[0].run[1]", "nope"},
		{"a preEdit argument with a name made after it", "{holding: [h-url]}",
			"  preEdit:\n    - {run: [echo, \"{oldUp}\"]}\n" + loadURL,
			"spec.preEdit[0].run[1]", "oldUp"},
		{"a step's commit with a name nothing makes", "{holding: [h-url]}",
			"  postEdit:\n    - {run: x, commitTitle: \"Refresh {nope}\"}\n",
			"spec.postEdit[0].commitTitle", "nope"},
		{"a strategy's commit with a name nothing makes", "{holding: [h-url]}",
			"  action: {name: s, commitTitle: \"List {nope}\"}\n",
			"spec.action.commitTitle", "nope"},
		{"the write's commit title with a name nothing makes", "{holding: [h-url]}",
			"  action: {commitTitle: \"Update {nope}\"}\n",
			"spec.action.commitTitle", "nope"},
		{"a postEdit strategy value with a name nothing makes", "{holding: [h-url]}",
			"  postEdit:\n    - {strategy: {name: s, with: {chartBase: \"{nope}\"}}}\n",
			"spec.postEdit[0].strategy.with.chartBase", "nope"},
		{"a postEdit strategy's commit with a name nothing makes", "{holding: [h-url]}",
			"  postEdit:\n    - {strategy: {name: s, commitTitle: \"List {nope}\"}}\n",
			"spec.postEdit[0].strategy.commitTitle", "nope"},
		{"a name that is the subject", "{holding: [h-url, h-base]}",
			"  preEdit:\n    - {load: {holding: h-url, as: subject}}\n    - {compute: {holding: h-base, rule: r, as: c}}\n",
			"spec.preEdit[0].load.as", "subject"},
		{"a name that is a variable of the release", "{holding: [h-url, h-base]}",
			"  preEdit:\n    - {load: {holding: h-url, as: version}}\n    - {compute: {holding: h-base, rule: r, as: c}}\n",
			"spec.preEdit[0].load.as", "release"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep := validateSet(t, editNamesSet(t, tt.refs, tt.spec)...)

			assert.True(t, hasSetError(rep, `Edit "e"`, tt.path, tt.want), "want an error at %s containing %q, got %v", tt.path, tt.want, rep.Findings)
		})
	}
}
