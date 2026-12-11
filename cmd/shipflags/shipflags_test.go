package shipflags

import (
	"testing"

	"github.com/rancher/orbs-automation/internal/cli/ship"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func parsed(t *testing.T, args ...string) ship.Options {
	t.Helper()
	var in ship.Options
	cmd := &cobra.Command{Use: "ship", RunE: func(*cobra.Command, []string) error { return nil }}
	Bind(cmd, &in)
	cmd.SetArgs(args)
	require.NoError(t, cmd.Execute())
	return in
}

func TestRefreshAloneIsAlways(t *testing.T) {
	assert.Equal(t, "always", parsed(t, "--refresh").Refresh)
}

func TestRefreshTakesAMode(t *testing.T) {
	assert.Equal(t, "conflict", parsed(t, "--refresh=conflict").Refresh)
	assert.Equal(t, "off", parsed(t, "--refresh=off").Refresh)
}

func TestRefreshNotGivenIsEmptySoTheSettingsDecide(t *testing.T) {
	assert.Empty(t, parsed(t).Refresh)
}
