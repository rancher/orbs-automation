package bump

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/rancher/orbs-automation/internal/apis/v1alpha3"
	"github.com/rancher/orbs-automation/internal/platform/semver"
)

// ChartBase works out the base of the chart version a landing makes,
// MAJOR.MINOR.PATCH: its major is the floor, and its minor and patch are the
// pattern's, from the base the branch holds now, the upstream it holds now, and the
// version of the release that lands.
func ChartBase(pattern string, floor int, heldBase, heldUpstream, version string) (string, error) {
	if floor <= 0 {
		return "", fmt.Errorf("no floor: the chart's Rancher range gives no line charts has a floor for")
	}
	to, ok := semver.Parse(version)
	if !ok {
		return "", fmt.Errorf("the release %q is not a version of the upstream", version)
	}
	switch pattern {
	case v1alpha3.PatternUpstreamPatch:
		return fmt.Sprintf("%d.0.%d", floor, to.Patch), nil
	case v1alpha3.PatternFollowUpstream:
		return followUpstreamBase(floor, heldBase, heldUpstream, to)
	}
	return "", fmt.Errorf("no pattern %q: there are %s and %s", pattern, v1alpha3.PatternFollowUpstream, v1alpha3.PatternUpstreamPatch)
}

// followUpstreamBase is BRO's pattern: the base is kept when the upstream's version
// less its prerelease is unchanged, else the part that matches the part of the
// upstream that moved goes up by one and the parts after it go to 0. Under a new
// floor, or with nothing held yet, it starts over at the floor.
func followUpstreamBase(floor int, heldBase, heldUpstream string, to semver.Version) (string, error) {
	if heldBase == "" {
		return fmt.Sprintf("%d.0.0", floor), nil
	}
	base, ok := semver.Parse(heldBase)
	if !ok || base.IsPrerelease() || base.Build != "" || strings.HasPrefix(heldBase, "v") {
		return "", fmt.Errorf("the base held %q is not a version of three numbers, such as 110.0.4", heldBase)
	}
	if base.Major != uint64(floor) {
		return fmt.Sprintf("%d.0.0", floor), nil
	}
	from, ok := semver.Parse(heldUpstream)
	if !ok {
		return "", fmt.Errorf("the upstream held %q is not a version", heldUpstream)
	}
	switch {
	case to.Major == from.Major && to.Minor == from.Minor && to.Patch == from.Patch:
		// the same version less its prerelease: an RC to an RC, or an RC to its stable
	case to.Major != from.Major:
		return "", fmt.Errorf("the upstream's major moved from %d to %d and the floor stayed %d: the pattern has no rule for it", from.Major, to.Major, floor)
	case to.Minor != from.Minor:
		base = semver.Version{Major: base.Major, Minor: base.Minor + 1}
	default:
		base.Patch++
	}
	return fmt.Sprintf("%d.%d.%d", base.Major, base.Minor, base.Patch), nil
}

// rangeMinimum is the lower bound of a Rancher range: >= and a version.
var rangeMinimum = regexp.MustCompile(`>=\s*v?([0-9]+)\.([0-9]+)`)

// FloorLine is the Rancher line a chart's range starts at: the minimum of its
// catalog.cattle.io/rancher-version annotation, such as v2.15 for
// ">= 2.15.0-0 < 2.17.0-0".
func FloorLine(rancherVersion string) (string, error) {
	m := rangeMinimum.FindStringSubmatch(rancherVersion)
	if m == nil {
		return "", fmt.Errorf("the Rancher range %q has no minimum (>=)", rancherVersion)
	}
	return "v" + m[1] + "." + m[2], nil
}
