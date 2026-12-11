package proposal

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseRefreshModeReadsEachModeAsItIsWritten(t *testing.T) {
	for in, want := range map[string]RefreshMode{
		"":         RefreshOff,
		"off":      RefreshOff,
		"conflict": RefreshConflict,
		"stale":    RefreshStale,
		"always":   RefreshAlways,
	} {
		got, err := ParseRefreshMode(in)
		require.NoError(t, err, in)
		assert.Equal(t, want, got, in)
	}
}

func TestParseRefreshModeRefusesAnythingElseAndNamesTheModes(t *testing.T) {
	for _, in := range []string{"true", "auto", "Conflict", "conflicts"} {
		_, err := ParseRefreshMode(in)
		require.Error(t, err, in)
		assert.Contains(t, err.Error(), in)
		assert.Contains(t, err.Error(), "off, conflict, stale or always")
	}
}

func TestRefreshModeIsWrittenAsItIsRead(t *testing.T) {
	for _, m := range []RefreshMode{RefreshOff, RefreshConflict, RefreshStale, RefreshAlways} {
		back, err := ParseRefreshMode(m.String())
		require.NoError(t, err)
		assert.Equal(t, m, back)
	}
}

// Each mode picks every PR the one before it picks, and more.
func TestRefreshModePicks(t *testing.T) {
	type pr struct{ behind, conflicts bool }
	current, behind, conflicting := pr{}, pr{behind: true}, pr{behind: true, conflicts: true}
	tests := []struct {
		mode RefreshMode
		want map[pr]bool
	}{
		{RefreshOff, map[pr]bool{current: false, behind: false, conflicting: false}},
		{RefreshConflict, map[pr]bool{current: false, behind: false, conflicting: true}},
		{RefreshStale, map[pr]bool{current: false, behind: true, conflicting: true}},
		{RefreshAlways, map[pr]bool{current: true, behind: true, conflicting: true}},
	}
	for _, tt := range tests {
		require.Len(t, tt.want, 3)
		for p, want := range tt.want {
			assert.Equal(t, want, tt.mode.Picks(p.behind, p.conflicts), "%s picks behind=%v conflicts=%v", tt.mode, p.behind, p.conflicts)
		}
	}
}
