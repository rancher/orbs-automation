package v1alpha2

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
			"    - {strategy: {name: removeIt, with: {base: \"{oldBase}\", tag: \"{tag}\"}}}\n"+
			"  strategy: {name: bumpIt, with: {chartBase: \"{chartBase}\", version: \"{version}\"}}\n")...)

	assert.Empty(t, rep.Findings)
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
			"  strategy: {name: s}\n",
			"refs.holding", "h-base"},
		{"an ownVersion computed twice", "{holding: [h-url, h-base]}",
			"  preEdit:\n" + loadBase + loadURL + computeBase + "    - {compute: {holding: h-base, rule: r, as: again}}\n",
			"spec.preEdit[3].compute.holding", "twice"},
		{"a name used before the step that makes it", "{holding: [h-url, h-base]}",
			"  preEdit:\n    - {compute: {holding: h-base, rule: r, base: \"{oldBase}\", as: c}}\n" + loadBase,
			"spec.preEdit[0].compute.base", "oldBase"},
		{"a strategy value with a name nothing makes", "{holding: [h-url]}",
			"  strategy: {name: s, with: {chartBase: \"{nope}\"}}\n",
			"spec.strategy.with.chartBase", "nope"},
		{"a step's strategy value with a name made after it", "{holding: [h-url]}",
			"  preEdit:\n    - {strategy: {name: s, with: {up: \"{oldUp}\"}}}\n" + loadURL,
			"spec.preEdit[0].strategy.with.up", "oldUp"},
		{"a name made twice", "{holding: [h-url, h-base]}",
			"  preEdit:\n" + loadBase + "    - {load: {holding: h-url, as: oldBase}}\n    - {compute: {holding: h-base, rule: r, as: c}}\n",
			"spec.preEdit[1].load.as", "twice"},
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
