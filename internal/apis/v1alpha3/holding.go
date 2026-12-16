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
}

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
