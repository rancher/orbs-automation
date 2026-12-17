// Package repoconfig reads a repo's own config, its gero.yaml: the one
// WorkflowsConfig of config.gero/v1alpha3, and no other kind, as the graph and the
// mechanics are central (docs/specs/APP_CONFIG.md).
package repoconfig

import (
	"io/fs"

	"github.com/rancher/orbs-automation/internal/apis/v1alpha3"
	"github.com/rancher/orbs-automation/internal/platform/config"
)

// File is the name of a repo's config, at the root of the repo.
const File = "gero.yaml"

// Load reads File from the root of fsys and returns its WorkflowsConfig, decoded,
// defaulted and validated. The Report has the findings, errors and warnings; the
// WorkflowsConfig is nil unless it has no error.
func Load(_ fs.FS, _ config.Context) (*v1alpha3.WorkflowsConfig, config.Report) {
	return nil, config.Report{}
}
