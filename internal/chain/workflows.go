package chain

import (
	"github.com/rancher/orbs-automation/internal/apis/lines"
	"github.com/rancher/orbs-automation/internal/apis/v1alpha3"
)

// Workflows is a repo's own config as the domain reads it: which of the repo's
// workflow templates are rendered onto which of its lines (docs/design/WORKFLOWS.md).
type Workflows struct {
	Name        string     // the name of the WorkflowsConfig
	GeroVersion string     // the gero it was written for; metadata, pinning nothing
	Entries     []Workflow // in the order written
}

// Workflow is one template, the file it writes on a branch, and the lines it
// goes to.
type Workflow struct {
	Template string      // the template's path on the branch that holds gero.yaml
	Path     string      // the file written on the target branch
	Lines    lines.Range // the zero Range is every line
}

// WorkflowsOf is the domain's view of a WorkflowsConfig, defaulted and valid.
func WorkflowsOf(_ *v1alpha3.WorkflowsConfig) Workflows { return Workflows{} }

// For is the workflows that go to a line, in the order written.
func (w Workflows) For(_ string) []Workflow { return nil }
