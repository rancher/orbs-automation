// Package semver classifies release tags the way the check-semver script
// does. It performs no I/O and never reads the environment.
package semver

import (
	"regexp"
	"strings"
)

// prereleaseRe is the script's exact prerelease check. It is deliberately not
// the SemVer grammar: "1.2.3-" and "01.2.3-rc" match.
var prereleaseRe = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+-`)

// Info is the result of classifying a tag.
type Info struct {
	Input         string
	Version       string // Input with one leading "v" stripped
	IsSemver      bool   // Parse(Input) succeeded
	HasPrerelease bool
	HasBuildMeta  bool

	// Always zero: the SemVer grammar is read by Parse, not by Classify
	// (docs/specs/CHECK_SEMVER.md).
	Major, Minor, Patch uint64
	Prerelease          string
	BuildMeta           string
}

// Classify reports whether tag is SemVer, by Parse, and carries a prerelease or
// build metadata, by the script's own checks, so they can disagree. Any
// text is accepted: non-SemVer input is a result, not a failure.
func Classify(tag string) Info {
	version := strings.TrimPrefix(tag, "v")
	// Parse strips the "v" itself, so it takes tag: version would lose two.
	_, isSemver := Parse(tag)
	return Info{
		Input:         tag,
		Version:       version,
		IsSemver:      isSemver,
		HasPrerelease: prereleaseRe.MatchString(version),
		HasBuildMeta:  strings.Contains(version, "+"),
	}
}
