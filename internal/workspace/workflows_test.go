package workspace

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRepoWorkflowsReadsAValidConfig(t *testing.T) {
	w, err := (&Workspace{}).RepoWorkflows(fstest.MapFS{"gero.yaml": {Data: []byte(
		"apiVersion: config.gero/v1alpha3\nkind: WorkflowsConfig\nname: r\nspec:\n  workflows: [{template: t/ci.yaml.tmpl}]\n")}})

	require.NoError(t, err)
	require.Len(t, w.Entries, 1)
	assert.Equal(t, ".github/workflows/ci.yaml", w.Entries[0].Path)
}

func TestRepoWorkflowsRefusesAConfigThatFailsARule(t *testing.T) {
	_, err := (&Workspace{}).RepoWorkflows(fstest.MapFS{"gero.yaml": {Data: []byte(
		"apiVersion: graph.gero/v1alpha3\nkind: Teams\nname: t\nspec: {}\n")}})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "gero.yaml")
	assert.Contains(t, err.Error(), "only WorkflowsConfig")
}

func TestRepoWorkflowsOfARepoWithNoConfigIsAnError(t *testing.T) {
	_, err := (&Workspace{}).RepoWorkflows(fstest.MapFS{})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "gero.yaml")
}
