package workspace

import (
	"io/fs"
	"time"

	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/chainload"
	engine "github.com/rancher/orbs-automation/internal/platform/config"
)

// RepoWorkflows reads a repo's own config, its gero.yaml at the root of fsys,
// validated, so a command never renders from a config that failed a rule. The
// error names the file and the document.
func (w *Workspace) RepoWorkflows(fsys fs.FS) (chain.Workflows, error) {
	wf, rep := chainload.LoadRepo(fsys, engine.Context{Now: time.Now()})
	return wf, rep.Err()
}
