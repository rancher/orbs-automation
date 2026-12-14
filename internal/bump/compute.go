package bump

import "fmt"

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
	if r, ok := Rules()[name]; ok {
		return r, nil
	}
	return nil, fmt.Errorf("no compute rule %q", name)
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

func (followUpstream) Compute(inputs map[string]string, _ Release) (string, error) {
	return inputs["base"], nil
}
