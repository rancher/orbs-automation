package semver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHighest(t *testing.T) {
	tests := []struct {
		name  string
		names []string
		want  string
		ok    bool
	}{
		{"stable and its RC on one commit", []string{"v0.0.12-rc.5", "v0.0.12"}, "v0.0.12", true},
		{"same, other order", []string{"v0.0.12", "v0.0.12-rc.5"}, "v0.0.12", true},
		{"one stable", []string{"v0.0.12"}, "v0.0.12", true},
		{"one prerelease", []string{"v0.0.13-rc.1"}, "v0.0.13-rc.1", true},
		{"rc10 above rc9", []string{"v1.0.0-rc9", "v1.0.0-rc10"}, "v1.0.0-rc10", true},
		{"non-SemVer skipped", []string{"main-abc1234", "v1.2.3", "latest"}, "v1.2.3", true},
		{"without v, named as is", []string{"1.2.3", "v1.2.2"}, "1.2.3", true},
		{"respin by build metadata", []string{"v1.35.0+k3s1", "v1.35.0+k3s3"}, "v1.35.0+k3s3", true},
		{"no SemVer tag", []string{"main-abc1234"}, "", false},
		{"none", nil, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Highest(tt.names)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPreviousRelease(t *testing.T) {
	tests := []struct {
		name  string
		names []string
		next  string
		want  string
		ok    bool
	}{
		{"first RC follows the previous stable, not the RC on its commit", []string{"v0.0.12-rc.5", "v0.0.12"}, "v0.0.13-rc.1", "v0.0.12", true},
		{"later RC follows the RC before it", []string{"v0.0.12", "v0.0.13-rc.1"}, "v0.0.13-rc.2", "v0.0.13-rc.1", true},
		{"stable follows the previous stable", []string{"v0.0.12", "v0.0.13-rc.1", "v0.0.13-rc.2"}, "v0.0.13", "v0.0.12", true},
		{"older line follows its own stable", []string{"v1.2.4", "v1.3.0"}, "v1.2.5", "v1.2.4", true},
		{"RC with no stable below", []string{"v1.3.0-rc.1"}, "v1.3.0-rc.2", "v1.3.0-rc.1", true},
		{"no tags", nil, "v0.1.0", "", false},
		{"only higher tags", []string{"v0.2.0", "v0.1.1-rc.1"}, "v0.1.0", "", false},
		{"stable with only prereleases below", []string{"v1.0.0-rc.1", "v1.0.0-rc.2"}, "v1.0.0", "", false},
		{"prerelease whose own version has only higher prereleases", []string{"v1.1.0", "v1.2.0-rc.3"}, "v1.2.0-rc.2", "v1.1.0", true},
		{"prereleases of other versions never count", []string{"v1.1.0", "v1.1.1-rc.1", "v1.1.5-rc.1"}, "v1.2.0-rc.1", "v1.1.0", true},
		{"next present is never its own previous", []string{"v0.0.12", "v0.0.13-rc.1"}, "v0.0.13-rc.1", "v0.0.12", true},
		{"tags with and without v", []string{"1.0.0", "v0.9.0"}, "v1.1.0", "1.0.0", true},
		{"non-SemVer skipped", []string{"main-abc1234", "v2.x-head-1111111", "v1.0.0"}, "v1.1.0", "v1.0.0", true},
		{"rc10 below rc11, above rc9", []string{"v1.0.0-rc9", "v1.0.0-rc10"}, "v1.0.0-rc11", "v1.0.0-rc10", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			next, ok := Parse(tt.next)
			require.True(t, ok, "next %q must be SemVer", tt.next)
			got, ok := PreviousRelease(next, tt.names)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}
