package v1alpha3

import "github.com/rancher/orbs-automation/internal/apis/lines"

// Holding is a named rule for where a piece of information lives in a repo, and
// what it holds of a producer.
type Holding struct {
	TypeMeta   `yaml:",inline"`
	ObjectMeta `yaml:",inline"`
	Spec       HoldingSpec `yaml:"spec"`
}

// HoldingSpec is the fields of a Holding.
type HoldingSpec struct {
	At    Locations `yaml:"at"`
	Holds Holds     `yaml:"holds"`
	// Landing is what varies for a landing that makes a new version in the
	// receiving repo, such as a chart in charts.
	Landing *Landing `yaml:"landing"`
}

// Landing is what varies for one landing: how its team forms the version it makes,
// and the receiving repo's package of the chart.
type Landing struct {
	Pattern string `yaml:"pattern"` // followUpstream or upstreamPatch
	// Package is the receiving repo's package of the chart, where it is filed and
	// what its tooling is given (rancher-monitoring/prometheus-federator); the
	// chart's name when not written.
	Package string `yaml:"package"`
}

// The patterns of a landing: how a chart's team forms its minor and patch.
const (
	PatternFollowUpstream = "followUpstream"
	PatternUpstreamPatch  = "upstreamPatch"
)

// Locations is where a piece of a producer is held: one location, or a list for a
// piece held in several places. A mapping reads as one location.
type Locations []At

// At is one place to look.
type At struct {
	File   string      `yaml:"file"`   // a template
	Key    string      `yaml:"key"`    // a template, then a path in the format's own style
	Format string      `yaml:"format"` // yaml, dockerfile or gomod
	Lines  lines.Range `yaml:"lines"`  // the lines the file exists for
	// Part is the part held here, for a Holding of a whole Artifact with parts.
	Part string `yaml:"part"`
}

// Holds is what the place holds of a producer.
type Holds struct {
	Kind   string      `yaml:"kind"` // release, commit, branch, series or ownVersion
	Form   string      `yaml:"form"` // a template: how the text is written
	Lines  lines.Range `yaml:"lines"`
	Stage  string      `yaml:"stage"`
	Stages []string    `yaml:"stages"`
	Accept string      `yaml:"accept"` // stable or all
}
