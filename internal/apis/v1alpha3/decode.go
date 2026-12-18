package v1alpha3

import (
	"io"

	"github.com/rancher/orbs-automation/internal/apis/meta"
)

// AddToScheme registers the kinds of this package with a Scheme, each under its
// group.
func AddToScheme(s *meta.Scheme) {
	s.AddKind(GraphAPIVersion, KindProject, func() Object { return new(Project) })
	s.AddKind(GraphAPIVersion, KindStream, func() Object { return new(Stream) })
	s.AddKind(GraphAPIVersion, KindArtifact, func() Object { return new(Artifact) })
	s.AddKind(GraphAPIVersion, KindHolding, func() Object { return new(Holding) })
	s.AddKind(MechanicsAPIVersion, KindEdit, func() Object { return new(Edit) })
	s.AddKind(MechanicsAPIVersion, KindStep, func() Object { return new(CompositeStep) })
	s.AddKind(GraphAPIVersion, KindRancherLines, func() Object { return new(RancherLines) })
	s.AddKind(GraphAPIVersion, KindTeams, func() Object { return new(Teams) })
}

// AddRepoToScheme registers the kind of a repo's own config, WorkflowsConfig,
// which the central config does not hold.
func AddRepoToScheme(s *meta.Scheme) {
	s.AddKind(ConfigAPIVersion, KindWorkflowsConfig, func() Object { return new(WorkflowsConfig) })
}

// Decode reads every document of a YAML stream of this version into the typed
// object of its kind; see meta.Scheme.Decode. A caller that reads several
// versions builds one Scheme with each version's AddToScheme.
func Decode(r io.Reader, source string) ([]Object, error) {
	s := meta.NewScheme()
	AddToScheme(s)
	return s.Decode(r, source)
}
