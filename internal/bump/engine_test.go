package bump

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/rancher/orbs-automation/internal/apis/v1alpha3"
	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/chain/chaintest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var d = chaintest.Doc

// world has two producers and two consumers:
//
//	prod (owned, universal) makes an image and a chart file
//	lined (owned, lines v2.16 and v2.15) makes an image
//	cons holds prod's image and chart file (stage dev), and lined's image
//	other holds prod's image
func world(extra ...string) []string {
	docs := []string{
		chaintest.Lines("v2.16", "v2.15"),
		d("Project", "prod", "", "  repo: {name: acme/prod, managedBy: orbs}\n"),
		d("Stream", "prod", "{project: prod}", "  universal: true\n"),
		d("Artifact", "prod-image", "{stream: prod}", "  kind: image\n  name: acme/prod\n"),
		d("Artifact", "prod-chart", "{stream: prod}", "  kind: file\n  name: prod-<% version %>.tgz\n"),
		d("Project", "lined", "", "  repo: {name: acme/lined, managedBy: orbs}\n"),
		d("Stream", "lined", "{project: lined}", "  lines:\n    - {line: v2.16, series: \"2.x\"}\n    - {line: v2.15, series: \"1.x\"}\n"),
		d("Artifact", "lined-image", "{stream: lined}", "  kind: image\n  name: acme/lined\n"),
		d("Project", "cons", "", "  repo: {name: acme/cons}\n  branches:\n    layout: perLine\n    stages: [dev, stable]\n    lines:\n      - {line: v2.16, branch: {dev: dev-v2.16, stable: rel-v2.16}}\n      - {line: v2.15, branch: {dev: dev-v2.15, stable: rel-v2.15}}\n"),
		d("Project", "other", "", "  repo: {name: acme/other}\n"),
		d("Holding", "cons-image", "{project: cons, artifact: prod-image}", "  at: {file: build.yaml, key: image}\n  holds: {kind: release, form: \"<% image %>:<% tag %>\", stage: dev}\n"),
		d("Holding", "cons-chart", "{project: cons, artifact: prod-chart}", "  at: {file: pkg.yaml, key: url}\n  holds: {kind: release, form: \"<% url %>\", stage: dev}\n"),
		d("Holding", "cons-lined", "{project: cons, artifact: lined-image}", "  at: {file: build.yaml, key: lined}\n  holds: {kind: release, form: \"<% image %>:<% tag %>\", stage: stable}\n"),
		d("Holding", "other-image", "{project: other, artifact: prod-image}", "  at: {file: other.yaml, key: image}\n  holds: {kind: release, form: \"<% image %>:<% tag %>\"}\n"),
		d("Holding", "cons-commit", "{project: cons, from: prod}", "  at: {file: lock.yaml, key: .commit}\n  holds: {kind: commit}\n"),
	}
	return append(docs, extra...)
}

func buildEngine(t *testing.T, extra ...string) (*Engine, *chain.Graph, error) {
	t.Helper()
	g := chaintest.Load(t, world(extra...)...)
	e, err := NewEngine(Builtin(), g)
	return e, g, err
}

func names(routes []Route) []string {
	var out []string
	for _, r := range routes {
		var hs []string
		for _, h := range r.Holdings {
			hs = append(hs, h.Name())
		}
		out = append(out, r.Producer.Name()+" > "+r.Consumer.Name()+": "+strings.Join(hs, ", "))
	}
	return out
}

func TestRoutesFromAProducerAreOneForEachConsumerWithAllItsReleaseHoldings(t *testing.T) {
	e, g, err := buildEngine(t)
	require.NoError(t, err)

	assert.Equal(t, []string{
		"prod > cons: cons-image, cons-chart",
		"prod > other: other-image",
	}, names(e.RoutesFrom(g.Project("prod"))))
	assert.Equal(t, []string{"lined > cons: cons-lined"}, names(e.RoutesFrom(g.Project("lined"))))
	assert.Empty(t, e.RoutesFrom(g.Project("cons")), "a commit holding is not a route, and cons makes nothing")
}

// twoStreams is a producer with a stream for each of two minors, the same Go module
// in both, held by cons for some lines of each, and by other for one.
func twoStreams() []string {
	const hold = "  at: {file: go.mod, key: github.com/acme/lib, format: gomod}\n  holds: {kind: release, form: \"<%% bareTag %%>\"%s}\n"
	return []string{
		d("Project", "lib", "", "  repo: {name: acme/lib, managedBy: orbs}\n"),
		d("Stream", "lib-1", "{project: lib}", "  tagPattern: \"v1.*\"\n  universal: true\n"),
		d("Stream", "lib-2", "{project: lib}", "  tagPattern: \"v2.*\"\n  universal: true\n"),
		d("Artifact", "lib-1-module", "{stream: lib-1}", "  kind: gomod\n  name: github.com/acme/lib\n"),
		d("Artifact", "lib-2-module", "{stream: lib-2}", "  kind: gomod\n  name: github.com/acme/lib\n"),
		d("Holding", "cons-lib-1", "{project: cons, artifact: lib-1-module}", fmt.Sprintf(hold, ", lines: {since: v2.16}")),
		d("Holding", "cons-lib-2", "{project: cons, artifact: lib-2-module}", fmt.Sprintf(hold, ", lines: {until: v2.15}")),
		d("Holding", "other-lib-1", "{project: other, artifact: lib-1-module}", fmt.Sprintf(hold, "")),
	}
}

func TestRoutesAreOneForEachConsumerAndStreamOfTheProducer(t *testing.T) {
	e, g, err := buildEngine(t, twoStreams()...)
	require.NoError(t, err)

	from := e.RoutesFrom(g.Project("lib"))

	assert.Equal(t, []string{"lib > cons: cons-lib-1", "lib > cons: cons-lib-2", "lib > other: other-lib-1"}, names(from))
	var streams []string
	for _, r := range from {
		require.NotNil(t, r.Stream)
		streams = append(streams, r.Stream.Name())
	}
	assert.Equal(t, []string{"lib-1", "lib-2", "lib-1"}, streams, "each route ships the releases of one stream")

	var fromLib []Route
	for _, r := range e.RoutesInto(g.Project("cons")) {
		if r.Producer.Name() == "lib" {
			fromLib = append(fromLib, r)
		}
	}
	assert.Equal(t, []string{"lib > cons: cons-lib-1", "lib > cons: cons-lib-2"}, names(fromLib), "a consumer has a route for each stream it takes from")
}

func TestARouteAppliesToTheLinesItsHoldingsAreFor(t *testing.T) {
	e, g, err := buildEngine(t, twoStreams()...)
	require.NoError(t, err)
	routes := e.RoutesFrom(g.Project("lib"))
	newer, older := routes[0], routes[1] // lib-1 since v2.16, lib-2 until v2.15

	assert.True(t, newer.AppliesTo("v2.16"))
	assert.False(t, newer.AppliesTo("v2.15"))
	assert.True(t, older.AppliesTo("v2.15"))
	assert.True(t, older.AppliesTo("2.15"), "a line is written with or without its v")
	assert.False(t, older.AppliesTo("v2.16"))
	assert.False(t, older.AppliesTo("v2.99"), "a line the consumer does not list")
}

func TestARouteHasTheStreamOfItsHoldings(t *testing.T) {
	e, g, err := buildEngine(t)
	require.NoError(t, err)

	for _, r := range e.RoutesFrom(g.Project("prod")) {
		require.NotNil(t, r.Stream)
		assert.Equal(t, "prod", r.Stream.Name())
	}
}

func TestAHoldingThatCannotBeUsedLeavesOutTheRouteOfItsStreamOnly(t *testing.T) {
	withoutDockerfile(t)
	docs := twoStreams()
	docs[6] = d("Holding", "cons-lib-2", "{project: cons, artifact: lib-2-module}", "  at: {file: Dockerfile, key: LIB, format: dockerfile}\n  holds: {kind: release, lines: {until: v2.15}}\n")

	e, g, err := buildEngine(t, docs...)

	require.ErrorIs(t, err, ErrFormatNotBuilt)
	assert.Equal(t, []string{"lib > cons: cons-lib-1", "lib > other: other-lib-1"}, names(e.RoutesFrom(g.Project("lib"))),
		"the stream whose holding is not usable is left out, and the consumer's other stream is not")
}

func TestRoutesIntoAConsumerAreOneForEachProducer(t *testing.T) {
	e, g, err := buildEngine(t)
	require.NoError(t, err)

	assert.Equal(t, []string{
		"prod > cons: cons-image, cons-chart",
		"lined > cons: cons-lined",
	}, names(e.RoutesInto(g.Project("cons"))))
	assert.Equal(t, []string{"prod > other: other-image"}, names(e.RoutesInto(g.Project("other"))))
	assert.Empty(t, e.RoutesInto(g.Project("prod")))
}

func TestARouteKnowsTheEditsThatFollowItsHoldingsOnce(t *testing.T) {
	e, g, err := buildEngine(t,
		d("Edit", "regen", "{holding: [cons-image, cons-chart]}", "  postEdit:\n    - {run: gen}\n"),
		d("Edit", "prep", "{holding: cons-chart}", "  preEdit:\n    - {run: prep}\n"),
	)
	require.NoError(t, err)

	route := e.RoutesFrom(g.Project("prod"))[0]

	var got []string
	for _, ed := range route.Edits() {
		got = append(got, ed.Name())
	}
	assert.Equal(t, []string{"regen", "prep"}, got)
}

func TestNewEngineConfiguresTheStrategyOfEachEdit(t *testing.T) {
	_, _, err := buildEngine(t, d("Edit", "bump", "{holding: cons-chart}", "  action: {name: chartsReleaseEntry, with: {charts: [rancher-backup, rancher-backup-crd], chartBase: \"110.0.5\"}}\n"))

	require.NoError(t, err, "chartsReleaseEntry is configured with its values")
}

func TestNewEngineReportsEachMistakeOfAnEditNamingIt(t *testing.T) {
	e, g, err := buildEngine(t,
		d("Edit", "unknown", "{holding: cons-image}", "  action: {name: nope}\n"),
		d("Edit", "no-charts", "{holding: cons-chart}", "  action: {name: chartsReleaseEntry, with: {chartBase: \"110.0.5\"}}\n"),
		d("Edit", "stray", "{holding: other-image}", "  action: {name: chartsReleaseEntry, with: {charts: x, chartBase: y, colour: red}}\n"),
	)

	require.Error(t, err)
	text := err.Error()
	assert.Contains(t, text, `Edit "unknown": strategy "nope" is not known: use one of chartsReleaseEntry`)
	assert.Contains(t, text, `Edit "no-charts"`)
	assert.Contains(t, text, "charts")
	assert.Contains(t, text, `Edit "stray"`)
	assert.Contains(t, text, "colour")
	assert.Empty(t, e.RoutesFrom(g.Project("prod")), "a route whose edit cannot be built is left out")
	assert.NotEmpty(t, e.RoutesFrom(g.Project("lined")), "the others are fine")
}

func TestNewEngineReportsAReleaseHoldingInAFormatThatIsNotBuilt(t *testing.T) {
	withoutDockerfile(t)
	e, g, err := buildEngine(t, d("Holding", "dockerfile", "{project: other, artifact: prod-image}", "  at: {file: Dockerfile, key: IMAGE, format: dockerfile}\n  holds: {kind: release}\n"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), `Holding "dockerfile"`)
	assert.Contains(t, err.Error(), "dockerfile")
	assert.Equal(t, []string{"prod > cons: cons-image, cons-chart"}, names(e.RoutesFrom(g.Project("prod"))), "the consumer whose holding cannot be written is left out")
}

func TestNewEngineAcceptsADockerfileHolding(t *testing.T) {
	e, g, err := buildEngine(t, d("Holding", "df", "{project: other, artifact: prod-image}", "  at: {file: Dockerfile, key: IMAGE, format: dockerfile}\n  holds: {kind: release}\n"))

	require.NoError(t, err)
	assert.Contains(t, strings.Join(names(e.RoutesFrom(g.Project("prod"))), ";"), "df")
}

func TestNewEngineAcceptsAGoModHolding(t *testing.T) {
	e, g, err := buildEngine(t, d("Holding", "gomod", "{project: other, artifact: prod-chart}", "  at: {file: go.mod, key: github.com/acme/lib, format: gomod}\n  holds: {kind: release, form: \"<% bareTag %>\"}\n"))

	require.NoError(t, err)
	assert.Contains(t, strings.Join(names(e.RoutesFrom(g.Project("prod"))), ";"), "gomod")
}

func TestNewEngineAcceptsARegexHolding(t *testing.T) {
	e, g, err := buildEngine(t, d("Holding", "rx", "{project: other, artifact: prod-chart}", "  at: {file: v.txt, key: 'v=(.*)', format: regex}\n  holds: {kind: release, form: \"<% tag %>\"}\n"))

	require.NoError(t, err)
	assert.Contains(t, strings.Join(names(e.RoutesFrom(g.Project("prod"))), ";"), "rx")
}

func TestNewEngineAcceptsAHoldingWithSeveralLocationsInABuiltFormat(t *testing.T) {
	e, g, err := buildEngine(t, d("Holding", "two", "{project: other, artifact: prod-chart}", "  at:\n    - {file: a.yaml, key: .url}\n    - {file: b/a.yaml, key: .url}\n  holds: {kind: release, form: \"<% url %>\"}\n"))

	require.NoError(t, err)
	assert.Contains(t, strings.Join(names(e.RoutesFrom(g.Project("prod"))), ";"), "two")
}

func TestNewEngineReportsALocationInAFormatNotBuiltAmongSeveral(t *testing.T) {
	withoutDockerfile(t)
	e, g, err := buildEngine(t, d("Holding", "two", "{project: other, artifact: prod-chart}", "  at:\n    - {file: a.yaml, key: .url}\n    - {file: Dockerfile, key: U, format: dockerfile}\n  holds: {kind: release, form: \"<% url %>\"}\n"))

	require.ErrorIs(t, err, ErrFormatNotBuilt)
	assert.Contains(t, err.Error(), `Holding "two"`)
	assert.NotContains(t, strings.Join(names(e.RoutesFrom(g.Project("prod"))), ";"), "two")
}

func branches(ts []Target) []string {
	var out []string
	for _, t := range ts {
		var hs []string
		for _, h := range t.Holdings {
			hs = append(hs, h.Name())
		}
		out = append(out, t.Branch+" ("+t.Line+"): "+strings.Join(hs, ", "))
	}
	return out
}

func TestTargetsForAUniversalProducerAreTheBranchesOfEachStage(t *testing.T) {
	e, g, err := buildEngine(t)
	require.NoError(t, err)
	route := e.RoutesFrom(g.Project("prod"))[0]

	got, err := route.TargetsFor("")

	require.NoError(t, err)
	assert.Equal(t, []string{
		"dev-v2.16 (v2.16): cons-image, cons-chart",
		"dev-v2.15 (v2.15): cons-image, cons-chart",
	}, branches(got))
}

func TestTargetsForAUniversalProducerLeaveOutTheLinesItsArtifactIsNotProducedFor(t *testing.T) {
	e, g, err := buildEngine(t,
		d("Project", "rng", "", "  repo: {name: acme/rng, managedBy: orbs}\n"),
		d("Stream", "rng", "{project: rng}", "  universal: true\n"),
		d("Artifact", "rng-image", "{stream: rng}", "  kind: image\n  name: acme/rng\n  lines: {since: v2.16}\n"),
		d("Holding", "cons-rng", "{project: cons, artifact: rng-image}", "  at: {file: rng.yaml, key: image}\n  holds: {kind: release, form: \"<% image %>:<% tag %>\", stage: dev}\n"),
	)
	require.NoError(t, err)
	route := e.RoutesFrom(g.Project("rng"))[0]

	got, err := route.TargetsFor("")

	require.NoError(t, err)
	assert.Equal(t, []string{"dev-v2.16 (v2.16): cons-rng"}, branches(got), "the artifact is not made for v2.15, so a release is not sent to its branch")
}

func TestTargetsForAProducerWithLinesAreTheBranchOfTheLineAndStage(t *testing.T) {
	e, g, err := buildEngine(t)
	require.NoError(t, err)
	route := e.RoutesFrom(g.Project("lined"))[0]

	got, err := route.TargetsFor("v2.15")

	require.NoError(t, err)
	assert.Equal(t, []string{"rel-v2.15 (v2.15): cons-lined"}, branches(got))

	_, err = route.TargetsFor("")
	require.ErrorIs(t, err, ErrNoBranches)
	assert.Contains(t, err.Error(), "none of the release lines")

	_, err = route.TargetsFor("v2.99")
	require.ErrorIs(t, err, ErrNoBranches)
}

func TestTargetsForASingleBranchConsumerIsItsDefaultBranch(t *testing.T) {
	e, g, err := buildEngine(t)
	require.NoError(t, err)
	route := e.RoutesFrom(g.Project("prod"))[1] // to other, which has one branch

	got, err := route.TargetsFor("")

	require.NoError(t, err)
	assert.Equal(t, []string{"main (): other-image"}, branches(got))
}

func TestTargetsForHoldingsOfOneBranchAreOneTarget(t *testing.T) {
	e, g, err := buildEngine(t, d("Holding", "cons-extra", "{project: cons, artifact: lined-image}", "  at: {file: x.yaml, key: img}\n  holds: {kind: release, stage: stable}\n"))
	require.NoError(t, err)
	route := e.RoutesFrom(g.Project("lined"))[0]

	got, err := route.TargetsFor("v2.16")

	require.NoError(t, err)
	assert.Equal(t, []string{"rel-v2.16 (v2.16): cons-lined, cons-extra"}, branches(got))
}

func TestTargetsLeaveOutALineAHoldingDoesNotApplyTo(t *testing.T) {
	e, g, err := buildEngine(t, d("Holding", "late", "{project: cons, artifact: lined-image}", "  at: {file: x.yaml, key: img}\n  holds: {kind: release, stage: dev, lines: {since: v2.16}}\n"))
	require.NoError(t, err)
	route := e.RoutesFrom(g.Project("lined"))[0]

	got, err := route.TargetsFor("v2.15")

	require.NoError(t, err)
	assert.Equal(t, []string{"rel-v2.15 (v2.15): cons-lined"}, branches(got), "late is since v2.16")
}

type recorder struct {
	steps []string
	fail  string
	order *[]string
}

func (r *recorder) Run(_ context.Context, step chain.Step, env StepEnv) error {
	cmd := strings.Join(step.Run, " ")
	r.steps = append(r.steps, cmd+" "+env.Env["GERO_TAG"]+" "+env.Env["GERO_TARGET_BRANCH"])
	*r.order = append(*r.order, "run "+cmd)
	if cmd == r.fail {
		return errors.New("exit 1")
	}
	return nil
}

const consFiles = "image: acme/prod:v1.0.0\nlined: acme/lined:v2.0.0\nurl: https://x/y\n"

func TestStepsOfATargetAreTheEditsStepsForItsLine(t *testing.T) {
	e, g, err := buildEngine(t,
		d("Edit", "regen", "{holding: [cons-image, cons-chart]}", "  preEdit:\n    - {run: pre-all}\n    - {run: pre-new, since: v2.16}\n  postEdit:\n    - {run: gen}\n    - {run: old-only, until: v2.15}\n"),
		d("Edit", "second", "{holding: cons-chart}", "  postEdit:\n    - {run: second-post}\n"),
	)
	require.NoError(t, err)
	route := e.RoutesFrom(g.Project("prod"))[0]

	pre, post := route.Steps(Target{Branch: "dev-v2.16", Line: "v2.16"})

	require.Len(t, pre, 2)
	assert.Equal(t, StepRef{Phase: PreEdit, Edit: "regen", Index: 0, Step: chain.Step{Run: v1alpha3.Command{"pre-all"}}}, pre[0])
	assert.Equal(t, "pre-new", pre[1].Step.Run[0])
	require.Len(t, post, 2)
	assert.Equal(t, []string{"gen", "second-post"}, []string{post[0].Step.Run[0], post[1].Step.Run[0]})

	_, post = route.Steps(Target{Branch: "dev-v2.15", Line: "v2.15"})
	require.Len(t, post, 3)
	assert.Equal(t, "old-only", post[1].Step.Run[0])
	assert.Equal(t, 1, post[1].Index)
}

func TestStepsFromTheProducerAreSkippedWhenTheRouteSkipsThem(t *testing.T) {
	e, g, err := buildEngine(t,
		d("Edit", "regen", "{holding: [cons-image, cons-chart]}", "  preEdit:\n    - {run: pre-own}\n    - {run: pre-prod, from: producer}\n  postEdit:\n    - {run: post-prod, from: producer, until: v2.15}\n    - {run: post-own}\n"),
	)
	require.NoError(t, err)
	route := e.RoutesFrom(g.Project("prod"))[0]
	target := Target{Branch: "dev-v2.15", Line: "v2.15"}
	cmds := func(refs []StepRef) []string {
		var out []string
		for _, ref := range refs {
			out = append(out, ref.Step.Run[0])
		}
		return out
	}

	pre, post := route.Steps(target)
	assert.Equal(t, []string{"pre-own", "pre-prod"}, cmds(pre), "a route that skips nothing runs them all")
	assert.Equal(t, []string{"post-prod", "post-own"}, cmds(post))
	assert.Empty(t, route.SkippedSteps(target))

	route.SkipProducerSteps = true
	pre, post = route.Steps(target)
	assert.Equal(t, []string{"pre-own"}, cmds(pre))
	assert.Equal(t, []string{"post-own"}, cmds(post))
	skipped := route.SkippedSteps(target)
	assert.Equal(t, []string{"pre-prod", "post-prod"}, cmds(skipped), "in the order they would have run")
	assert.Equal(t, StepRef{Phase: PreEdit, Edit: "regen", Index: 1, Step: skipped[0].Step}, skipped[0])

	_, post = route.Steps(Target{Branch: "dev-v2.16", Line: "v2.16"})
	assert.Equal(t, []string{"post-own"}, cmds(post))
	assert.Equal(t, []string{"pre-prod"}, cmds(route.SkippedSteps(Target{Branch: "dev-v2.16", Line: "v2.16"})), "a step that does not apply to the line is not a skipped one")
}

func TestRunDoesNotRunTheSkippedSteps(t *testing.T) {
	e, g, err := buildEngine(t,
		d("Edit", "regen", "{holding: cons-image}", "  postEdit:\n    - {run: from-prod, from: producer}\n    - {run: own}\n"),
	)
	require.NoError(t, err)
	route := e.RoutesFrom(g.Project("prod"))[0]
	route.SkipProducerSteps = true
	var order []string
	rec := &recorder{order: &order}
	tree := files{"build.yaml": consFiles}

	_, err = route.Run(bg, tree, rec, Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings[:1]}, "v1.2.0", "abc", "/work", nil)

	require.NoError(t, err)
	assert.Equal(t, []string{"run own"}, order, "the step from the producer never reached the runner")
}

func TestRunWritesAroundTheStepsAndCheckpointsEachUnit(t *testing.T) {
	e, g, err := buildEngine(t,
		d("Edit", "regen", "{holding: [cons-image, cons-chart]}", "  preEdit:\n    - {run: prep}\n  postEdit:\n    - {run: gen}\n"),
	)
	require.NoError(t, err)
	route := e.RoutesFrom(g.Project("prod"))[0]
	tree := files{"build.yaml": consFiles, "pkg.yaml": "url: https://x/y\n"}
	var order []string
	rec := &recorder{order: &order}
	target := Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings}

	res, err := route.Run(bg, tree, rec, target, "v1.2.0", "abc", "/work", func(_ context.Context, u Unit) error {
		order = append(order, fmt.Sprintf("unit %s %d", u.Kind, len(u.Changes)))
		return nil
	})

	require.NoError(t, err)
	assert.Equal(t, []string{"run prep", "unit step 0", "unit edit 2", "run gen", "unit step 0"}, order)
	assert.True(t, res.Changed)
	assert.Len(t, res.Changes, 2)
	assert.Contains(t, tree["build.yaml"], "image: acme/prod:v1.2.0")
	assert.Equal(t, "url: https://github.com/acme/prod/releases/download/v1.2.0/prod-1.2.0.tgz\n", tree["pkg.yaml"])
	assert.Equal(t, []string{"prep v1.2.0 dev-v2.16", "gen v1.2.0 dev-v2.16"}, rec.steps)
}

// envRunner records the environment each step it runs is given.
type envRunner struct{ envs []map[string]string }

func (r *envRunner) Run(_ context.Context, _ chain.Step, env StepEnv) error {
	r.envs = append(r.envs, env.Env)
	return nil
}

func TestRunGivesAStepTheVersionWithoutThePrefixOfTheStream(t *testing.T) {
	tests := []struct {
		name, pattern, tag, wantVersion string
	}{
		{"a prefixed tag", "mod/v*", "mod/v1.2.0", "1.2.0"},
		{"a tag with only a v", "v*", "v1.2.0", "1.2.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, g, err := buildEngine(t,
				d("Project", "mod", "", "  repo: {name: acme/mod, managedBy: orbs}\n"),
				d("Stream", "mod", "{project: mod}", "  tagPattern: \""+tt.pattern+"\"\n  universal: true\n"),
				d("Artifact", "mod-image", "{stream: mod}", "  kind: image\n  name: acme/mod\n"),
				d("Holding", "cons-mod", "{project: cons, artifact: mod-image}", "  at: {file: mod.yaml, key: image}\n  holds: {kind: release, form: \"<% image %>:<% version %>\"}\n"),
				d("Edit", "regen", "{holding: cons-mod}", "  postEdit:\n    - {run: gen}\n"),
			)
			require.NoError(t, err)
			route := e.RoutesFrom(g.Project("mod"))[0]
			rec := &envRunner{}
			tree := files{"mod.yaml": "image: acme/mod:0.0.1\n"}

			_, err = route.Run(bg, tree, rec, Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings}, tt.tag, "abc", "/work", nil)

			require.NoError(t, err)
			require.Len(t, rec.envs, 1)
			assert.Equal(t, tt.wantVersion, rec.envs[0]["GERO_VERSION"])
			assert.Equal(t, tt.tag, rec.envs[0]["GERO_TAG"], "the tag is as published")
			assert.Contains(t, tree["mod.yaml"], "acme/mod:"+tt.wantVersion, "the holding's form already has the same version")
		})
	}
}

func TestRunAFailedStepStopsItNamingWhereItWas(t *testing.T) {
	e, g, err := buildEngine(t, d("Edit", "regen", "{holding: cons-image}", "  postEdit:\n    - {run: ok}\n    - {run: boom, from: producer}\n    - {run: never}\n"))
	require.NoError(t, err)
	route := e.RoutesFrom(g.Project("prod"))[0]
	var order []string
	rec := &recorder{order: &order, fail: "boom"}
	tree := files{"build.yaml": consFiles, "pkg.yaml": "url: x\n"}

	res, err := route.Run(bg, tree, rec, Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings[:1]}, "v1.2.0", "abc", "/work", nil)

	var stepErr *StepError
	require.ErrorAs(t, err, &stepErr)
	assert.Equal(t, PostEdit, stepErr.Phase)
	assert.Equal(t, "regen", stepErr.Edit)
	assert.Equal(t, 1, stepErr.Index)
	assert.Equal(t, []string{"boom"}, stepErr.Run)
	assert.Contains(t, err.Error(), "postEdit[1]")
	assert.Contains(t, err.Error(), "regen")
	assert.True(t, res.Changed, "the write was made before the failing step")
	assert.Equal(t, []string{"run ok", "run boom"}, order)
}

func TestACheckpointErrorStopsTheRun(t *testing.T) {
	e, g, err := buildEngine(t)
	require.NoError(t, err)
	route := e.RoutesFrom(g.Project("prod"))[1]
	stop := errors.New("stop")

	_, err = route.Run(bg, files{"other.yaml": "image: a:v1.0.0\n"}, &recorder{order: new([]string)}, Target{Branch: "main", Holdings: route.Holdings}, "v1.2.0", "abc", "/w",
		func(context.Context, Unit) error { return stop })

	assert.ErrorIs(t, err, stop)
}

func TestCheckSaysWhatEachHoldingOfTheTargetHolds(t *testing.T) {
	e, g, err := buildEngine(t)
	require.NoError(t, err)
	route := e.RoutesFrom(g.Project("prod"))[0]

	got, err := route.Check(bg, files{"build.yaml": consFiles, "pkg.yaml": "url: https://github.com/acme/prod/releases/download/v1.2.0/prod-1.2.0.tgz\n"},
		Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings}, "v1.2.0", "abc")

	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "cons-image", got[0].Holding.Name())
	assert.False(t, got[0].UpToDate)
	assert.Equal(t, RelationNewer, got[0].Relation)
	assert.Equal(t, "cons-chart", got[1].Holding.Name())
	assert.True(t, got[1].UpToDate)

	_, err = route.Check(bg, files{"build.yaml": consFiles}, Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings}, "v1.2.0", "abc")
	require.ErrorContains(t, err, "cons-chart", "an unreadable holding names itself")
}

func TestAnUnbuiltStrategyStopsARunBeforeAnythingIsWritten(t *testing.T) {
	e, g, err := buildEngine(t, d("Edit", "track", "{holding: cons-chart}", "  action: {name: chartsTrackingEntry}\n"))
	require.NoError(t, err)
	route := e.RoutesFrom(g.Project("prod"))[0]
	tree := files{"build.yaml": consFiles, "pkg.yaml": "url: x\n"}
	var order []string

	require.ErrorIs(t, route.Ready(), ErrNotBuilt)
	assert.ErrorContains(t, route.Ready(), "chartsTrackingEntry")
	_, err = route.Run(bg, tree, &recorder{order: &order}, Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings}, "v1.2.0", "abc", "/w", nil)

	require.ErrorIs(t, err, ErrNotBuilt)
	assert.Equal(t, consFiles, tree["build.yaml"], "nothing was written")
	assert.Empty(t, order)
}

func TestAReadyRouteHasNoError(t *testing.T) {
	e, g, err := buildEngine(t)
	require.NoError(t, err)

	assert.NoError(t, e.RoutesFrom(g.Project("prod"))[0].Ready())
}

type namedStrategy struct{ name string }

func (s namedStrategy) Name() string { return s.name }
func (s namedStrategy) Configure(map[string][]string) (Applier, error) {
	return nil, nil
}

func TestTheRegistryFindsStrategiesByName(t *testing.T) {
	r := NewStrategyRegistry()
	r.Register(namedStrategy{"b"})
	r.Register(namedStrategy{"a"})

	got, err := r.Get("a")
	require.NoError(t, err)
	assert.Equal(t, "a", got.Name())
	assert.Equal(t, []string{"a", "b"}, r.Names())
	_, err = r.Get("c")
	assert.ErrorContains(t, err, `strategy "c" is not known: use one of a, b`)
	assert.Panics(t, func() { r.Register(namedStrategy{"a"}) })
	assert.Equal(t, []string{"chartsReleaseEntry", "chartsRemovePreviousRC", "chartsTrackingEntry", "goBump", "setValue"}, Builtin().Names())
}

func TestTargetsOnALineOfTheConsumerAreItsBranchesForEachStage(t *testing.T) {
	e, g, err := buildEngine(t)
	require.NoError(t, err)
	route := e.RoutesFrom(g.Project("prod"))[0]

	got, err := route.TargetsOn("v2.15")

	require.NoError(t, err)
	assert.Equal(t, []string{"dev-v2.15 (v2.15): cons-image, cons-chart"}, branches(got))

	got, err = e.RoutesFrom(g.Project("lined"))[0].TargetsOn("2.16")
	require.NoError(t, err)
	assert.Equal(t, []string{"rel-v2.16 (v2.16): cons-lined"}, branches(got), "a line without its v")

	_, err = route.TargetsOn("v2.99")
	require.ErrorIs(t, err, ErrNoBranches)
	assert.Contains(t, err.Error(), "v2.99")
}

func TestTargetsOnALineLeavesOutAHoldingThatDoesNotApplyToIt(t *testing.T) {
	e, g, err := buildEngine(t, d("Holding", "late", "{project: cons, artifact: lined-image}", "  at: {file: x.yaml, key: img}\n  holds: {kind: release, stage: dev, lines: {since: v2.16}}\n"))
	require.NoError(t, err)
	route := e.RoutesFrom(g.Project("lined"))[0]

	got, err := route.TargetsOn("v2.15")
	require.NoError(t, err)
	assert.Equal(t, []string{"rel-v2.15 (v2.15): cons-lined"}, branches(got))

	got, err = route.TargetsOn("v2.16")
	require.NoError(t, err)
	assert.Equal(t, []string{"rel-v2.16 (v2.16): cons-lined", "dev-v2.16 (v2.16): late"}, branches(got))
}

func holdingNamed(t *testing.T, g *chain.Graph, name string) *chain.Holding {
	t.Helper()
	for _, h := range g.Holdings() {
		if h.Name() == name {
			return h
		}
	}
	require.Failf(t, "no holding", "%s", name)
	return nil
}

func TestAPullRouteWritesAReleaseHoldingWithTheReleaseItWasGiven(t *testing.T) {
	e, g, err := buildEngine(t, d("Edit", "regen", "{holding: [cons-image]}", "  postEdit:\n    - {run: gen}\n"))
	require.NoError(t, err)
	h := holdingNamed(t, g, "cons-image")
	route, err := e.PullRoute(h)
	require.NoError(t, err)
	rel, err := ReleaseOf(h, "v1.2.0", "abc")
	require.NoError(t, err)
	tree := files{"build.yaml": consFiles}
	var order []string
	target := Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings, Pulled: map[*chain.Holding]Release{h: rel}}

	res, err := route.Run(bg, tree, &recorder{order: &order}, target, "", "", "/work", nil)

	require.NoError(t, err)
	assert.True(t, res.Changed)
	assert.Contains(t, tree["build.yaml"], "image: acme/prod:v1.2.0", "the release it was given, with the form of the holding")
	assert.Equal(t, []string{"run gen"}, order)

	chk, err := route.Check(bg, tree, target, "", "")
	require.NoError(t, err)
	assert.True(t, chk[0].UpToDate)
}

func TestAPullRouteRefusesAReleaseHoldingWithNoReleaseToWrite(t *testing.T) {
	e, g, err := buildEngine(t, d("Edit", "regen", "{holding: [cons-image]}", "  postEdit:\n    - {run: gen}\n"))
	require.NoError(t, err)
	route, err := e.PullRoute(holdingNamed(t, g, "cons-image"))
	require.NoError(t, err)

	_, err = route.Run(bg, files{"build.yaml": consFiles}, &recorder{order: new([]string)}, Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings}, "", "", "/work", nil)

	require.Error(t, err, "a pulled release holding is written with the release the caller chose, and none was given")
}

func TestAPullRouteWritesAHoldingThatPinsAnotherArtifactWithItsCompanion(t *testing.T) {
	g := pinGraph(t, chaintest.Doc("Edit", "tidy", "{holding: [bro-holds-wr]}", "  postEdit:\n    - {run: gen}\n"))
	e, err := NewEngine(Builtin(), g)
	require.NoError(t, err)
	h, v := holdingNamed(t, g, "bro-holds-wr"), g.Virtual()[0]
	route, err := e.PullRoute(h, v)
	require.NoError(t, err)
	wr, err := ReleaseOf(h, "v1.7.5", "")
	require.NoError(t, err)
	la, err := ReleaseOf(v, "v0.2.6", "")
	require.NoError(t, err)
	tree := files{"go.mod": broRoot, "cmd/tool/go.mod": broTool}
	var order []string
	target := Target{Branch: "main", Line: "v2.16", Holdings: route.Holdings, Pulled: map[*chain.Holding]Release{h: wr, v: la}}

	res, err := route.Run(bg, tree, &recorder{order: &order}, target, "", "", "/work", nil)

	require.NoError(t, err)
	assert.True(t, res.Changed)
	for _, file := range []string{"go.mod", "cmd/tool/go.mod"} {
		assert.Contains(t, tree[file], "github.com/acme/wr v1.7.5", file)
		assert.Contains(t, tree[file], "github.com/acme/la v0.2.6", file)
	}
	assert.Equal(t, []string{"run gen"}, order, "the edit of the pinning holding runs once, after both are written")
}

func TestAPullRouteWritesAPinnedCompanionAloneWithTheEditOfTheHoldingItComesFrom(t *testing.T) {
	g := pinGraph(t, chaintest.Doc("Edit", "tidy", "{holding: [bro-holds-wr]}", "  postEdit:\n    - {run: gen}\n"))
	e, err := NewEngine(Builtin(), g)
	require.NoError(t, err)
	v := g.Virtual()[0]
	route, err := e.PullRoute(v)
	require.NoError(t, err, "wrangler is current and lasso is below what it requires: the companion is the whole write")
	la, err := ReleaseOf(v, "v0.2.6", "")
	require.NoError(t, err)
	tree := files{"go.mod": broRoot, "cmd/tool/go.mod": broTool}
	var order []string
	target := Target{Branch: "main", Line: "v2.16", Holdings: route.Holdings, Pulled: map[*chain.Holding]Release{v: la}}

	_, err = route.Run(bg, tree, &recorder{order: &order}, target, "", "", "/work", nil)

	require.NoError(t, err)
	assert.Contains(t, tree["go.mod"], "github.com/acme/la v0.2.6")
	assert.Contains(t, tree["go.mod"], "github.com/acme/wr v1.7.1", "wrangler is not touched")
	assert.Equal(t, []string{"run gen"}, order)
}

func TestAPullRouteRefusesAPinnedCompanionWhenNoEditFollowsTheHoldingItComesFrom(t *testing.T) {
	g := pinGraph(t)
	e, err := NewEngine(Builtin(), g)
	require.NoError(t, err)

	_, err = e.PullRoute(g.Virtual()[0])

	require.ErrorIs(t, err, ErrNoEdit)
}
