package bump

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// commands records the programs a strategy runs, in order, and where, failing the
// one named.
type commands struct {
	ran  []string
	fail string
}

func (c *commands) Run(_ context.Context, step chain.Step, env StepEnv) error {
	cmd := strings.Join(step.Run, " ")
	c.ran = append(c.ran, env.Dir+": "+cmd)
	if cmd == c.fail {
		return errors.New("exit 2")
	}
	return nil
}

// removeValues are chartsRemovePreviousRC's values for the chart and its CRD
// chart, with the base and upstream given.
func removeValues(base, upstream string) map[string][]string {
	return map[string][]string{"charts": {"rancher-backup", "rancher-backup-crd"}, "base": {base}, "upstream": {upstream}}
}

func removeRC(t *testing.T) Applier {
	t.Helper()
	a, err := chartsRemovePreviousRC{}.Configure(removeValues("<% oldBase %>", "<% oldUp %>"))
	require.NoError(t, err)
	return a
}

const releaseWithRC = "rancher-backup:\n  - 110.0.5+up11.0.6-rc.1\n  - 110.0.4+up11.0.5\nrancher-backup-crd:\n  - 110.0.5+up11.0.6-rc.1\n"

func TestRemovingThePreviousRCOfTheSameVersion(t *testing.T) {
	for name, release := range map[string]string{
		"an RC to the next RC of it": "11.0.6-rc.2",
		"an RC to its stable":        "11.0.6",
	} {
		t.Run(name, func(t *testing.T) {
			tree := files{"release.yaml": releaseWithRC}
			run := &commands{}

			res, err := removeRC(t).Apply(bg, tree, StrategyInput{
				Release: Release{Version: release}, Dir: "/work", Runner: run, With: removeValues("110.0.5", "11.0.6-rc.1"),
			})

			require.NoError(t, err)
			assert.Equal(t, []string{
				"/work: make remove CHART=rancher-backup VERSION=110.0.5+up11.0.6-rc.1",
				"/work: make remove CHART=rancher-backup-crd VERSION=110.0.5+up11.0.6-rc.1",
			}, run.ran)
			assert.Equal(t, "rancher-backup:\n  - 110.0.4+up11.0.5\nrancher-backup-crd: []\n", tree["release.yaml"])
			assert.True(t, res.Changed)
			assert.NotEmpty(t, res.Changes)
		})
	}
}

func TestOnlyAChartWhoseRCReleaseYAMLListsHasItRemoved(t *testing.T) {
	tree := files{"release.yaml": "rancher-backup:\n  - 110.0.5+up11.0.6-rc.1\nrancher-backup-crd:\n  - 110.0.4+up11.0.5\n"}
	run := &commands{}

	_, err := removeRC(t).Apply(bg, tree, StrategyInput{
		Release: Release{Version: "11.0.6"}, Dir: "/work", Runner: run, With: removeValues("110.0.5", "11.0.6-rc.1"),
	})

	require.NoError(t, err)
	assert.Equal(t, []string{"/work: make remove CHART=rancher-backup VERSION=110.0.5+up11.0.6-rc.1"}, run.ran, "the CRD chart's RC is already gone")
	assert.Equal(t, "rancher-backup: []\nrancher-backup-crd:\n  - 110.0.4+up11.0.5\n", tree["release.yaml"])
}

func TestAFailedRemoveOfAListedRCStopsTheRun(t *testing.T) {
	tree := files{"release.yaml": releaseWithRC}
	run := &commands{fail: "make remove CHART=rancher-backup VERSION=110.0.5+up11.0.6-rc.1"}

	_, err := removeRC(t).Apply(bg, tree, StrategyInput{
		Release: Release{Version: "11.0.6"}, Dir: "/work", Runner: run, With: removeValues("110.0.5", "11.0.6-rc.1"),
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "make remove CHART=rancher-backup")
	assert.Equal(t, releaseWithRC, tree["release.yaml"], "release.yaml is left as it was")
}

func TestNothingIsRemovedWhenTheHeldUpstreamIsNoRCOfTheRelease(t *testing.T) {
	for name, tt := range map[string]struct{ held, release string }{
		"a stable to the next RC":            {"11.0.5", "11.0.6-rc.1"},
		"an RC to an RC of the next version": {"11.0.5-rc.2", "11.0.6-rc.1"},
	} {
		t.Run(name, func(t *testing.T) {
			tree := files{"release.yaml": releaseWithRC}
			run := &commands{}

			res, err := removeRC(t).Apply(bg, tree, StrategyInput{
				Release: Release{Version: tt.release}, Dir: "/work", Runner: run, With: removeValues("110.0.4", tt.held),
			})

			require.NoError(t, err)
			assert.Empty(t, run.ran)
			assert.Equal(t, releaseWithRC, tree["release.yaml"])
			assert.False(t, res.Changed)
		})
	}
}

func releaseEntryWith(t *testing.T) Applier {
	t.Helper()
	a, err := chartsReleaseEntry{}.Configure(map[string][]string{"charts": {"rancher-backup", "rancher-backup-crd"}, "chartBase": {"<% chartBase %>"}})
	require.NoError(t, err)
	return a
}

func TestAReleaseEntryListsTheChartVersionFirstInReleaseYAML(t *testing.T) {
	tree := files{"release.yaml": "fleet:\n  - 110.0.5+up0.16.5\nrancher-backup:\n  - 110.0.4+up11.0.5\n"}

	res, err := releaseEntryWith(t).Apply(bg, tree, StrategyInput{
		Release: Release{Version: "11.0.6-rc.1"},
		With:    map[string][]string{"charts": {"rancher-backup", "rancher-backup-crd"}, "chartBase": {"110.0.5"}},
	})

	require.NoError(t, err)
	assert.Equal(t, "fleet:\n  - 110.0.5+up0.16.5\n"+
		"rancher-backup:\n  - 110.0.5+up11.0.6-rc.1\n  - 110.0.4+up11.0.5\n"+
		"rancher-backup-crd:\n  - 110.0.5+up11.0.6-rc.1\n", tree["release.yaml"], "a chart not listed yet gets its key")
	assert.True(t, res.Changed)
	assert.Len(t, res.Changes, 2)
}

func TestAReleaseEntryOfAVersionAlreadyListedChangesNothing(t *testing.T) {
	const listed = "rancher-backup:\n  - 110.0.5+up11.0.6-rc.1\nrancher-backup-crd:\n  - 110.0.5+up11.0.6-rc.1\n"
	tree := files{"release.yaml": listed}

	res, err := releaseEntryWith(t).Apply(bg, tree, StrategyInput{
		Release: Release{Version: "11.0.6-rc.1"},
		With:    map[string][]string{"charts": {"rancher-backup", "rancher-backup-crd"}, "chartBase": {"110.0.5"}},
	})

	require.NoError(t, err)
	assert.Equal(t, listed, tree["release.yaml"])
	assert.False(t, res.Changed)
}

func TestChartsReleaseEntryTakesItsValues(t *testing.T) {
	tests := []struct {
		name string
		with map[string][]string
		want string
	}{
		{"no charts", map[string][]string{"chartBase": {"<% c %>"}}, "charts"},
		{"no chartBase", map[string][]string{"charts": {"a"}}, "chartBase"},
		{"a chartBase that is a list", map[string][]string{"charts": {"a"}, "chartBase": {"<% c %>", "<% d %>"}}, "chartBase"},
		{"the package it took before", map[string][]string{"package": {"a"}, "charts": {"a"}, "chartBase": {"<% c %>"}}, "package"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := chartsReleaseEntry{}.Configure(tt.with)

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestChartsRemovePreviousRCTakesItsValues(t *testing.T) {
	tests := []struct {
		name string
		with map[string][]string
		want string
	}{
		{"no charts", map[string][]string{"base": {"<% b %>"}, "upstream": {"<% u %>"}}, "charts"},
		{"no base", map[string][]string{"charts": {"a"}, "upstream": {"<% u %>"}}, "base"},
		{"no upstream", map[string][]string{"charts": {"a"}, "base": {"<% b %>"}}, "upstream"},
		{"a value it does not take", map[string][]string{"charts": {"a"}, "base": {"<% b %>"}, "upstream": {"<% u %>"}, "colour": {"red"}}, "colour"},
		{"an empty chart in the list", map[string][]string{"charts": {"a", "", "b"}, "base": {"<% b %>"}, "upstream": {"<% u %>"}}, "charts"},
		{"a base that is a list", map[string][]string{"charts": {"a"}, "base": {"<% b %>", "<% c %>"}, "upstream": {"<% u %>"}}, "base"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := chartsRemovePreviousRC{}.Configure(tt.with)

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}
