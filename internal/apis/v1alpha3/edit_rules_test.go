package v1alpha3

import (
	"testing"

	"github.com/rancher/orbs-automation/internal/platform/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func editDoc(spec string) string {
	return "apiVersion: mechanics.gero/v1alpha3\nkind: Edit\nname: e\nrefs: {holding: h}\nspec:\n" + spec
}

func loadEdit(t *testing.T, spec string) (*Edit, config.Report) {
	t.Helper()
	objs, rep := decodeReport(t, editDoc(spec))
	if len(objs) == 0 {
		return nil, rep
	}
	require.Len(t, objs, 1)
	return objs[0].(*Edit), rep
}

func TestAValidEditHasNoFindings(t *testing.T) {
	for name, spec := range map[string]string{
		"a step after":            "  postEdit:\n    - {run: scripts/generate-buildconfig}\n",
		"a step before":           "  preEdit:\n    - {run: [make, prepare]}\n",
		"a step for some lines":   "  postEdit:\n    - {run: scripts/regen, since: v2.14, until: v2.16}\n",
		"a strategy with values":  "  action: {name: chartsReleaseEntry, with: {package: rancher-backup}}\n",
		"a strategy alone":        "  action: {name: chartsReleaseEntry}\n",
		"the write's title alone": "  action: {commitTitle: \"Update {subject} package.yaml for {tag}\"}\n",
		"a strategy step before":  "  preEdit:\n    - {strategy: {name: chartsRemovePreviousRC, with: {charts: a}}}\n    - {run: [make, prepare]}\n",
		"a strategy step after":   "  postEdit:\n    - {strategy: {name: setValue, with: {file: f.yaml}}}\n    - {run: [make, charts]}\n",
		"a load and a compute":    "  preEdit:\n    - {load: {holding: h-base, as: oldBase}}\n    - {compute: {holding: h-base, rule: followUpstream, base: \"{oldBase}\", from: \"{version}\", as: chartBase}}\n",
	} {
		t.Run(name, func(t *testing.T) {
			e, rep := loadEdit(t, spec)

			assert.Empty(t, rep.Findings)
			assert.NotNil(t, e)
		})
	}
}

func TestEditRules(t *testing.T) {
	tests := []struct {
		name, spec, path, want string
	}{
		{"nothing to do", "  env: {}\n", "spec", "preEdit, postEdit or action"},
		{"a strategy that is not a name", "  action: {name: \"bump it\"}\n", "spec.action.name", "name"},
		{"a strategy with no name", "  action: {with: {package: a}}\n", "spec.action.name", "required"},
		{"a step that runs nothing", "  postEdit:\n    - {since: v2.14}\n", "spec.postEdit[0].run", "required"},
		{"a step that is a program and a strategy", "  preEdit:\n    - {run: x, strategy: {name: s}}\n", "spec.preEdit[0]", "one or the other"},
		{"a strategy step with no name", "  preEdit:\n    - {strategy: {with: {a: b}}}\n", "spec.preEdit[0].strategy.name", "required"},
		{"a strategy step from a repo", "  preEdit:\n    - {strategy: {name: s}, from: producer}\n", "spec.preEdit[0].from", "program"},
		{"a step that is a load and a program", "  preEdit:\n    - {run: x, load: {holding: h, as: a}}\n", "spec.preEdit[0]", "one or the other"},
		{"a load after the write", "  postEdit:\n    - {load: {holding: h, as: a}}\n", "spec.postEdit[0].load", "preEdit"},
		{"a compute after the write", "  postEdit:\n    - {compute: {holding: h, rule: r, as: a}}\n", "spec.postEdit[0].compute", "preEdit"},
		{"a load of no holding", "  preEdit:\n    - {load: {as: a}}\n", "spec.preEdit[0].load.holding", "required"},
		{"a load with no name", "  preEdit:\n    - {load: {holding: h}}\n", "spec.preEdit[0].load.as", "required"},
		{"a name that is not a name", "  preEdit:\n    - {load: {holding: h, as: chart base}}\n", "spec.preEdit[0].load.as", "name"},
		{"a compute of no holding", "  preEdit:\n    - {compute: {rule: r, as: a}}\n", "spec.preEdit[0].compute.holding", "required"},
		{"a compute with no rule", "  preEdit:\n    - {compute: {holding: h, as: a}}\n", "spec.preEdit[0].compute.rule", "required"},
		{"a compute with no name", "  preEdit:\n    - {compute: {holding: h, rule: r}}\n", "spec.preEdit[0].compute.as", "required"},
		{"a compute input with a malformed template", "  preEdit:\n    - {compute: {holding: h, rule: r, as: a, base: \"{x\"}}\n", "spec.preEdit[0].compute.base", "unclosed"},
		{"a step that runs an empty program", "  preEdit:\n    - {run: [\"\"]}\n", "spec.preEdit[0].run", "empty"},
		{"an argument with a malformed template", "  postEdit:\n    - {run: [make, \"PACKAGE={x\"]}\n", "spec.postEdit[0].run[1]", "unclosed"},
		{"a step's commit title with a malformed template", "  postEdit:\n    - {run: x, commitTitle: \"Refresh {x\"}\n", "spec.postEdit[0].commitTitle", "unclosed"},
		{"a strategy's commit title with a malformed template", "  action: {name: s, commitTitle: \"{x\"}\n", "spec.action.commitTitle", "unclosed"},
		{"the write's commit title with a malformed template", "  action: {commitTitle: \"Update {x\"}\n", "spec.action.commitTitle", "unclosed"},
		{"an action that gives nothing", "  action: {}\n", "spec.action", "nothing"},
		{"the last postEdit step joining the next", "  postEdit:\n    - {run: x}\n    - {run: y, joinNext: true}\n", "spec.postEdit[1].joinNext", "next"},
		{"a step that joins and gives a title", "  postEdit:\n    - {run: x, joinNext: true, commitTitle: t}\n    - {run: y}\n", "spec.postEdit[0].commitTitle", "joins"},
		{"the last preEdit step joining the action", "  preEdit:\n    - {run: x, joinNext: true}\n", "spec.preEdit[0].joinNext", "action"},
		{"a preEdit strategy joining the action past a load", "  preEdit:\n    - {strategy: {name: s}, joinNext: true}\n    - {load: {holding: h, as: a}}\n", "spec.preEdit[0].joinNext", "action"},
		{"a load that joins", "  preEdit:\n    - {load: {holding: h, as: a}, joinNext: true}\n", "spec.preEdit[0].joinNext", "no commit"},
		{"a commit title on a load", "  preEdit:\n    - {load: {holding: h, as: a}, commitTitle: x}\n", "spec.preEdit[0].commitTitle", "no commit"},
		{"a since that is not a line", "  postEdit:\n    - {run: x, since: 2.14}\n", "spec.postEdit[0].since", "v2.16"},
		{"an until that is not a line", "  preEdit:\n    - {run: x, until: latest}\n", "spec.preEdit[0].until", "v2.16"},
		{"a since after the until", "  postEdit:\n    - {run: x, since: v2.16, until: v2.14}\n", "spec.postEdit[0]", "after"},
	}
	require.NotEmpty(t, tests)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, rep := loadEdit(t, tt.spec)

			assert.Nil(t, e, "an edit that breaks a rule is dropped")
			assert.True(t, hasError(rep, tt.path, tt.want), "want an error at %s containing %q, got %v", tt.path, tt.want, rep.Findings)
		})
	}
}

func TestAStepSaysWhereItsProgramComesFrom(t *testing.T) {
	for _, from := range []string{"consumer", "producer", "central"} {
		t.Run(from, func(t *testing.T) {
			e, rep := loadEdit(t, "  postEdit:\n    - {run: x, from: "+from+"}\n")

			assert.Empty(t, rep.Findings)
			assert.NotNil(t, e)
		})
	}

	e, rep := loadEdit(t, "  postEdit:\n    - {run: x, from: elsewhere}\n")

	assert.Nil(t, e)
	assert.True(t, hasError(rep, "spec.postEdit[0].from", "consumer, producer or central"), "%v", rep.Findings)
}

func TestAnEditMayWriteItsEnvAsTemplates(t *testing.T) {
	e, rep := loadEdit(t, "  env:\n    GOTOOLCHAIN: \"{goToolchain}\"\n    GOFLAGS: -mod=mod\n    BRANCH_NOTE: \"{line} on {branch}\"\n  postEdit:\n    - {run: [go, generate]}\n")

	assert.Empty(t, rep.Findings)
	require.NotNil(t, e)
	assert.Equal(t, map[string]string{"GOTOOLCHAIN": "{goToolchain}", "GOFLAGS": "-mod=mod", "BRANCH_NOTE": "{line} on {branch}"}, e.Spec.Env)
}

func TestEditEnvRules(t *testing.T) {
	steps := "  postEdit:\n    - {run: x}\n"
	tests := []struct {
		name, spec, path, want string
	}{
		{"a name that is not an environment variable", "  env:\n    go-toolchain: x\n" + steps, "spec.env.go-toolchain", "environment variable"},
		{"a lowercase name", "  env:\n    gotoolchain: x\n" + steps, "spec.env.gotoolchain", "environment variable"},
		{"a name of the engine's", "  env:\n    GERO_TAG: x\n" + steps, "spec.env.GERO_TAG", "GERO_"},
		{"a template that names a variable it has not", "  env:\n    GOTOOLCHAIN: \"{nope}\"\n" + steps, "spec.env.GOTOOLCHAIN", "unknown placeholder {nope}"},
		{"a template that is malformed", "  env:\n    GOTOOLCHAIN: \"{goToolchain\"\n" + steps, "spec.env.GOTOOLCHAIN", "unclosed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, rep := loadEdit(t, tt.spec)

			assert.Nil(t, e)
			assert.True(t, hasError(rep, tt.path, tt.want), "want an error at %s containing %q, got %v", tt.path, tt.want, rep.Findings)
		})
	}
}
