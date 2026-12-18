// Package workflowsclone opens a repo's clone for rendering its workflows: it
// finds the Project and its target branches, reads gero.yaml and the templates
// from the upstream's automation-core branch, else its default branch, or a
// revision of the clone, and renders a target branch from what the upstream has
// of it (docs/design/WORKFLOWS.md). gero workflows render and sync both read a
// repo through it.
package workflowsclone

import (
	"context"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/rancher/orbs-automation/internal/apis/lines"
	"github.com/rancher/orbs-automation/internal/bundlestore"
	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/platform/git"
	"github.com/rancher/orbs-automation/internal/platform/git/gitcli"
	"github.com/rancher/orbs-automation/internal/workflows"
	"github.com/rancher/orbs-automation/internal/workspace"
)

// ConfigBranch is the branch that holds a repo's gero.yaml and templates, when
// the repo has one; else its default branch does.
const ConfigBranch = "automation-core"

// Workspace is what opening a clone needs from the invocation's workspace. It is
// defined here, where it is consumed, so tests can use a fake.
type Workspace interface {
	Chain() (*chain.Graph, error)
	ConfigSource() (workspace.ConfigSource, error)
	Project(key string) (*chain.Project, error)
	RepoWorkflows(fsys fs.FS) (chain.Workflows, error)
	UpstreamRefs(ctx context.Context, slug string) (git.Refs, error)
	UpstreamFor(slug string) string
}

// Request is which repo to open and where its config is read from.
type Request struct {
	Project string // by config name or slug; "" for the repository of the working directory
	// ConfigRef is a revision of the clone to read gero.yaml and the templates
	// from instead of the upstream's branch, such as HEAD; "" for the upstream's.
	ConfigRef string
	// Gero is the version of this gero as it was built, which the manifest
	// records as its release, v1.2.3, or as it is, such as dev.
	Gero string
}

// Clone is a repo's clone, opened for rendering: its Project, its target
// branches, and the config read.
type Clone struct {
	Dir     string
	Project *chain.Project
	Targets []workflows.Target
	Remote  string // the upstream's remote in the clone
	// ConfigBranch is the branch gero.yaml and the templates were read from, or
	// the revision of the clone asked for, and ConfigCommit its commit.
	ConfigBranch, ConfigCommit string
	ConfigRef                  string // the revision of the clone asked for, or ""
	// AutomationCore is what the files call the repo's own actions at:
	// ConfigCommit when the upstream's branch holds it, else that branch's name.
	AutomationCore string

	graph      *chain.Graph
	input      workflows.Input
	resolver   workflows.Resolver
	branchHead map[string]string
}

// Open opens the clone in dir: the Project the request names, its targets, and
// gero.yaml read from the upstream's config branch, fetched, or the revision of
// the clone asked for.
func Open(ctx context.Context, ws Workspace, dir string, goReleases workflows.GoReleases, req Request) (*Clone, error) {
	g, err := ws.Chain()
	if err != nil {
		return nil, err
	}
	p, err := ws.Project(req.Project)
	if err != nil {
		return nil, err
	}
	targets, err := TargetsOf(g, p)
	if err != nil {
		return nil, err
	}
	remote := ws.UpstreamFor(p.Slug())
	configBranch, configCommit, automationCore, upstreamBranch, err := configSource(ctx, ws, dir, remote, p, req.ConfigRef)
	if err != nil {
		return nil, err
	}
	wf, err := ws.RepoWorkflows(gitcli.RevFS(ctx, dir, configCommit))
	if err != nil {
		return nil, fmt.Errorf("%s at %s: %w", configBranch, Short(configCommit), err)
	}
	src, err := ws.ConfigSource()
	if err != nil {
		return nil, err
	}
	c := &Clone{
		Dir: dir, Project: p, Targets: targets, Remote: remote,
		ConfigBranch: configBranch, ConfigCommit: configCommit, ConfigRef: req.ConfigRef, AutomationCore: automationCore,
		graph: g, resolver: workflows.NewResolver(ws, g, goReleases), branchHead: map[string]string{},
	}
	c.input = workflows.Input{
		Project: p, Line: g.Line, Workflows: wf,
		ConfigRev: configCommit, ConfigCommit: configCommit, AutomationCore: automationCore, AutomationCoreBranch: upstreamBranch,
		BranchRev:    c.Head,
		ConfigSource: configBranch, Gero: releaseOf(req.Gero), CentralConfig: centralConfig(src),
	}
	return c, nil
}

// Head is the commit of a target branch that Render fetched, or "".
func (c *Clone) Head(branch string) string { return c.branchHead[branch] }

// Render fetches the upstream's target branch and renders its files: each
// workflow, and the manifest when it is on.
func (c *Clone) Render(ctx context.Context, t workflows.Target) ([]workflows.File, error) {
	commit, err := gitcli.Fetch(ctx, c.Dir, c.Remote, t.Branch)
	if err != nil {
		return nil, fmt.Errorf("fetch %s of %s: %w", t.Branch, c.Remote, err)
	}
	c.branchHead[t.Branch] = commit
	return workflows.Render(ctx, reader{c.Dir}, c.resolver, c.input, t)
}

// ReadFile reads a file of the clone at a revision.
func (c *Clone) ReadFile(ctx context.Context, rev, path string) ([]byte, error) {
	return gitcli.ReadFileAt(ctx, c.Dir, rev, path)
}

// TargetsOf is the branches of a Project that its workflows are rendered for.
func TargetsOf(g *chain.Graph, p *chain.Project) ([]workflows.Target, error) {
	return workflows.Targets(p, g.Line, time.Now())
}

// Match is the target of targets that target names: a line, written with or
// without its v, or one of its branches.
func Match(targets []workflows.Target, target string) (workflows.Target, bool) {
	for _, t := range targets {
		if target != "" && (t.Branch == target || lines.Normalize(t.Line) == lines.Normalize(target)) {
			return t, true
		}
	}
	return workflows.Target{}, false
}

// Names lists targets as an error shows them: main (v2.14), release/v9.x (v2.13).
func Names(targets []workflows.Target) string {
	names := make([]string, 0, len(targets))
	for _, t := range targets {
		names = append(names, t.Branch+" ("+t.Line+")")
	}
	return strings.Join(names, ", ")
}

// Pick is the one target that target names: a line, written with or without
// its v, or one of its branches.
func (c *Clone) Pick(target string) (workflows.Target, error) {
	if t, ok := Match(c.Targets, target); ok {
		return t, nil
	}
	if target == "" {
		return workflows.Target{}, fmt.Errorf("name the target as <line>, a line or its branch: the targets are %s", Names(c.Targets))
	}
	return workflows.Target{}, fmt.Errorf("%s is not a target line or branch: the targets are %s", target, Names(c.Targets))
}

// Short is a commit as a report shows it.
func Short(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	return commit
}

// releaseOf is a build version as gero's releases are tagged, or as it is.
func releaseOf(version string) string {
	if tag := bundlestore.OwnRelease(version); tag != "" {
		return tag
	}
	return version
}

// centralConfig is what the central config was read from, as the manifest
// records it: never a local path, which differs from machine to machine.
func centralConfig(src workspace.ConfigSource) string {
	switch b := src.Bundle; {
	case b == nil:
		return "a local directory"
	case b.Embedded:
		return "bundle " + b.Tag + ", built into gero"
	case b.File != "":
		return "bundle " + b.Tag + ", from a file"
	default:
		return "bundle " + b.Tag
	}
}

// configSource is where gero.yaml and the templates are read from, its
// commit, and automationCore: the revision of the clone ref names, or else the
// upstream's automation-core branch, or its default branch, fetched.
// automationCore is the commit when that upstream branch holds it, and else the
// branch's name, so the files never call a commit the host may not have.
// upstreamBranch is that branch.
func configSource(ctx context.Context, ws Workspace, dir, remote string, p *chain.Project, ref string) (branch, commit, automationCore, upstreamBranch string, err error) {
	refs, err := ws.UpstreamRefs(ctx, p.Slug())
	if err != nil {
		return "", "", "", "", fmt.Errorf("read the branches of %s: %w", p.Slug(), err)
	}
	upstreamBranch = p.DefaultBranch()
	if _, ok := refs.Branch(ConfigBranch); ok {
		upstreamBranch = ConfigBranch
	}
	tip, err := gitcli.Fetch(ctx, dir, remote, upstreamBranch)
	if err != nil {
		return "", "", "", "", fmt.Errorf("fetch %s of %s: %w", upstreamBranch, remote, err)
	}
	if ref == "" {
		return upstreamBranch, tip, tip, upstreamBranch, nil
	}
	commit, ok, err := gitcli.RevCommit(ctx, dir, ref)
	if err != nil {
		return "", "", "", "", err
	}
	if !ok {
		return "", "", "", "", fmt.Errorf("--config-ref %q is not a commit of the clone in %s", ref, dir)
	}
	held, err := gitcli.IsAncestor(ctx, dir, commit, tip)
	if err != nil {
		return "", "", "", "", fmt.Errorf("is %s on %s of %s: %w", Short(commit), upstreamBranch, remote, err)
	}
	if held {
		return ref, commit, commit, upstreamBranch, nil
	}
	return ref, commit, upstreamBranch, upstreamBranch, nil
}

// reader is the clone in a directory, read at a revision.
type reader struct{ dir string }

func (r reader) ReadFile(ctx context.Context, rev, path string) ([]byte, error) {
	return gitcli.ReadFileAt(ctx, r.dir, rev, path)
}
