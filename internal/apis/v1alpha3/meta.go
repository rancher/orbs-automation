package v1alpha3

import "github.com/rancher/orbs-automation/internal/apis/meta"

// The groups of the documents in this package, each versioned on its own
// (docs/design/GRAPH_AND_MECHANICS.md): the graph's kinds, and the mechanics'
// Edit, and a repo's own config. They share one package until one group moves to
// a version of its own.
const (
	GraphAPIVersion     = "graph.gero/v1alpha3"
	MechanicsAPIVersion = "mechanics.gero/v1alpha3"
	ConfigAPIVersion    = "config.gero/v1alpha3"
)

// APIVersionOf is the apiVersion of a kind: the mechanics' group for an Edit and
// a Step, the config's for a WorkflowsConfig, else the graph's.
func APIVersionOf(kind string) string {
	switch kind {
	case KindEdit, KindStep:
		return MechanicsAPIVersion
	case KindWorkflowsConfig:
		return ConfigAPIVersion
	}
	return GraphAPIVersion
}

// Document kinds.
const (
	KindProject  = "Project"
	KindStream   = "Stream"
	KindArtifact = "Artifact"
	KindHolding  = "Holding"
	KindEdit     = "Edit"
)

// The envelope is shared by every version (internal/apis/meta); these are its
// names here, so the kinds of this version read the same as the rest.
type (
	TypeMeta   = meta.TypeMeta
	ObjectMeta = meta.ObjectMeta
	Refs       = meta.Refs
	Object     = meta.Object

	Acknowledgement = meta.Acknowledgement
)
