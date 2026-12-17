package v1alpha3

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rancher/orbs-automation/internal/apis/meta"
	"github.com/rancher/orbs-automation/internal/platform/config"
)

func loadWorkflows(t *testing.T, spec string) (*WorkflowsConfig, config.Report) {
	t.Helper()
	s := meta.NewScheme()
	AddRepoToScheme(s)
	objs, rep := s.DecodeReport(strings.NewReader("apiVersion: config.gero/v1alpha3\nkind: WorkflowsConfig\nname: r\nspec:\n"+spec), "gero.yaml", rulesCtx)
	if len(objs) == 0 {
		return nil, rep
	}
	require.Len(t, objs, 1)
	return objs[0].(*WorkflowsConfig), rep
}

func TestAWorkflowWritesUnderGitHubWorkflowsByDefault(t *testing.T) {
	w, rep := loadWorkflows(t, `  workflows:
    - {template: templates/ci.yaml.tmpl}
    - {template: templates/fossa.yml}
    - {template: templates/release.tmpl, path: .github/workflows/release.yaml}
`)

	require.NoError(t, rep.Err())
	require.NotNil(t, w)
	require.Len(t, w.Spec.Workflows, 3)
	assert.Equal(t, ".github/workflows/ci.yaml", w.Spec.Workflows[0].Path)
	assert.Equal(t, ".github/workflows/fossa.yml", w.Spec.Workflows[1].Path)
	assert.Equal(t, ".github/workflows/release.yaml", w.Spec.Workflows[2].Path)
}

func TestTwoWorkflowsMayWriteOnePathForLinesTheyDoNotShare(t *testing.T) {
	_, rep := loadWorkflows(t, `  workflows:
    - {template: old/ci.yaml.tmpl, lines: {until: v2.12}}
    - {template: new/ci.yaml.tmpl, lines: {since: v2.13}}
`)

	assert.NoError(t, rep.Err())
}

func TestWorkflowsConfigRules(t *testing.T) {
	tests := []struct {
		name, spec, path, want string
	}{
		{"no workflow", "  workflows: []\n", "spec.workflows", "at least one"},
		{"no template", "  workflows: [{path: .github/workflows/ci.yaml}]\n", "spec.workflows[0].template", "required"},
		{"a template outside the repo", "  workflows: [{template: ../ci.yaml.tmpl}]\n", "spec.workflows[0].template", "inside the repo"},
		{"a template written absolute", "  workflows: [{template: /ci.yaml.tmpl}]\n", "spec.workflows[0].template", "inside the repo"},
		{"a path outside the repo", "  workflows: [{template: ci.yaml.tmpl, path: ../ci.yaml}]\n", "spec.workflows[0].path", "inside the repo"},
		{"an end that is not a line", "  workflows: [{template: ci.yaml.tmpl, lines: {since: next}}]\n", "spec.workflows[0].lines.since", "not a Rancher line"},
		{"lines out of order", "  workflows: [{template: ci.yaml.tmpl, lines: {since: v2.13, until: v2.12}}]\n", "spec.workflows[0].lines", "after until"},
		{
			"two workflows writing one path for every line",
			"  workflows:\n    - {template: a/ci.yaml.tmpl}\n    - {template: b/ci.yaml.tmpl}\n",
			"spec.workflows[1].path", "spec.workflows[0]",
		},
		{
			"two workflows writing one path for a line they share",
			"  workflows:\n    - {template: a.tmpl, path: .github/workflows/ci.yaml, lines: {until: v2.13}}\n    - {template: b.tmpl, path: .github/workflows/ci.yaml, lines: {since: v2.13}}\n",
			"spec.workflows[1].path", ".github/workflows/ci.yaml",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, rep := loadWorkflows(t, tt.spec)

			assert.True(t, hasError(rep, tt.path, tt.want), "want an error at %s containing %q, got %v", tt.path, tt.want, rep.Findings)
		})
	}
}

// A WorkflowsConfig names no gero version: the templates are the repo's, and the
// gero a workflow installs is resolved when rendering, so there is nothing to pin.
func TestAWorkflowsConfigNamesNoGeroVersion(t *testing.T) {
	_, rep := loadWorkflows(t, "  gero: {version: v0.3.0}\n  workflows: [{template: ci.yaml.tmpl}]\n")

	require.Error(t, rep.Err())
	assert.Contains(t, rep.Err().Error(), "field gero not found")
}

func TestTheCentralConfigRefusesAWorkflowsConfig(t *testing.T) {
	_, err := Decode(strings.NewReader("apiVersion: config.gero/v1alpha3\nkind: WorkflowsConfig\nname: r\nspec:\n  workflows: [{template: ci.yaml.tmpl}]\n"), "a.yaml")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "config.gero/v1alpha3")
}
