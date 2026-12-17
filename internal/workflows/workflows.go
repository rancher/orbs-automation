// Package workflows renders a repo's workflow templates onto its branches
// (docs/design/WORKFLOWS.md): which branches are targets, the value of each name
// a template reads on one of them, and the files the templates make there, with
// every uses: line pinned. It reads the repo's clone and resolves what falls
// behind through the interfaces below, so it holds no network code of its own.
package workflows

import (
	"context"
	"time"

	"github.com/rancher/orbs-automation/internal/apis/lines"
	"github.com/rancher/orbs-automation/internal/chain"
)

// Clone is the repo's clone, read at a revision: a branch of its upstream, such
// as upstream/release/v9.x, or a commit.
type Clone interface {
	// ReadFile reads a file as rev holds it, an error wrapping fs.ErrNotExist
	// when rev holds none.
	ReadFile(ctx context.Context, rev, path string) ([]byte, error)
}

// Resolver resolves the values that fall behind, as they are when it is asked.
type Resolver interface {
	// K3s is the newest stable k3s release of a Kubernetes minor, such as 1.35.
	K3s(ctx context.Context, minor string) (string, error)
	// Action is the pin of an action: repo is owner/name and accepts the version
	// a template writes after its @, such as v6.
	Action(ctx context.Context, repo, accepts string) (Pin, error)
	// Gero is the newest stable release of gero.
	Gero(ctx context.Context) (string, error)
	// GoPatch is the newest patch of a Go minor, such as go1.25.3 for 1.25, for a
	// go.mod that names no patch.
	GoPatch(ctx context.Context, minor string) (string, error)
}

// Pin is what a uses: line is pinned to: a commit, and the release it is.
type Pin struct {
	Commit  string
	Version string
}

// Target is one branch the templates are rendered onto, and its line.
type Target struct {
	Line   string
	Stage  string // set for a line that has a branch for each stage
	Branch string
}

// Targets are the branches of the project's lines that are not past their end of
// life at now, in the order of its lines. line gives a Rancher line's lifecycle;
// a line it does not know is a target. A line with no branch yet is not one.
func Targets(_ *chain.Project, _ func(id string) (lines.Line, bool), _ time.Time) ([]Target, error) {
	return nil, nil
}

// Input is what a render reads besides the clone and the resolver.
type Input struct {
	Project   *chain.Project
	Line      func(id string) (lines.Line, bool) // a Rancher line's facts, its Kubernetes range above all
	Workflows chain.Workflows
	// ConfigRev is the revision that holds gero.yaml and the templates, and
	// ConfigCommit its commit, which is automationCore.
	ConfigRev, ConfigCommit string
	// BranchRev is the revision a target branch's files are read at.
	BranchRev func(branch string) string
}

// File is one rendered workflow: where it goes on the branch, the template it is
// made from, and its content.
type File struct {
	Path     string
	Template string
	Content  []byte
}

// Render renders the workflows of the target's line, in the order written: each
// template checked, filled with the target's values, its uses: lines pinned and
// the result checked to be YAML. The error names the template.
func Render(_ context.Context, _ Clone, _ Resolver, _ Input, _ Target) ([]File, error) {
	return nil, nil
}
