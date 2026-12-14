package bump

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/rancher/orbs-automation/internal/platform/semver"
)

// Rule is a named rule of a compute step: it works out a value for an ownVersion
// holding from values of the Edit's context and the release being shipped.
type Rule interface {
	Name() string
	// Inputs are the names of the values the rule takes, each given by the step.
	Inputs() []string
	// Compute works out the value from the step's inputs, rendered, and the release.
	Compute(inputs map[string]string, release Release) (string, error)
}

// Rules returns every compute rule gero has, by name. The list is explicit on
// purpose, as Builtin is for strategies.
func Rules() map[string]Rule {
	return map[string]Rule{followUpstream{}.Name(): followUpstream{}}
}

// RuleNamed returns the compute rule of the name, or an error naming the ones
// there are.
func RuleNamed(name string) (Rule, error) {
	rules := Rules()
	if r, ok := rules[name]; ok {
		return r, nil
	}
	names := slices.Sorted(maps.Keys(rules))
	return nil, fmt.Errorf("no compute rule %q: there are %s", name, strings.Join(names, ", "))
}

// followUpstream works out a version the holder keeps beside an upstream's, such
// as a chart's base version beside the project's: kept when the upstream's version
// less its prerelease is unchanged, else the part that matches the part of the
// upstream that moved goes up by one and the parts after it go to 0.
type followUpstream struct{}

func (followUpstream) Name() string { return "followUpstream" }

// Inputs: base is the holder's version now, from the upstream's version the
// branch holds now.
func (followUpstream) Inputs() []string { return []string{"base", "from"} }

func (followUpstream) Compute(inputs map[string]string, release Release) (string, error) {
	base, ok := semver.Parse(inputs["base"])
	if !ok || base.IsPrerelease() || base.Build != "" || strings.HasPrefix(inputs["base"], "v") {
		return "", fmt.Errorf("base %q is not a version of three numbers, such as 110.0.4", inputs["base"])
	}
	from, ok := semver.Parse(inputs["from"])
	if !ok {
		return "", fmt.Errorf("from %q is not a version of the upstream", inputs["from"])
	}
	to, ok := semver.Parse(release.Version)
	if !ok {
		return "", fmt.Errorf("the release %q is not a version of the upstream", release.Version)
	}
	switch {
	case to.Major == from.Major && to.Minor == from.Minor && to.Patch == from.Patch:
		// the same version less its prerelease: an RC to an RC, or an RC to its stable
	case to.Major != from.Major:
		base = semver.Version{Major: base.Major + 1}
	case to.Minor != from.Minor:
		base = semver.Version{Major: base.Major, Minor: base.Minor + 1}
	default:
		base.Patch++
	}
	return fmt.Sprintf("%d.%d.%d", base.Major, base.Minor, base.Patch), nil
}
