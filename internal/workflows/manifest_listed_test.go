package workflows

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rancher/orbs-automation/internal/chain"
)

func TestManifestListedIsTheFilesItsTableNames(t *testing.T) {
	c := clone(map[string]string{"templates/ci.yaml.tmpl": "name: ci\n", "templates/release.yaml.tmpl": "name: release\n"}, nil)
	in := input(t, chain.Workflow{Template: "templates/ci.yaml.tmpl", Path: ".github/workflows/ci.yaml"}, chain.Workflow{Template: "templates/release.yaml.tmpl", Path: ".github/workflows/rel.yaml"})
	in.Workflows.Manifest = true

	files, err := Render(ctx, c, newResolver(), in, v9)

	assert.NoError(t, err)
	manifest := files[len(files)-1]
	assert.Equal(t, ManifestPath, manifest.Path)
	assert.Equal(t, []string{".github/workflows/ci.yaml", ".github/workflows/rel.yaml"}, ManifestListed(manifest.Content))
}

func TestManifestListedOfNoManifestIsNothing(t *testing.T) {
	assert.Empty(t, ManifestListed([]byte("# something else\n| `a` | `b` |\n")))
}
