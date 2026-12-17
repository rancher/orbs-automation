package chainload

import (
	"os"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/platform/config"
)

var repoCtx = config.Context{Now: time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)}

func TestLoadRepoGivesTheDomainTheMockBROConfig(t *testing.T) {
	w, rep := LoadRepo(os.DirFS("../../mock-repos/backup-restore-operator"), repoCtx)

	require.NoError(t, rep.Err())
	assert.Equal(t, "backup-restore-operator", w.Name)
	require.Len(t, w.Entries, 4)
	assert.Equal(t, chain.Workflow{Template: "templates/ci.yaml.tmpl", Path: ".github/workflows/ci.yaml"}, w.Entries[0])
}

func TestLoadRepoOfAConfigThatFailsARuleGivesNoWorkflows(t *testing.T) {
	w, rep := LoadRepo(fstest.MapFS{"gero.yaml": {Data: []byte("apiVersion: config.gero/v1alpha3\nkind: WorkflowsConfig\nname: r\nspec: {}\n")}}, repoCtx)

	require.Error(t, rep.Err())
	assert.Contains(t, rep.Err().Error(), "spec.workflows")
	assert.Zero(t, w)
}
