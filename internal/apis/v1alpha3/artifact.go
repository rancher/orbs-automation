package v1alpha3

import (
	"strings"

	"github.com/rancher/orbs-automation/internal/apis/lines"
)

// Artifact is one thing each release of a stream produces.
type Artifact struct {
	TypeMeta   `yaml:",inline"`
	ObjectMeta `yaml:",inline"`
	Spec       ArtifactSpec `yaml:"spec"`
}

// ArtifactSpec is the fields of an Artifact.
type ArtifactSpec struct {
	Kind string `yaml:"kind"` // image, file, helmChart or gomod
	Name string `yaml:"name"` // an image's repository path, a file name template, a chart's name or a Go module path
	// File is the file of the release that is a helmChart's packaged chart, a name
	// template; <% name %>-<% version %>.tgz when it is not written.
	File       string      `yaml:"file"`
	Lines      lines.Range `yaml:"lines"`
	Registries []string    `yaml:"registries"`
	// Pins qualifies refs.pins, the Artifacts a release of this one pins.
	Pins ArtifactPins `yaml:"pins"`
	// Parts are partners of the Artifact's kind that ship together as one release
	// artifact, such as a chart and its CRD chart, in place of a name of its own.
	Parts []ArtifactPart `yaml:"parts"`
}

// ArtifactPart is one thing of a partnered Artifact: the fields of its kind.
type ArtifactPart struct {
	Name       string   `yaml:"name"`
	File       string   `yaml:"file"`
	Registries []string `yaml:"registries"`
}

// SplitArtifactRef splits a ref to an Artifact into the Artifact's name and the
// part it names, as artifact/part; part is empty for a ref to the whole.
func SplitArtifactRef(ref string) (artifact, part string) {
	artifact, part, _ = strings.Cut(ref, "/")
	return artifact, part
}

// DefaultPinFile is the file of a release that a pin reads when none is named.
const DefaultPinFile = "go.mod"

// ArtifactPins is what a pin reads: the file of the pinning release that says which
// version of each pinned Artifact goes with it. The key read in it is the pinned
// Artifact's own name, its module path.
type ArtifactPins struct {
	File string `yaml:"file"`
}
