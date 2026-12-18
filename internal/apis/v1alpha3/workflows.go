package v1alpha3

import "github.com/rancher/orbs-automation/internal/apis/lines"

// KindWorkflowsConfig is the kind of the one document a repo's gero.yaml holds:
// which of the repo's workflow templates are rendered onto which of its lines
// (docs/design/WORKFLOWS.md).
const KindWorkflowsConfig = "WorkflowsConfig"

// WorkflowsConfig names the workflow templates of a repo and the lines each is
// rendered onto. It holds no value a branch differs by: those are resolved when
// rendering.
type WorkflowsConfig struct {
	TypeMeta   `yaml:",inline"`
	ObjectMeta `yaml:",inline"`
	Spec       WorkflowsConfigSpec `yaml:"spec"`
}

// WorkflowsConfigSpec is the fields of WorkflowsConfig.
type WorkflowsConfigSpec struct {
	Workflows []Workflow `yaml:"workflows"`
	// Manifest is false to render no GERO.md beside the workflows; it is
	// rendered when left out.
	Manifest *bool `yaml:"manifest"`
}

// Workflow is one template and where it is rendered: the file it writes on each
// target branch, and the lines it goes to.
type Workflow struct {
	Template string      `yaml:"template" jsonschema:"required"` // the template, relative to the gero.yaml
	Path     string      `yaml:"path"`                           // the file written on the branch; by default .github/workflows/ and the template's name less .tmpl
	Lines    lines.Range `yaml:"lines"`                          // the lines it goes to; every target line when left out
}
