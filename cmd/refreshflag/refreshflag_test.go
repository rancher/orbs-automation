package refreshflag

import (
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func parsed(t *testing.T, args ...string) string {
	t.Helper()
	var got string
	flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
	Bind(flags, &got, "release")
	require.NoError(t, flags.Parse(args))
	return got
}

func TestRefreshAloneIsAlways(t *testing.T) {
	assert.Equal(t, "always", parsed(t, "--refresh"))
}

func TestRefreshTakesAMode(t *testing.T) {
	assert.Equal(t, "conflict", parsed(t, "--refresh=conflict"))
	assert.Equal(t, "off", parsed(t, "--refresh=off"))
}

func TestRefreshNotGivenIsEmptySoTheSettingsDecide(t *testing.T) {
	assert.Empty(t, parsed(t))
}
