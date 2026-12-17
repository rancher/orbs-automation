package chain

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rancher/orbs-automation/internal/apis/lines"
	"github.com/rancher/orbs-automation/internal/apis/v1alpha3"
)

func workflowsDoc() *v1alpha3.WorkflowsConfig {
	doc := &v1alpha3.WorkflowsConfig{Spec: v1alpha3.WorkflowsConfigSpec{
		Workflows: []v1alpha3.Workflow{
			{Template: "templates/ci.yaml.tmpl", Path: ".github/workflows/ci.yaml"},
			{Template: "templates/release-new.yaml.tmpl", Path: ".github/workflows/release.yaml", Lines: lines.Range{Since: "v2.13"}},
			{Template: "templates/release-old.yaml.tmpl", Path: ".github/workflows/release.yaml", Lines: lines.Range{Until: "v2.12"}},
		},
	}}
	doc.Name = "bro"
	return doc
}

func TestWorkflowsOfIsTheConfigAsWritten(t *testing.T) {
	w := WorkflowsOf(workflowsDoc())

	assert.Equal(t, "bro", w.Name)
	assert.Equal(t, []Workflow{
		{Template: "templates/ci.yaml.tmpl", Path: ".github/workflows/ci.yaml"},
		{Template: "templates/release-new.yaml.tmpl", Path: ".github/workflows/release.yaml", Lines: lines.Range{Since: "v2.13"}},
		{Template: "templates/release-old.yaml.tmpl", Path: ".github/workflows/release.yaml", Lines: lines.Range{Until: "v2.12"}},
	}, w.Entries)
}

func TestWorkflowsOfRendersTheManifestUnlessTheConfigTurnsItOff(t *testing.T) {
	assert.True(t, WorkflowsOf(workflowsDoc()).Manifest, "left out")

	for _, on := range []bool{true, false} {
		doc := workflowsDoc()
		doc.Spec.Manifest = &on
		assert.Equal(t, on, WorkflowsOf(doc).Manifest)
	}
}

func TestWorkflowsForALineAreThoseWhoseLinesHoldIt(t *testing.T) {
	w := WorkflowsOf(workflowsDoc())
	templates := func(line string) []string {
		var out []string
		for _, e := range w.For(line) {
			out = append(out, e.Template)
		}
		return out
	}

	assert.Equal(t, []string{"templates/ci.yaml.tmpl", "templates/release-new.yaml.tmpl"}, templates("v2.13"))
	assert.Equal(t, []string{"templates/ci.yaml.tmpl", "templates/release-old.yaml.tmpl"}, templates("2.12"))
}
