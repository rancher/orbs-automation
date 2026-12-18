package v1alpha3

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func stepDoc(spec string) string {
	return "apiVersion: mechanics.gero/v1alpha3\nkind: Step\nname: s\nspec:\n" + spec
}

func TestAValidStepHasNoFindings(t *testing.T) {
	for name, spec := range map[string]string{
		"steps":            "  steps:\n    - {run: [make, clean], commitTitle: \"Refresh <% chart %>\"}\n",
		"inputs and steps": "  inputs: [patchFile, appVersion]\n  steps:\n    - strategy: {name: setValue, with: {file: \"<% patchFile %>\", format: regex, key: 'v: (\\S+)', value: \"<% appVersion %>\"}}\n      joinNext: true\n    - {run: [make, patch]}\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, rep := decodeReport(t, stepDoc(spec))

			assert.Empty(t, rep.Findings)
		})
	}
}

func TestStepRules(t *testing.T) {
	tests := []struct {
		name, spec, path, want string
	}{
		{"no steps", "  inputs: [a]\n", "spec.steps", "at least one"},
		{"an input that is no name", "  inputs: [patch file]\n  steps:\n    - {run: x}\n", "spec.inputs[0]", "name"},
		{"an input listed twice", "  inputs: [a, a]\n  steps:\n    - {run: x}\n", "spec.inputs[1]", "twice"},
		{"an input that is a name of the context", "  inputs: [version]\n  steps:\n    - {run: x}\n", "spec.inputs[0]", "version"},
		{"a step that uses another Step", "  steps:\n    - {uses: {name: other}}\n", "spec.steps[0].uses", "no other Step"},
		{"a step that is two kinds", "  steps:\n    - {run: x, strategy: {name: s}}\n", "spec.steps[0]", "one or the other"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, rep := decodeReport(t, stepDoc(tt.spec))

			assert.True(t, hasError(rep, tt.path, tt.want), "want an error at %s containing %q, got %v", tt.path, tt.want, rep.Findings)
		})
	}
}

func TestAUsesStepRules(t *testing.T) {
	tests := []struct {
		name, spec, path, want string
	}{
		{"a uses with no name", "  postEdit:\n    - {uses: {with: {a: b}}}\n", "spec.postEdit[0].uses.name", "required"},
		{"a step that runs and uses", "  postEdit:\n    - {run: x, uses: {name: s}}\n", "spec.postEdit[0]", "one or the other"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, rep := decodeReport(t, "apiVersion: mechanics.gero/v1alpha3\nkind: Edit\nname: e\nrefs: {holding: h}\nspec:\n"+tt.spec)

			assert.True(t, hasError(rep, tt.path, tt.want), "want an error at %s containing %q, got %v", tt.path, tt.want, rep.Findings)
		})
	}
}

// usesSet is a holder of an image and of a chart that is a landing, the Step
// given, and an Edit of the holding given with the postEdit given.
func usesSet(t *testing.T, step, holding, postEdit string) []string {
	t.Helper()
	return append(editNamesSet(t, "{holding: ["+holding+"]}", "  postEdit:\n"+postEdit), stepDoc(step))
}

func TestAnEditUsesAStepThatExistsWithEachOfItsInputs(t *testing.T) {
	step := "  inputs: [patchFile]\n  steps:\n    - {run: [echo, \"<% patchFile %>\", \"<% chart %>\"], commitTitle: \"Refresh <% chart %>\"}\n"

	t.Run("the Step, each input given", func(t *testing.T) {
		rep := validateSet(t, usesSet(t, step, "h-chart", "    - {uses: {name: s, with: {patchFile: \"p/<% version %>\"}}}\n")...)

		assert.Empty(t, rep.Findings)
	})
	for _, tt := range []struct{ name, holding, postEdit, path, want string }{
		{"a Step that is not there", "h-chart", "    - {uses: {name: nope}}\n", "spec.postEdit[0].uses.name", `no Step named "nope"`},
		{"an input not given", "h-chart", "    - {uses: {name: s}}\n", "spec.postEdit[0].uses.with", "patchFile"},
		{"a value for no input", "h-chart", "    - {uses: {name: s, with: {patchFile: a, colour: red}}}\n", "spec.postEdit[0].uses.with.colour", "input"},
		{"a value with a name nothing gives", "h-chart", "    - {uses: {name: s, with: {patchFile: \"<% nope %>\"}}}\n", "spec.postEdit[0].uses.with.patchFile", "nope"},
		{"a Step reading a landing's name in an Edit of no landing", "h-image", "    - {uses: {name: s, with: {patchFile: a}}}\n", "spec.postEdit[0].uses", "chart"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rep := validateSet(t, usesSet(t, step, tt.holding, tt.postEdit)...)

			assert.True(t, hasSetError(rep, `Edit "e"`, tt.path, tt.want), "want an error at %s containing %q, got %v", tt.path, tt.want, rep.Findings)
		})
	}
	t.Run("a Step whose last step joins, used last", func(t *testing.T) {
		joins := "  steps:\n    - {run: x, joinNext: true}\n"
		rep := validateSet(t, usesSet(t, joins, "h-chart", "    - {uses: {name: s}}\n")...)

		assert.True(t, hasSetError(rep, `Edit "e"`, "spec.postEdit[0].uses", "join"), "%v", rep.Findings)
	})
}
