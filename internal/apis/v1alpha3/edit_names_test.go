package v1alpha3

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// editNamesSet is a holder with a release holding of an image and one of a chart
// that is a landing, on branches with an intake, and the Edit given.
func editNamesSet(t *testing.T, refs, spec string) []string {
	t.Helper()
	return []string{
		doc("RancherLines", "rancher", "", "  lines:\n    - id: v2.16\n"),
		doc("Project", "p", "", "  repo: {name: acme/a}\n  branches: {layout: perLine, lines: [{line: v2.16, branch: dev-v2.16}], intake: {helmChart: {version: {file: \"packages/<% chart %>/package.yaml\", key: version}}}}\n"),
		doc("Project", "q", "", "  repo: {name: acme/b}\n"),
		doc("Stream", "s", "{project: q}", streamSpec),
		doc("Artifact", "a", "{stream: s}", artifactSpec),
		doc("Artifact", "c", "{stream: s}", "  kind: helmChart\n  name: c\n"),
		doc("Holding", "h-image", "{project: p, artifact: a}", holdingSpec),
		doc("Holding", "h-chart", "{project: p, artifact: c}", "  at: {file: f.yaml, key: .url}\n  holds: {kind: release, form: \"<% url %>\"}\n  landing: {pattern: upstreamPatch}\n"),
		doc("Edit", "e", refs, spec),
	}
}

func TestAnEditThatUsesTheReleaseAndItsLandingsNamesIsFine(t *testing.T) {
	rep := validateSet(t, editNamesSet(t, "{holding: [h-chart]}",
		"  preEdit:\n    - {strategy: {name: removeIt, with: {base: \"<% heldChartBase %>\", tag: \"<% tag %>\", charts: [\"<% chart %>\", \"<% chart %>-crd\"]}}}\n"+
			"  action: {name: bumpIt, with: {chartBase: \"<% chartBase %>\", version: \"<% version %>\"}}\n"+
			"  postEdit:\n    - {run: [make, prepare, \"PACKAGE=<% chart %>\", \"BASE=<% chartBase %>\"]}\n")...)

	assert.Empty(t, rep.Findings)
}

func TestAPullRequestTitleMayUseTheNamesOfTheProjectsLanding(t *testing.T) {
	withTitle := func(project, title string) []string {
		docs := editNamesSet(t, "{holding: [h-chart]}", "  postEdit:\n    - {run: x}\n")
		docs = append(docs, doc("Project", project, "", "  repo: {name: acme/"+project+"}\n  pullRequests: {title: \""+title+"\"}\n"))
		return docs
	}

	t.Run("the project's landing's names", func(t *testing.T) {
		docs := editNamesSet(t, "{holding: [h-chart]}", "  postEdit:\n    - {run: x}\n")
		docs[1] = doc("Project", "p", "", "  repo: {name: acme/a}\n  pullRequests: {title: \"[<% branch %>] <% chart %> <% chartBase %>+up<% version %>\"}\n  branches: {layout: perLine, lines: [{line: v2.16, branch: dev-v2.16}], intake: {helmChart: {version: {file: \"packages/<% chart %>/package.yaml\", key: version}}}}\n")

		assert.Empty(t, validateSet(t, docs...).Findings)
	})
	t.Run("a name nothing gives", func(t *testing.T) {
		rep := validateSet(t, withTitle("other", "[<% branch %>] <% nope %>")...)

		assert.True(t, hasSetError(rep, `Project "other"`, "spec.pullRequests.title", "nope"), "%v", rep.Findings)
	})
	t.Run("a landing's name in a project that holds no landing", func(t *testing.T) {
		rep := validateSet(t, withTitle("other", "<% chartBase %>")...)

		assert.True(t, hasSetError(rep, `Project "other"`, "spec.pullRequests.title", "chartBase"), "%v", rep.Findings)
	})
}

func TestAnEditsTemplatesUseOnlyTheReleaseAndItsLandingsNames(t *testing.T) {
	tests := []struct {
		name, refs, spec, path, want string
	}{
		{"a strategy value with a name nothing gives", "{holding: [h-image]}",
			"  action: {name: s, with: {chartBase: \"<% nope %>\"}}\n",
			"spec.action.with.chartBase", "nope"},
		{"an item of a strategy's list with a name nothing gives", "{holding: [h-image]}",
			"  action: {name: s, with: {charts: [a, \"<% nope %>\"]}}\n",
			"spec.action.with.charts[1]", "nope"},
		{"a step's argument with a name nothing gives", "{holding: [h-image]}",
			"  postEdit:\n    - {run: [make, \"PACKAGE=<% nope %>\"]}\n",
			"spec.postEdit[0].run[1]", "nope"},
		{"a preEdit argument with a name nothing gives", "{holding: [h-image]}",
			"  preEdit:\n    - {run: [echo, \"<% nope %>\"]}\n  postEdit:\n    - {run: x}\n",
			"spec.preEdit[0].run[1]", "nope"},
		{"a step's commit with a name nothing gives", "{holding: [h-image]}",
			"  postEdit:\n    - {run: x, commitTitle: \"Refresh <% nope %>\"}\n",
			"spec.postEdit[0].commitTitle", "nope"},
		{"the write's commit title with a name nothing gives", "{holding: [h-image]}",
			"  action: {commitTitle: \"Update <% nope %>\"}\n",
			"spec.action.commitTitle", "nope"},
		{"a postEdit strategy's commit with a name nothing gives", "{holding: [h-image]}",
			"  postEdit:\n    - {strategy: {name: s, commitTitle: \"List <% nope %>\"}}\n",
			"spec.postEdit[0].strategy.commitTitle", "nope"},
		{"a landing's name in an Edit of no landing", "{holding: [h-image]}",
			"  postEdit:\n    - {run: [make, \"PACKAGE=<% chart %>\"]}\n",
			"spec.postEdit[0].run[1]", "chart"},
		{"the subject, which is gone", "{holding: [h-chart]}",
			"  postEdit:\n    - {run: [make, \"PACKAGE=<% subject %>\"]}\n",
			"spec.postEdit[0].run[1]", "subject"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep := validateSet(t, editNamesSet(t, tt.refs, tt.spec)...)

			assert.True(t, hasSetError(rep, `Edit "e"`, tt.path, tt.want), "want an error at %s containing %q, got %v", tt.path, tt.want, rep.Findings)
		})
	}
}
