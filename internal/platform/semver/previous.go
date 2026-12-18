package semver

// Highest returns the highest of names by SemVer precedence (Compare), skipping
// names that are not SemVer, and false when none is. It picks among the tags of
// one commit, where a stable and the RC it was cut from can sit together.
func Highest(_ []string) (string, bool) {
	return "", false
}

// PreviousRelease returns the release next follows among names, the tags of a
// repository, and false when there is none. For a stable next it is the highest
// stable below it. For a prerelease it is the highest below it of the stables
// and the prereleases of next's own MAJOR.MINOR.PATCH, so a first RC follows
// the previous stable and a later one the prerelease before it. Names that are
// not SemVer are skipped, and next itself is never its own previous release.
func PreviousRelease(_ Version, _ []string) (string, bool) {
	return "", false
}
