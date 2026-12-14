package bump

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/rancher/orbs-automation/internal/chain/chaintest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// consBase is the chart's own base version in cons' package file, kept beside
// prod's chart.
var consBase = d("Holding", "cons-base", "{project: cons, artifact: prod-chart}", "  at: {file: pkg.yaml, key: version}\n  holds: {kind: ownVersion, stage: dev}\n")

const (
	consPackage = "url: https://github.com/acme/prod/releases/download/v1.0.0/prod-1.0.0.tgz\nversion: 110.0.4\n"
	bumpEdit    = "  preEdit:\n" +
		"    - {load: {holding: cons-base, as: oldBase}}\n" +
		"    - {load: {holding: cons-chart, as: oldUp}}\n" +
		"    - {compute: {holding: cons-base, rule: followUpstream, base: \"{oldBase}\", from: \"{oldUp}\", as: chartBase}}\n" +
		"    - {strategy: {name: remove, with: {base: \"{oldBase}\", up: \"{oldUp}\"}}}\n" +
		"  strategy: {name: bump, with: {chartBase: \"{chartBase}\", to: \"{version}\"}}\n"
)

func TestAnEditLoadsComputesAndWritesTheOwnVersionWithWhatItWorkedOut(t *testing.T) {
	var order []string
	route := orderRoute(t, &order, []string{"remove", "bump"},
		consBase, d("Edit", "bump", "{holding: [cons-chart, cons-base]}", bumpEdit))
	tree := files{"pkg.yaml": consPackage}
	var units []Unit

	res, err := route.Run(bg, tree, &recorder{order: &order}, Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings[1:2]}, "v1.0.1", "abc", "/work", func(_ context.Context, u Unit) error {
		order = append(order, fmt.Sprintf("unit %s", u.Kind))
		units = append(units, u)
		return nil
	})

	require.NoError(t, err)
	assert.Equal(t, []string{
		"strategy remove base=110.0.4,up=1.0.0", "unit strategy",
		"unit edit",
		"strategy bump chartBase=110.0.5,to=1.0.1", "unit strategy",
	}, order, "a load and a compute change no file, so they make no unit")
	assert.Equal(t, "url: https://github.com/acme/prod/releases/download/v1.0.1/prod-1.0.1.tgz\nversion: 110.0.5\n", tree["pkg.yaml"])
	require.Len(t, units, 3)
	assert.Len(t, units[1].Changes, 2, "the write is the chart's URL and the base")
	assert.True(t, res.Changed)
}

func TestAnUpstreamRCToItsStableKeepsTheBase(t *testing.T) {
	var order []string
	route := orderRoute(t, &order, []string{"remove", "bump"},
		consBase, d("Edit", "bump", "{holding: [cons-chart, cons-base]}", bumpEdit))
	tree := files{"pkg.yaml": "url: https://github.com/acme/prod/releases/download/v1.0.1-rc.2/prod-1.0.1-rc.2.tgz\nversion: 110.0.5\n"}

	_, err := route.Run(bg, tree, &recorder{order: &order}, Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings[1:2]}, "v1.0.1", "abc", "/work", nil)

	require.NoError(t, err)
	assert.Contains(t, order, "strategy remove base=110.0.5,up=1.0.1-rc.2")
	assert.Contains(t, order, "strategy bump chartBase=110.0.5,to=1.0.1")
	assert.Contains(t, tree["pkg.yaml"], "version: 110.0.5\n")
}

func TestTheValuesOfATargetAreWorkedOutWithoutWritingAnything(t *testing.T) {
	var order []string
	route := orderRoute(t, &order, []string{"remove", "bump"},
		consBase, d("Edit", "bump", "{holding: [cons-chart, cons-base]}", bumpEdit))
	tree := files{"pkg.yaml": consPackage}

	got, err := route.Values(bg, tree, Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings[1:2]}, "v1.0.1", "abc")

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"oldBase": "110.0.4", "oldUp": "1.0.0", "chartBase": "110.0.5", "subject": "prod"}, got, "the subject and the names the steps make, and not the release's")
	assert.Equal(t, consPackage, tree["pkg.yaml"], "nothing is written")
	assert.Empty(t, order, "no strategy runs")
}

func TestTheSubjectIsTheEditsElseTheProducersName(t *testing.T) {
	target := func(route Route) Target {
		return Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings[1:2]}
	}

	t.Run("an Edit that gives one", func(t *testing.T) {
		var order []string
		route := orderRoute(t, &order, []string{"bump"},
			d("Edit", "bump", "{holding: cons-chart}", "  subject: rancher-backup\n  strategy: {name: bump, with: {charts: [\"{subject}\", \"{subject}-crd\"]}}\n"))

		values, err := route.Values(bg, files{"pkg.yaml": consPackage}, target(route), "v1.0.1", "abc")
		require.NoError(t, err)
		assert.Equal(t, "rancher-backup", values["subject"])

		_, err = route.Run(bg, files{"pkg.yaml": consPackage}, &recorder{order: &order}, target(route), "v1.0.1", "abc", "/work", nil)
		require.NoError(t, err)
		assert.Contains(t, order, "strategy bump charts=rancher-backup|rancher-backup-crd")
	})
	t.Run("an Edit that gives none", func(t *testing.T) {
		var order []string
		route := orderRoute(t, &order, []string{"bump"},
			d("Edit", "bump", "{holding: cons-chart}", "  strategy: {name: bump, with: {name: \"{subject}\"}}\n"))

		values, err := route.Values(bg, files{"pkg.yaml": consPackage}, target(route), "v1.0.1", "abc")
		require.NoError(t, err)
		assert.Equal(t, "prod", values["subject"], "the producer's config name, as {source}")
	})
	t.Run("two Edits of one change that give different ones", func(t *testing.T) {
		var order []string
		route := orderRoute(t, &order, []string{"bump"},
			d("Edit", "one", "{holding: cons-chart}", "  subject: a\n  strategy: {name: bump}\n"),
			d("Edit", "two", "{holding: cons-chart}", "  subject: b\n  postEdit:\n    - {run: x}\n"))

		_, err := route.Values(bg, files{"pkg.yaml": consPackage}, target(route), "v1.0.1", "abc")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "subject")
	})
}

func TestAStepsArgumentsAreRenderedOverTheContext(t *testing.T) {
	var order []string
	route := orderRoute(t, &order, nil,
		consBase, d("Edit", "bump", "{holding: [cons-chart, cons-base]}", "  subject: rancher-backup\n"+
			"  preEdit:\n    - {load: {holding: cons-base, as: oldBase}}\n    - {load: {holding: cons-chart, as: oldUp}}\n"+
			"    - {compute: {holding: cons-base, rule: followUpstream, base: \"{oldBase}\", from: \"{oldUp}\", as: chartBase}}\n"+
			"  postEdit:\n    - {run: [make, prepare, \"PACKAGE={subject}\"]}\n    - {run: [echo, \"{chartBase}+up{version}\", \"{{literal}}\"]}\n"))
	rec := &recorder{order: &order}

	_, err := route.Run(bg, files{"pkg.yaml": consPackage}, rec, Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings[1:2]}, "v1.0.1", "abc", "/work", nil)

	require.NoError(t, err)
	assert.Equal(t, []string{"run make prepare PACKAGE=rancher-backup", "run echo 110.0.5+up1.0.1 {literal}"}, order)
}

func TestWithTitleReplacesTheFirstLineAndKeepsTheRest(t *testing.T) {
	assert.Equal(t, "chore: Refresh\n\nAutomation: gero ship", WithTitle("Run `make clean`\n\nAutomation: gero ship", "chore: Refresh"))
	assert.Equal(t, "chore: Refresh", WithTitle("Run `make clean`", "chore: Refresh"))
	assert.Equal(t, "Run `make clean`\n\nbody", WithTitle("Run `make clean`\n\nbody", ""), "no title leaves the message")
}

func TestAUnitsTitleIsItsCommitRenderedOverTheContext(t *testing.T) {
	var order []string
	route := orderRoute(t, &order, []string{"remove", "bump"},
		consBase, d("Edit", "bump", "{holding: [cons-chart, cons-base]}", "  subject: rancher-backup\n"+
			"  preEdit:\n    - {load: {holding: cons-base, as: oldBase}}\n    - {load: {holding: cons-chart, as: oldUp}}\n"+
			"    - {compute: {holding: cons-base, rule: followUpstream, base: \"{oldBase}\", from: \"{oldUp}\", as: chartBase}}\n"+
			"    - {strategy: {name: remove, commitTitle: \"Remove previous RC {subject} {oldBase}+up{oldUp}\"}}\n"+
			"  strategy: {name: bump, commitTitle: \"List {subject} {chartBase}+up{version}\"}\n"+
			"  postEdit:\n    - {run: [make, clean], commitTitle: \"Refresh {subject}\"}\n    - {run: [make, charts]}\n"))
	titles := map[string]string{}

	_, err := route.Run(bg, files{"pkg.yaml": consPackage}, &recorder{order: &order}, Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings[1:2]}, "v1.0.1", "abc", "/work", func(_ context.Context, u Unit) error {
		titles[string(u.Kind)+" "+u.Strategy+strings.Join(u.Run, " ")] = u.Title
		return nil
	})

	require.NoError(t, err)
	assert.Equal(t, map[string]string{
		"strategy remove":  "Remove previous RC rancher-backup 110.0.4+up1.0.0",
		"edit ":            "",
		"strategy bump":    "List rancher-backup 110.0.5+up1.0.1",
		"step make clean":  "Refresh rancher-backup",
		"step make charts": "",
	}, titles, "a unit with no commit has no title")
}

func TestTheWritesTitleIsTheEditsCommitTitleRenderedOverItsContext(t *testing.T) {
	var order []string
	route := orderRoute(t, &order, nil,
		consBase, d("Edit", "bump", "{holding: [cons-chart, cons-base]}", "  subject: rancher-backup\n"+
			"  commitTitle: \"Update {subject} package.yaml for {tag} to {chartBase}\"\n"+
			"  preEdit:\n    - {load: {holding: cons-base, as: oldBase}}\n    - {load: {holding: cons-chart, as: oldUp}}\n"+
			"    - {compute: {holding: cons-base, rule: followUpstream, base: \"{oldBase}\", from: \"{oldUp}\", as: chartBase}}\n"))
	target := Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings[1:2]}
	var write Unit

	_, err := route.Run(bg, files{"pkg.yaml": consPackage}, &recorder{order: &order}, target, "v1.0.1", "abc", "/work", func(_ context.Context, u Unit) error {
		if u.Kind == UnitEdit {
			write = u
		}
		return nil
	})

	require.NoError(t, err)
	assert.Equal(t, "Update rancher-backup package.yaml for v1.0.1 to 110.0.5", write.Title)
	template, err := route.WriteCommit(target)
	require.NoError(t, err)
	assert.Equal(t, "Update {subject} package.yaml for {tag} to {chartBase}", template, "what a plan renders the write's title from")
}

func TestTheEditsOfOneChangeGiveTheWriteOneTitle(t *testing.T) {
	var order []string
	route := orderRoute(t, &order, []string{"bump"},
		d("Edit", "one", "{holding: cons-chart}", "  commitTitle: a\n  strategy: {name: bump}\n"),
		d("Edit", "two", "{holding: cons-chart}", "  commitTitle: b\n  postEdit:\n    - {run: x}\n"))
	target := Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings[1:2]}

	_, err := route.WriteCommit(target)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "commit title")

	_, err = route.Run(bg, files{"pkg.yaml": consPackage}, &recorder{order: &order}, target, "v1.0.1", "abc", "/work", nil)
	require.Error(t, err, "a run refuses it too")
}

func TestAStepThatJoinsTheNextIsMarkedSo(t *testing.T) {
	var order []string
	route := orderRoute(t, &order, nil,
		d("Edit", "bump", "{holding: cons-chart}", "  postEdit:\n    - {run: [make, prepare], joinNext: true}\n    - {run: [make, clean]}\n"))
	var units []Unit

	_, err := route.Run(bg, files{"pkg.yaml": consPackage}, &recorder{order: &order}, Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings[1:2]}, "v1.0.1", "abc", "/work", func(_ context.Context, u Unit) error {
		units = append(units, u)
		return nil
	})

	require.NoError(t, err)
	require.Len(t, units, 3, "the write and the two steps")
	assert.True(t, units[1].JoinNext, "make prepare joins the next commit")
	assert.False(t, units[2].JoinNext)
}

func TestAComputeStepsRuleIsCheckedWhenTheEngineIsBuilt(t *testing.T) {
	tests := []struct {
		name, compute, want string
	}{
		{"a rule gero does not have", "{holding: cons-base, rule: nope, as: c}", "nope"},
		{"an input the rule needs and is not given", "{holding: cons-base, rule: followUpstream, base: \"1.0.0\", as: c}", "from"},
		{"an input the rule does not take", "{holding: cons-base, rule: followUpstream, base: \"1.0.0\", from: \"1.0.0\", colour: red, as: c}", "colour"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := chaintest.Load(t, world(consBase, d("Edit", "bump", "{holding: [cons-chart, cons-base]}", "  preEdit:\n    - {compute: "+tt.compute+"}\n"))...)

			_, err := NewEngine(Builtin(), g)

			require.Error(t, err)
			assert.Contains(t, err.Error(), `Edit "bump"`)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}
