package bump

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFollowUpstreamMovesTheBaseAsTheUpstreamMoved(t *testing.T) {
	rule, err := RuleNamed("followUpstream")
	require.NoError(t, err)
	tests := []struct {
		name, base, from, to, want string
	}{
		// The table of BRO's push-to-charts.
		{"a patch to an RC of the next patch", "108.0.1", "9.0.1", "9.0.2-rc.1", "108.0.2"},
		{"an RC to a later RC of it", "108.0.2", "9.0.2-rc.1", "9.0.2-rc.5", "108.0.2"},
		{"an RC to its stable", "108.0.2", "9.0.2-rc.5", "9.0.2", "108.0.2"},
		{"a patch to an RC of the next minor", "108.0.2", "9.0.2", "9.1.0-rc.1", "108.1.0"},
		{"a release to an RC of the next major", "108.1.3", "9.1.3", "10.0.0-rc.1", "109.0.0"},
		// What charts holds for v2.15.
		{"BRO 11.0.5 to 11.0.6-rc.1", "110.0.4", "11.0.5", "11.0.6-rc.1", "110.0.5"},
		{"an upstream written with its v", "110.0.4", "v11.0.5", "11.0.6-rc.1", "110.0.5"},
		{"the same release again", "110.0.4", "11.0.5", "11.0.5", "110.0.4"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := rule.Compute(map[string]string{"base": tt.base, "from": tt.from}, Release{Version: tt.to})

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFollowUpstreamRefusesWhatIsNotAVersion(t *testing.T) {
	rule, err := RuleNamed("followUpstream")
	require.NoError(t, err)
	tests := []struct {
		name, base, from, to, want string
	}{
		{"a base that is not three numbers", "110.0", "11.0.5", "11.0.6", "base"},
		{"a base with a prerelease", "110.0.4-rc.1", "11.0.5", "11.0.6", "base"},
		{"an upstream held that is not a version", "110.0.4", "latest", "11.0.6", "from"},
		{"a release that is not a version", "110.0.4", "11.0.5", "next", "release"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := rule.Compute(map[string]string{"base": tt.base, "from": tt.from}, Release{Version: tt.to})

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestARuleIsFoundByItsNameOnly(t *testing.T) {
	_, err := RuleNamed("nope")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "followUpstream", "the error names the rules there are")
	assert.Equal(t, []string{"base", "from"}, Rules()["followUpstream"].Inputs())
}
