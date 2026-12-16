package v1alpha3

import "github.com/rancher/orbs-automation/internal/platform/config"

// KindStep is a composite step: steps several Edits share, written once.
const KindStep = "Step"

// CompositeStep is a document of kind Step: a sequence of steps several Edits
// share, which an Edit runs at one point with uses. Its Go name is not Step, which
// is one step of a sequence.
type CompositeStep struct {
	TypeMeta   `yaml:",inline"`
	ObjectMeta `yaml:",inline"`
	Spec       CompositeStepSpec `yaml:"spec"`
}

// CompositeStepSpec is the fields of a Step.
type CompositeStepSpec struct {
	// Inputs are the names an Edit gives the Step with uses' with, each required.
	Inputs []string `yaml:"inputs"`
	// Steps are run in order, as if written where the Step is used.
	Steps []Step `yaml:"steps"`
}

// UsesRef names a Step an Edit runs at one point, and gives its inputs.
type UsesRef struct {
	Name string           `yaml:"name"`
	With map[string]Value `yaml:"with"` // a value for each of the Step's inputs
}

// Validate checks what a Step can alone.
func (s *CompositeStep) Validate(_ config.Context, _ *config.Report) {}
