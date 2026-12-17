package appconfig

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rancher/orbs-automation/internal/platform/config"
)

const repoWorkflows = `apiVersion: config.gero/v1alpha3
kind: WorkflowsConfig
name: r
spec:
  workflows: [{template: ci.yaml.tmpl}]
`

func repo(geroYAML string) fstest.MapFS {
	return fstest.MapFS{RepoFile: {Data: []byte(geroYAML)}}
}

// errText is every error of a Report, joined, for asserting on.
func errText(t *testing.T, rep config.Report) string {
	t.Helper()
	require.Error(t, rep.Err())
	return rep.Err().Error()
}

func TestTheMockBROConfigLoads(t *testing.T) {
	w, rep := LoadRepo(os.DirFS("../../mock-repos/backup-restore-operator"), ctx)

	require.NoError(t, rep.Err())
	require.NotNil(t, w)
	assert.Equal(t, "backup-restore-operator", w.Name)
	var paths []string
	for _, wf := range w.Spec.Workflows {
		paths = append(paths, wf.Path)
	}
	assert.Equal(t, []string{
		".github/workflows/ci.yaml",
		".github/workflows/release.yaml",
		".github/workflows/head-builds.yaml",
		".github/workflows/fossa.yml",
	}, paths)
}

func TestARepoConfigMayTurnOffTheManifest(t *testing.T) {
	w, rep := LoadRepo(repo(repoWorkflows+"  manifest: false\n"), ctx)

	require.NoError(t, rep.Err())
	require.NotNil(t, w.Spec.Manifest)
	assert.False(t, *w.Spec.Manifest)
}

func TestAnotherKindInARepoConfigIsAnError(t *testing.T) {
	w, rep := LoadRepo(repo(repoWorkflows+`---
apiVersion: graph.gero/v1alpha3
kind: Project
name: p
spec:
  repo: {name: rancher/p}
`), ctx)

	assert.Nil(t, w)
	text := errText(t, rep)
	assert.Contains(t, text, "Project")
	assert.Contains(t, text, "only WorkflowsConfig")
}

func TestARepoConfigHoldsOneWorkflowsConfig(t *testing.T) {
	w, rep := LoadRepo(repo(repoWorkflows+"---\n"+strings.Replace(repoWorkflows, "name: r", "name: s", 1)), ctx)

	assert.Nil(t, w)
	assert.Contains(t, errText(t, rep), "one WorkflowsConfig")
}

func TestARepoConfigWithNoWorkflowsConfigIsAnError(t *testing.T) {
	w, rep := LoadRepo(repo("# nothing yet\n"), ctx)

	assert.Nil(t, w)
	assert.Contains(t, errText(t, rep), "no WorkflowsConfig")
}

func TestARepoWithNoConfigIsAnError(t *testing.T) {
	w, rep := LoadRepo(fstest.MapFS{}, ctx)

	assert.Nil(t, w)
	assert.Contains(t, errText(t, rep), RepoFile)
}

func TestTwoWorkflowsWritingOnePathForOverlappingLinesIsAnError(t *testing.T) {
	w, rep := LoadRepo(repo(`apiVersion: config.gero/v1alpha3
kind: WorkflowsConfig
name: r
spec:
  workflows:
    - {template: a/ci.yaml.tmpl, lines: {until: v2.13}}
    - {template: b/ci.yaml.tmpl, lines: {since: v2.12}}
`), ctx)

	assert.Nil(t, w)
	assert.Contains(t, errText(t, rep), ".github/workflows/ci.yaml")
}
