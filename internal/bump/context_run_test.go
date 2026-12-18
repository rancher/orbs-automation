package bump

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const consPackage = "url: https://github.com/acme/prod/releases/download/v1.0.0/prod-1.0.0.tgz\nversion: 110.0.4\n"

func TestAStepsArgumentsAreRenderedOverTheContext(t *testing.T) {
	var order []string
	route := orderRoute(t, &order, nil,
		d("Edit", "bump", "{holding: cons-chart}", "  postEdit:\n    - {run: [make, prepare, \"PACKAGE=<% sourceRepo %>\"]}\n    - {run: [echo, \"up<% version %>\", \"<%% literal %>\"]}\n"))
	rec := &recorder{order: &order}

	_, err := route.Run(bg, files{"pkg.yaml": consPackage}, rec, Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings[1:2]}, "v1.0.1", "abc", "/work", nil)

	require.NoError(t, err)
	assert.Equal(t, []string{"run make prepare PACKAGE=acme/prod", "run echo up1.0.1 <% literal %>"}, order)
}

func TestWithTitleReplacesTheFirstLineAndKeepsTheRest(t *testing.T) {
	assert.Equal(t, "chore: Refresh\n\nAutomation: gero ship", WithTitle("Run `make clean`\n\nAutomation: gero ship", "chore: Refresh"))
	assert.Equal(t, "chore: Refresh", WithTitle("Run `make clean`", "chore: Refresh"))
	assert.Equal(t, "Run `make clean`\n\nbody", WithTitle("Run `make clean`\n\nbody", ""), "no title leaves the message")
}

func TestAUnitsTitleIsItsCommitRenderedOverTheContext(t *testing.T) {
	var order []string
	route := orderRoute(t, &order, []string{"remove", "bump"},
		d("Edit", "bump", "{holding: cons-chart}",
			"  preEdit:\n    - {strategy: {name: remove, commitTitle: \"Remove previous RC of <% sourceRepo %>\"}}\n"+
				"  action: {name: bump, commitTitle: \"List <% version %>\"}\n"+
				"  postEdit:\n    - {run: [make, clean], commitTitle: \"Refresh <% tag %>\"}\n    - {run: [make, charts]}\n"))
	titles := map[string]string{}

	_, err := route.Run(bg, files{"pkg.yaml": consPackage}, &recorder{order: &order}, Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings[1:2]}, "v1.0.1", "abc", "/work", func(_ context.Context, u Unit) error {
		titles[string(u.Kind)+" "+u.Strategy+strings.Join(u.Run, " ")] = u.Title
		return nil
	})

	require.NoError(t, err)
	assert.Equal(t, map[string]string{
		"strategy remove":  "Remove previous RC of acme/prod",
		"edit ":            "List 1.0.1",
		"step make clean":  "Refresh v1.0.1",
		"step make charts": "",
	}, titles, "a unit with no commit has no title")
}

func TestTheWritesTitleIsTheActionsCommitTitleRenderedOverItsContext(t *testing.T) {
	var order []string
	route := orderRoute(t, &order, nil,
		d("Edit", "bump", "{holding: cons-chart}", "  action: {commitTitle: \"Update package.yaml for <% tag %>\"}\n"))
	target := Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings[1:2]}
	var write Unit

	_, err := route.Run(bg, files{"pkg.yaml": consPackage}, &recorder{order: &order}, target, "v1.0.1", "abc", "/work", func(_ context.Context, u Unit) error {
		if u.Kind == UnitEdit {
			write = u
		}
		return nil
	})

	require.NoError(t, err)
	assert.Equal(t, "Update package.yaml for v1.0.1", write.Title)
	template, err := route.WriteCommit(target)
	require.NoError(t, err)
	assert.Equal(t, "Update package.yaml for <% tag %>", template, "what a plan renders the write's title from")
}

func TestTheEditsOfOneChangeGiveTheWriteOneTitle(t *testing.T) {
	var order []string
	route := orderRoute(t, &order, []string{"bump"},
		d("Edit", "one", "{holding: cons-chart}", "  action: {name: bump, commitTitle: a}\n"),
		d("Edit", "two", "{holding: cons-chart}", "  action: {commitTitle: b}\n  postEdit:\n    - {run: x}\n"))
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
