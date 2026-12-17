package repoconfig

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rancher/orbs-automation/internal/platform/config"
)

var ctx = config.Context{Now: time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)}

const workflows = `apiVersion: config.gero/v1alpha3
kind: WorkflowsConfig
name: r
spec:
  workflows: [{template: ci.yaml.tmpl}]
`

func repo(geroYAML string) fstest.MapFS {
	return fstest.MapFS{File: {Data: []byte(geroYAML)}}
}

// errText is every error of a Report, joined, for asserting on.
func errText(t *testing.T, rep config.Report) string {
	t.Helper()
	require.Error(t, rep.Err())
	return rep.Err().Error()
}

func TestTheMockBROConfigLoads(t *testing.T) {
	w, rep := Load(os.DirFS("../../mock-repos/backup-restore-operator"), ctx)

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

func TestAnotherKindInARepoConfigIsAnError(t *testing.T) {
	w, rep := Load(repo(workflows+`---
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
	w, rep := Load(repo(workflows+"---\n"+strings.Replace(workflows, "name: r", "name: s", 1)), ctx)

	assert.Nil(t, w)
	assert.Contains(t, errText(t, rep), "one WorkflowsConfig")
}

func TestARepoConfigWithNoWorkflowsConfigIsAnError(t *testing.T) {
	w, rep := Load(repo("# nothing yet\n"), ctx)

	assert.Nil(t, w)
	assert.Contains(t, errText(t, rep), "no WorkflowsConfig")
}

func TestARepoWithNoConfigIsAnError(t *testing.T) {
	w, rep := Load(fstest.MapFS{}, ctx)

	assert.Nil(t, w)
	assert.Contains(t, errText(t, rep), File)
}

func TestTwoWorkflowsWritingOnePathForOverlappingLinesIsAnError(t *testing.T) {
	w, rep := Load(repo(`apiVersion: config.gero/v1alpha3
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
