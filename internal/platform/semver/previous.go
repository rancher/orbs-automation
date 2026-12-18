package semver

// Highest returns the highest of names by SemVer precedence (Compare), skipping
// names that are not SemVer, and false when none is. It picks among the tags of
// one commit, where a stable and the RC it was cut from can sit together.
func Highest(names []string) (string, bool) {
	return highest(names, func(Version) bool { return true })
}

// PreviousRelease returns the release next follows among names, the tags of a
// repository, and false when there is none. For a stable next it is the highest
// stable below it. For a prerelease it is the highest below it of the stables
// and the prereleases of next's own MAJOR.MINOR.PATCH, so a first RC follows
// the previous stable and a later one the prerelease before it. Names that are
// not SemVer are skipped, and next itself is never its own previous release.
func PreviousRelease(next Version, names []string) (string, bool) {
	return highest(names, func(v Version) bool {
		if Compare(v, next) >= 0 {
			return false
		}
		if !v.IsPrerelease() {
			return true
		}
		return next.IsPrerelease() && v.Major == next.Major && v.Minor == next.Minor && v.Patch == next.Patch
	})
}

// highest returns the highest SemVer name whose version keep accepts.
func highest(names []string, keep func(Version) bool) (string, bool) {
	var (
		best  string
		bestV Version
		found bool
	)
	for _, name := range names {
		v, ok := Parse(name)
		if !ok || !keep(v) {
			continue
		}
		if !found || Compare(v, bestV) > 0 {
			best, bestV, found = name, v, true
		}
	}
	return best, found
}
