package bump

import (
	"context"
	"strings"
	"testing"

	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// commands records the programs a strategy runs, in order, and where.
type commands struct{ ran []string }

func (c *commands) Run(_ context.Context, step chain.Step, env StepEnv) error {
	c.ran = append(c.ran, env.Dir+": "+strings.Join(step.Run, " "))
	return nil
}

const removeWith = "rancher-backup,rancher-backup-crd"

// ones is a strategy's values, each written as one string.
func ones(with map[string]string) map[string][]string {
	out := make(map[string][]string, len(with))
	for k, v := range with {
		out[k] = []string{v}
	}
	return out
}

func removeRC(t *testing.T) Applier {
	t.Helper()
	a, err := chartsRemovePreviousRC{}.Configure(ones(map[string]string{"charts": removeWith, "base": "{oldBase}", "upstream": "{oldUp}"}))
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
				Release: Release{Version: release}, Dir: "/work", Runner: run,
				With: ones(map[string]string{"charts": removeWith, "base": "110.0.5", "upstream": "11.0.6-rc.1"}),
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

func TestNothingIsRemovedWhenTheHeldUpstreamIsNoRCOfTheRelease(t *testing.T) {
	for name, tt := range map[string]struct{ held, release string }{
		"a stable to the next RC":            {"11.0.5", "11.0.6-rc.1"},
		"an RC to an RC of the next version": {"11.0.5-rc.2", "11.0.6-rc.1"},
	} {
		t.Run(name, func(t *testing.T) {
			tree := files{"release.yaml": releaseWithRC}
			run := &commands{}

			res, err := removeRC(t).Apply(bg, tree, StrategyInput{
				Release: Release{Version: tt.release}, Dir: "/work", Runner: run,
				With: ones(map[string]string{"charts": removeWith, "base": "110.0.4", "upstream": tt.held}),
			})

			require.NoError(t, err)
			assert.Empty(t, run.ran)
			assert.Equal(t, releaseWithRC, tree["release.yaml"])
			assert.False(t, res.Changed)
		})
	}
}

func TestChartsRemovePreviousRCTakesItsValues(t *testing.T) {
	tests := []struct {
		name string
		with map[string]string
		want string
	}{
		{"no charts", map[string]string{"base": "{b}", "upstream": "{u}"}, "charts"},
		{"no base", map[string]string{"charts": "a", "upstream": "{u}"}, "base"},
		{"no upstream", map[string]string{"charts": "a", "base": "{b}"}, "upstream"},
		{"a value it does not take", map[string]string{"charts": "a", "base": "{b}", "upstream": "{u}", "colour": "red"}, "colour"},
		{"an empty chart in the list", map[string]string{"charts": "a,,b", "base": "{b}", "upstream": "{u}"}, "charts"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := chartsRemovePreviousRC{}.Configure(ones(tt.with))

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}
