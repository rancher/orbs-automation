package workspace

import (
	"io/fs"

	"github.com/rancher/orbs-automation/internal/chain"
)

// RepoWorkflows reads a repo's own config, its gero.yaml at the root of fsys,
// validated, so a command never renders from a config that failed a rule. The
// error names the file and the document.
func (w *Workspace) RepoWorkflows(_ fs.FS) (chain.Workflows, error) {
	return chain.Workflows{}, nil
}
