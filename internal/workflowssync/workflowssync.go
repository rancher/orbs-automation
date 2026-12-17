// Package workflowssync keeps a repo's rendered workflows current: for each
// target branch, it renders the workflows as gero workflows render does,
// compares them with what the upstream's branch holds, and proposes the
// rendered files where they differ, in one pull request for each branch. It is a
// source of proposals for internal/proposal, which carries each out, as
// internal/reposync is (docs/design/WORKFLOWS.md).
package workflowssync

import (
	"context"
	"errors"

	"github.com/rancher/orbs-automation/internal/proposal"
	"github.com/rancher/orbs-automation/internal/workflows"
	"github.com/rancher/orbs-automation/internal/workflowsclone"
)

// ErrNotOwned is returned for a Project the active team does not own and that
// is not shared: gero renders it, and never opens a pull request to it.
var ErrNotOwned = errors.New("not owned")

// Source is the marker's source of a sync's pull request.
const Source = "workflows"

// Status is where a check leaves a branch.
type Status string

// The states.
const (
	StatusReady    Status = "ready"
	StatusUpToDate Status = "already up to date"
	// StatusFailed is a branch that could not be rendered or read. It is
	// reported and the other branches go on.
	StatusFailed Status = "failed"
)

// Workspace is what a sync needs: what opening the clone reads, and the
// engineer's clone and where to push.
type Workspace interface {
	workflowsclone.Workspace
	proposal.Site
}

// Input is what the user asked to sync.
type Input struct {
	Project string // by config name or slug; "" for the repository of the working directory
	Target  string // one target, a line or its branch; "" for every target
	// ConfigRef is a revision of the clone to read gero.yaml and the templates
	// from instead of the upstream's branch; "" for the upstream's.
	ConfigRef string
	Gero      string // the version of this gero, as it was built
	Team      string // the active team
	// BranchPrefix is the user's branchPrefix setting, which replaces the project's.
	BranchPrefix string
	// DefaultBranchPrefix is used when neither BranchPrefix nor the project says one.
	DefaultBranchPrefix string
	DryRun              bool   // compute and report, and create no branch or PR
	NoPush              bool   // stop after the commit, leaving the branch in the clone
	PushTo              string // fork or upstream, or empty to let the settings decide
	CI                  bool   // the actor is the bot
	// Refresh says which already open PRs of the actor's are rebuilt.
	Refresh proposal.RefreshMode
}

// Plan is what a sync would do, and what a run did.
type Plan struct {
	Project      string `json:"project"` // owner/name
	ConfigBranch string `json:"configBranch"`
	ConfigCommit string `json:"configCommit"`
	ConfigRef    string `json:"configRef,omitempty"`
	// AutomationCore is what the files call the repo's own actions at: the
	// config commit, or the upstream branch's name when it lacks the commit.
	AutomationCore string               `json:"automationCore"`
	Clone          string               `json:"clone,omitempty"`
	Remote         string               `json:"remote,omitempty"`
	Push           *proposal.PushTarget `json:"push,omitempty"`
	Actor          *proposal.Actor      `json:"actor,omitempty"`
	Branches       []Branch             `json:"branches,omitempty"`
}

// Branch is one target branch: what rendering it changes, and the pull
// request that writes it.
type Branch struct {
	Branch string `json:"branch"`
	Line   string `json:"line"`
	Head   string `json:"head,omitempty"` // the commit of the upstream's branch that was rendered against
	Status Status `json:"status"`
	Error  string `json:"error,omitempty"`
	// Files are the rendered files that the branch lacks or holds otherwise.
	Files []File `json:"files,omitempty"`
	// Unrendered are the files the branch's manifest lists and no entry
	// renders any more: left in place, and named in the pull request.
	Unrendered []string               `json:"unrendered,omitempty"`
	Preview    *proposal.Preview      `json:"preview,omitempty"`
	Result     *proposal.TargetResult `json:"result,omitempty"`

	rendered    []workflows.File
	fingerprint string
}

// File is a rendered file and how it changes the branch.
type File struct {
	Path   string `json:"path"`
	Change string `json:"change"` // added or changed
}

// The changes of a File.
const (
	Added   = "added"
	Changed = "changed"
)

// Run renders each target branch, or the one asked for, and, with ex, makes
// the commit of each branch whose files differ and, unless --no-push or
// --dry-run, pushes it and opens its pull request after asking once. With ex
// nil it only checks. A branch that fails is reported and the others go on.
func Run(ctx context.Context, ws Workspace, goReleases workflows.GoReleases, in Input, ex *proposal.Executor) (Plan, error) {
	return Plan{}, errors.New("not built")
}
