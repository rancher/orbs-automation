package bump

import (
	"testing"

	v1alpha3 "github.com/rancher/orbs-automation/internal/apis/v1alpha3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFollowUpstreamMovesTheBaseAsTheUpstreamMovedUnderItsFloor(t *testing.T) {
	tests := []struct {
		name                 string
		floor                int
		base, from, to, want string
	}{
		// The table of BRO's push-to-charts.
		{"a patch to an RC of the next patch", 108, "108.0.1", "9.0.1", "9.0.2-rc.1", "108.0.2"},
		{"an RC to a later RC of it", 108, "108.0.2", "9.0.2-rc.1", "9.0.2-rc.5", "108.0.2"},
		{"an RC to its stable", 108, "108.0.2", "9.0.2-rc.5", "9.0.2", "108.0.2"},
		{"a patch to an RC of the next minor", 108, "108.0.2", "9.0.2", "9.1.0-rc.1", "108.1.0"},
		// What charts holds for v2.15.
		{"BRO 11.0.5 to 11.0.6-rc.1", 110, "110.0.4", "11.0.5", "11.0.6-rc.1", "110.0.5"},
		{"an upstream written with its v", 110, "110.0.4", "v11.0.5", "11.0.6-rc.1", "110.0.5"},
		{"the same release again", 110, "110.0.4", "11.0.5", "11.0.5", "110.0.4"},
		// The floor is the major; when it moves, the minor and patch start over.
		{"a release to an RC of the next major, on the next floor", 109, "108.1.3", "9.1.3", "10.0.0-rc.1", "109.0.0"},
		{"a floor that moved under a patch", 111, "110.0.4", "11.0.5", "11.0.6", "111.0.0"},
		{"nothing held yet", 111, "", "", "12.0.0", "111.0.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ChartBase(v1alpha3.PatternFollowUpstream, tt.floor, tt.base, tt.from, tt.to)

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestUpstreamPatchIsTheFloorAndTheUpstreamsPatch(t *testing.T) {
	for _, tt := range []struct {
		name  string
		floor int
		to    string
		want  string
	}{
		{"a stable", 107, "0.7.3", "107.0.3"},
		{"an RC of it", 107, "0.7.3-rc.1", "107.0.3"},
		{"a tag with its v", 111, "v0.12.3", "111.0.3"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ChartBase(v1alpha3.PatternUpstreamPatch, tt.floor, "107.0.2", "0.7.2", tt.to)

			require.NoError(t, err)
			assert.Equal(t, tt.want, got, "what the branch holds does not matter")
		})
	}
}

func TestChartBaseRefusesWhatItHasNoRuleFor(t *testing.T) {
	tests := []struct {
		name, pattern        string
		floor                int
		base, from, to, want string
	}{
		{"a pattern that is not one", "weekly", 110, "110.0.4", "11.0.5", "11.0.6", "weekly"},
		{"no floor", v1alpha3.PatternUpstreamPatch, 0, "", "", "0.7.3", "floor"},
		{"a base that is not three numbers", v1alpha3.PatternFollowUpstream, 110, "110.0", "11.0.5", "11.0.6", "base"},
		{"a base with a prerelease", v1alpha3.PatternFollowUpstream, 110, "110.0.4-rc.1", "11.0.5", "11.0.6", "base"},
		{"an upstream held that is not a version", v1alpha3.PatternFollowUpstream, 110, "110.0.4", "latest", "11.0.6", "upstream"},
		{"a release that is not a version", v1alpha3.PatternFollowUpstream, 110, "110.0.4", "11.0.5", "next", "release"},
		{"an upstream major that moved under the same floor", v1alpha3.PatternFollowUpstream, 110, "110.0.4", "11.0.5", "12.0.0", "floor"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ChartBase(tt.pattern, tt.floor, tt.base, tt.from, tt.to)

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestFloorLineIsTheMinimumOfTheRange(t *testing.T) {
	for _, tt := range []struct{ rng, want string }{
		{">= 2.15.0-0 < 2.17.0-0", "v2.15"},
		{">=2.9.0-0 <2.10.0-0", "v2.9"},
		{">= v2.16.0-0", "v2.16"},
		{"< 2.17.0-0 >= 2.16.0-0", "v2.16"},
	} {
		t.Run(tt.rng, func(t *testing.T) {
			got, err := FloorLine(tt.rng)

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
	for _, rng := range []string{"", "< 2.17.0-0", "latest"} {
		_, err := FloorLine(rng)
		assert.Error(t, err, rng)
	}
}
