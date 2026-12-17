package chain

import (
	"github.com/rancher/orbs-automation/internal/apis/lines"
	"github.com/rancher/orbs-automation/internal/apis/v1alpha3"
)

// Workflows is a repo's own config as the domain reads it: which of the repo's
// workflow templates are rendered onto which of its lines (docs/design/WORKFLOWS.md).
type Workflows struct {
	Name    string     // the name of the WorkflowsConfig
	Entries []Workflow // in the order written
	// Manifest says a GERO.md is rendered beside the workflows, as it is unless
	// the config turns it off.
	Manifest bool
}

// Workflow is one template, the file it writes on a branch, and the lines it
// goes to.
type Workflow struct {
	Template string      // the template's path on the branch that holds gero.yaml
	Path     string      // the file written on the target branch
	Lines    lines.Range // the zero Range is every line
}

// WorkflowsOf is the domain's view of a WorkflowsConfig, defaulted and valid.
func WorkflowsOf(doc *v1alpha3.WorkflowsConfig) Workflows {
	w := Workflows{Name: doc.Name, Manifest: doc.Spec.Manifest == nil || *doc.Spec.Manifest}
	for _, e := range doc.Spec.Workflows {
		w.Entries = append(w.Entries, Workflow{Template: e.Template, Path: e.Path, Lines: e.Lines})
	}
	return w
}

// For is the workflows that go to a line, in the order written.
func (w Workflows) For(line string) []Workflow {
	var out []Workflow
	for _, e := range w.Entries {
		if e.Lines.Contains(line) {
			out = append(out, e)
		}
	}
	return out
}
