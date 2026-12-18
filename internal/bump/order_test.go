package bump

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/rancher/orbs-automation/internal/chain/chaintest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recordingStrategy is a strategy that writes nothing and records, in order, that
// it ran and the values it was configured with.
type recordingStrategy struct {
	name  string
	order *[]string
}

func (s recordingStrategy) Name() string { return s.name }

func (s recordingStrategy) Configure(map[string][]string) (Applier, error) {
	return recordingApplier{name: s.name, order: s.order}, nil
}

type recordingApplier struct {
	name  string
	order *[]string
}

// Apply records the values it is given for the target, which are its configured
// values rendered over the Edit's context; the items of a list are joined by |.
func (a recordingApplier) Apply(_ context.Context, _ WritableTree, in StrategyInput) (Result, error) {
	keys := slices.Sorted(maps.Keys(in.With))
	var with []string
	for _, k := range keys {
		with = append(with, k+"="+strings.Join(in.With[k], "|"))
	}
	*a.order = append(*a.order, "strategy "+a.name+" "+strings.Join(with, ","))
	return Result{}, nil
}

// orderRoute builds the engine over the test world and the extra documents, with
// the built-in strategies and the recording ones named, and returns the route from
// prod.
func orderRoute(t *testing.T, order *[]string, strategies []string, extra ...string) Route {
	t.Helper()
	g := chaintest.Load(t, world(extra...)...)
	reg := Builtin()
	for _, name := range strategies {
		reg.Register(recordingStrategy{name: name, order: order})
	}
	e, err := NewEngine(reg, g)
	require.NoError(t, err)
	return e.RoutesFrom(g.Project("prod"))[0]
}

func TestAStrategyStepRunsInItsPlaceBeforeTheWriteWithItsOwnValues(t *testing.T) {
	var order []string
	route := orderRoute(t, &order, []string{"first", "action"},
		d("Edit", "bump", "{holding: cons-image}",
			"  preEdit:\n    - {run: before}\n    - {strategy: {name: first, with: {a: \"1\"}}}\n    - {run: between}\n  action: {name: action}\n"),
	)
	tree := files{"build.yaml": consFiles}
	rec := &recorder{order: &order}
	var units []Unit

	_, err := route.Run(bg, tree, rec, Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings[:1]}, "v1.2.0", "abc", "/work", func(_ context.Context, u Unit) error {
		order = append(order, fmt.Sprintf("unit %s", u.Kind))
		units = append(units, u)
		return nil
	})

	require.NoError(t, err)
	assert.Equal(t, []string{
		"run before", "unit step",
		"strategy first a=1", "unit strategy",
		"run between", "unit step",
		"strategy action ", "unit edit",
	}, order)
	require.Len(t, units, 4)
	assert.Equal(t, Unit{Kind: UnitStrategy, Phase: PreEdit, Edit: "bump", Strategy: "first", Index: 1}, units[1], "the step names its place")
}

func TestAStrategyStepRunsInItsPlaceAfterTheWrite(t *testing.T) {
	var order []string
	route := orderRoute(t, &order, []string{"after"},
		d("Edit", "bump", "{holding: cons-image}",
			"  postEdit:\n    - {run: before}\n    - {strategy: {name: after, with: {tag: \"<% tag %>\"}}}\n    - {run: last}\n"),
	)
	var units []Unit

	_, err := route.Run(bg, files{"build.yaml": consFiles}, &recorder{order: &order}, Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings[:1]}, "v1.2.0", "abc", "/work", func(_ context.Context, u Unit) error {
		order = append(order, fmt.Sprintf("unit %s", u.Kind))
		units = append(units, u)
		return nil
	})

	require.NoError(t, err)
	assert.Equal(t, []string{
		"unit edit",
		"run before", "unit step",
		"strategy after tag=v1.2.0", "unit strategy",
		"run last", "unit step",
	}, order)
	assert.Equal(t, Unit{Kind: UnitStrategy, Phase: PostEdit, Edit: "bump", Strategy: "after", Index: 1}, units[2], "the step names its place")
}

func TestAPostEditStrategyStepIsConfiguredWhenTheEngineIsBuilt(t *testing.T) {
	g := chaintest.Load(t, world(d("Edit", "bump", "{holding: cons-image}", "  postEdit:\n    - {strategy: {name: nope}}\n"))...)

	_, err := NewEngine(Builtin(), g)

	require.Error(t, err)
	assert.Contains(t, err.Error(), `Edit "bump": postEdit[0]`)
	assert.Contains(t, err.Error(), "nope")
}

func TestAStrategyStepIsConfiguredWhenTheEngineIsBuilt(t *testing.T) {
	g := chaintest.Load(t, world(d("Edit", "bump", "{holding: cons-image}", "  preEdit:\n    - {strategy: {name: nope}}\n"))...)

	_, err := NewEngine(Builtin(), g)

	require.Error(t, err)
	assert.Contains(t, err.Error(), `Edit "bump"`)
	assert.Contains(t, err.Error(), "nope")
}

func TestAnEditRunsItsPreEditStepsThenItsActionThenItsPostEditSteps(t *testing.T) {
	var order []string
	route := orderRoute(t, &order, []string{"record"},
		d("Edit", "bump", "{holding: cons-image}", "  preEdit:\n    - {run: before}\n  action: {name: record, with: {k: v}}\n  postEdit:\n    - {run: after}\n"),
	)
	tree := files{"build.yaml": consFiles}
	rec := &recorder{order: &order}

	_, err := route.Run(bg, tree, rec, Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings[:1]}, "v1.2.0", "abc", "/work", func(_ context.Context, u Unit) error {
		order = append(order, fmt.Sprintf("unit %s", u.Kind))
		return nil
	})

	require.NoError(t, err)
	assert.Equal(t, []string{
		"run before", "unit step",
		"strategy record k=v", "unit edit",
		"run after", "unit step",
	}, order, "the action is the write and its strategy, one unit")
}
