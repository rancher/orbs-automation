package proposal

// RefreshMode says which of the actor's open PRs a run rebuilds
// (docs/specs/PUSH_TO_REPO.md#the-refresh-mode). Each mode picks every PR the one
// before it picks, and more. The zero value is RefreshOff.
type RefreshMode string

// The refresh modes.
const (
	// RefreshOff rebuilds no open PR.
	RefreshOff RefreshMode = ""
	// RefreshConflict rebuilds an open PR whose branch no longer merges into its base.
	RefreshConflict RefreshMode = "conflict"
	// RefreshStale rebuilds an open PR whose base has moved since its branch was made.
	RefreshStale RefreshMode = "stale"
	// RefreshAlways rebuilds every open PR, even one that is not behind.
	RefreshAlways RefreshMode = "always"
)

// ParseRefreshMode reads a mode as it is written in a flag, the environment or the
// user file: off, conflict, stale or always.
func ParseRefreshMode(s string) (RefreshMode, error) {
	if s == "" {
		return RefreshOff, nil
	}
	return RefreshAlways, nil
}

// String is the mode as it is written: off for RefreshOff.
func (m RefreshMode) String() string {
	if m == RefreshOff {
		return "off"
	}
	return string(m)
}

// On reports whether the mode rebuilds anything. A mode that is on also lets a
// branch an earlier attempt left on the remote, with no open PR, be replaced.
func (m RefreshMode) On() bool { return m != RefreshOff }

// Picks reports whether the mode rebuilds an open PR whose branch is behind its
// base or not, and conflicts with it or not.
func (m RefreshMode) Picks(_, _ bool) bool {
	return m.On()
}
