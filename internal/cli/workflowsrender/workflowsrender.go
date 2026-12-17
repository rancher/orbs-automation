// Package workflowsrender holds the logic of gero workflows render: it renders a
// repo's workflow templates for one of its branches into a directory, with no pull
// request, for working on the templates (docs/design/WORKFLOWS.md). It reads the
// repo's clone: gero.yaml and the templates from the upstream's automation-core
// branch, else its default branch, and the target branch from the upstream. It is
// framework-free: cmd/ owns the cobra wiring.
package workflowsrender

import (
	"context"
	"io"
	"io/fs"

	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/gero/clicfg"
	"github.com/rancher/orbs-automation/internal/platform/git"
	"github.com/rancher/orbs-automation/internal/workflows"
)

// ConfigBranch is the branch that holds a repo's gero.yaml and templates, when
// the repo has one; else its default branch does.
const ConfigBranch = "automation-core"

// Workspace is what the command needs from the invocation's workspace. It is
// defined here, where it is consumed, so tests can use a fake.
type Workspace interface {
	Chain() (*chain.Graph, error)
	Project(key string) (*chain.Project, error)
	RepoWorkflows(fsys fs.FS) (chain.Workflows, error)
	UpstreamRefs(ctx context.Context, slug string) (git.Refs, error)
	UpstreamFor(slug string) string
}

// Options is what the user asked to render.
type Options struct {
	Project string // by config name or slug; "" for the repository of the working directory
	Branch  string // the target branch, or
	Line    string // the line whose branch is the target
	Out     string // the directory the files are written under, each at its path
}

// Result is what was rendered.
type Result struct {
	Project      string   `json:"project"`
	Line         string   `json:"line"`
	Branch       string   `json:"branch"`
	ConfigBranch string   `json:"configBranch"` // the branch gero.yaml and the templates were read from
	ConfigCommit string   `json:"configCommit"` // its commit, which is automationCore
	Out          string   `json:"out"`
	Files        []string `json:"files"` // the paths written, under Out
}

// Run renders and writes the files, and reports what it wrote to w, as text or
// as one document in json.
func Run(_ context.Context, _ io.Writer, _ clicfg.Settings, _ string, _ Options) error {
	return nil
}

// report writes what was rendered, as text or as one document in json.
func report(_ io.Writer, _ string, _ Result) error { return nil }

// render renders the target's workflows from the clone in dir and writes them
// under opts.Out.
func render(_ context.Context, _ Workspace, _ string, _ workflows.GoReleases, _ Options) (Result, error) {
	return Result{}, nil
}
