// Package workflowsrender holds the logic of gero workflows render: it renders a
// repo's workflow templates for one of its branches into a directory, with no pull
// request, for working on the templates (docs/design/WORKFLOWS.md). It reads the
// repo's clone: gero.yaml and the templates from the upstream's automation-core
// branch, else its default branch, and the target branch from the upstream. It is
// framework-free: cmd/ owns the cobra wiring.
package workflowsrender

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rancher/orbs-automation/internal/apis/lines"
	"github.com/rancher/orbs-automation/internal/bundlestore"
	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/gero/clicfg"
	"github.com/rancher/orbs-automation/internal/platform/git"
	"github.com/rancher/orbs-automation/internal/platform/git/gitcli"
	"github.com/rancher/orbs-automation/internal/platform/goreleases"
	"github.com/rancher/orbs-automation/internal/workflows"
	"github.com/rancher/orbs-automation/internal/workspace"
)

// ConfigBranch is the branch that holds a repo's gero.yaml and templates, when
// the repo has one; else its default branch does.
const ConfigBranch = "automation-core"

// Workspace is what the command needs from the invocation's workspace. It is
// defined here, where it is consumed, so tests can use a fake.
type Workspace interface {
	Chain() (*chain.Graph, error)
	ConfigSource() (workspace.ConfigSource, error)
	Project(key string) (*chain.Project, error)
	RepoWorkflows(fsys fs.FS) (chain.Workflows, error)
	UpstreamRefs(ctx context.Context, slug string) (git.Refs, error)
	UpstreamFor(slug string) string
}

// Options is what the user asked to render.
type Options struct {
	Project string // by config name or slug; "" for the repository of the working directory
	Target  string // the target: a line, written with or without its v, or one of its branches
	// Gero is the version of this gero as it was built, which the manifest
	// records as its release, v1.2.3, or as it is, such as dev.
	Gero string
	// ConfigRef is a revision of the clone to read gero.yaml and the templates
	// from instead of the upstream's branch, such as HEAD; "" for the upstream's.
	ConfigRef string
	Out       string // the directory the files are written under, each at its path; "" for the clone
}

// Result is what was rendered.
type Result struct {
	Project      string `json:"project"`
	Line         string `json:"line"`
	Branch       string `json:"branch"`
	ConfigBranch string `json:"configBranch"`        // the branch gero.yaml and the templates were read from
	ConfigCommit string `json:"configCommit"`        // its commit
	ConfigRef    string `json:"configRef,omitempty"` // the revision of the clone it was read from instead, which the host may not have
	// AutomationCore is what the files call the repo's own actions at:
	// ConfigCommit, or the upstream branch's name when the upstream lacks it.
	AutomationCore string   `json:"automationCore"`
	Out            string   `json:"out"`
	Files          []string `json:"files"` // the paths written, under Out
}

// Run renders and writes the files, and reports what it wrote to w, as text or
// as one document in json.
func Run(ctx context.Context, w io.Writer, s clicfg.Settings, cwd string, opts Options) error {
	if err := checkFormat(s.Output); err != nil {
		return err
	}
	ws := workspace.Open(s, cwd)
	repo, err := ws.Current()
	if err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	res, err := render(ctx, ws, repo.Root(), goreleases.Client{CacheDir: clicfg.CacheDir(os.Getenv, home)}, opts)
	if err != nil {
		return err
	}
	return report(w, s.Output, res)
}

func checkFormat(format string) error {
	if format != clicfg.OutputText && format != clicfg.OutputJSON {
		return fmt.Errorf("output format %q is not supported by workflows render: use text or json", format)
	}
	return nil
}

// report writes what was rendered, as text or as one document in json.
func report(w io.Writer, format string, res Result) error {
	if err := checkFormat(format); err != nil {
		return err
	}
	if format == clicfg.OutputJSON {
		b, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			return err
		}
		_, err = w.Write(append(b, '\n'))
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Rendered %d workflows of %s for %s (%s), from %s at %s, into %s:\n",
		len(res.Files), res.Project, res.Branch, res.Line, res.ConfigBranch, short(res.ConfigCommit), res.Out)
	for _, f := range res.Files {
		fmt.Fprintf(&b, "  %s\n", f)
	}
	if res.ConfigRef != "" && res.AutomationCore != res.ConfigCommit {
		fmt.Fprintf(&b, "warning: the config was read from %s, which the upstream's %s does not hold: the files call the repo's own actions at %s, the branch, so they are for comparing, not for committing\n",
			res.ConfigRef, res.AutomationCore, res.AutomationCore)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func short(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	return commit
}

// render renders the target's workflows from the clone in dir and writes them
// under opts.Out, else into the clone.
func render(ctx context.Context, ws Workspace, dir string, goReleases workflows.GoReleases, opts Options) (Result, error) {
	if opts.Out == "" {
		opts.Out = dir
	}
	g, err := ws.Chain()
	if err != nil {
		return Result{}, err
	}
	p, err := ws.Project(opts.Project)
	if err != nil {
		return Result{}, err
	}
	targets, err := workflows.Targets(p, g.Line, time.Now())
	if err != nil {
		return Result{}, err
	}
	t, err := pick(targets, opts)
	if err != nil {
		return Result{}, err
	}

	remote := ws.UpstreamFor(p.Slug())
	configBranch, configCommit, automationCore, err := configSource(ctx, ws, dir, remote, p, opts.ConfigRef)
	if err != nil {
		return Result{}, err
	}
	branchCommit, err := gitcli.Fetch(ctx, dir, remote, t.Branch)
	if err != nil {
		return Result{}, fmt.Errorf("fetch %s of %s: %w", t.Branch, remote, err)
	}
	wf, err := ws.RepoWorkflows(gitcli.RevFS(ctx, dir, configCommit))
	if err != nil {
		return Result{}, fmt.Errorf("%s at %s: %w", configBranch, short(configCommit), err)
	}

	src, err := ws.ConfigSource()
	if err != nil {
		return Result{}, err
	}
	in := workflows.Input{
		Project: p, Line: g.Line, Workflows: wf,
		ConfigRev: configCommit, ConfigCommit: configCommit, AutomationCore: automationCore,
		BranchRev:    func(string) string { return branchCommit },
		ConfigSource: configBranch, Gero: releaseOf(opts.Gero), CentralConfig: centralConfig(src),
	}
	files, err := workflows.Render(ctx, clone{dir}, workflows.NewResolver(ws, g, goReleases), in, t)
	if err != nil {
		return Result{}, err
	}
	res := Result{Project: p.Name(), Line: t.Line, Branch: t.Branch, ConfigBranch: configBranch, ConfigCommit: configCommit, ConfigRef: opts.ConfigRef, AutomationCore: automationCore, Out: opts.Out}
	for _, f := range files {
		path := filepath.Join(opts.Out, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return Result{}, err
		}
		if err := os.WriteFile(path, f.Content, 0o644); err != nil {
			return Result{}, err
		}
		res.Files = append(res.Files, f.Path)
	}
	return res, nil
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
func configSource(ctx context.Context, ws Workspace, dir, remote string, p *chain.Project, ref string) (branch, commit, automationCore string, err error) {
	refs, err := ws.UpstreamRefs(ctx, p.Slug())
	if err != nil {
		return "", "", "", fmt.Errorf("read the branches of %s: %w", p.Slug(), err)
	}
	upstreamBranch := p.DefaultBranch()
	if _, ok := refs.Branch(ConfigBranch); ok {
		upstreamBranch = ConfigBranch
	}
	tip, err := gitcli.Fetch(ctx, dir, remote, upstreamBranch)
	if err != nil {
		return "", "", "", fmt.Errorf("fetch %s of %s: %w", upstreamBranch, remote, err)
	}
	if ref == "" {
		return upstreamBranch, tip, tip, nil
	}
	commit, ok, err := gitcli.RevCommit(ctx, dir, ref)
	if err != nil {
		return "", "", "", err
	}
	if !ok {
		return "", "", "", fmt.Errorf("--config-ref %q is not a commit of the clone in %s", ref, dir)
	}
	held, err := gitcli.IsAncestor(ctx, dir, commit, tip)
	if err != nil {
		return "", "", "", fmt.Errorf("is %s on %s of %s: %w", short(commit), upstreamBranch, remote, err)
	}
	if held {
		return ref, commit, commit, nil
	}
	return ref, commit, upstreamBranch, nil
}

// pick is the one target the options name.
func pick(targets []workflows.Target, opts Options) (workflows.Target, error) {
	var names []string
	for _, t := range targets {
		names = append(names, t.Branch+" ("+t.Line+")")
		if opts.Target != "" && (t.Branch == opts.Target || lines.Normalize(t.Line) == lines.Normalize(opts.Target)) {
			return t, nil
		}
	}
	list := strings.Join(names, ", ")
	if opts.Target == "" {
		return workflows.Target{}, fmt.Errorf("name the target as <line>, a line or its branch: the targets are %s", list)
	}
	return workflows.Target{}, fmt.Errorf("%s is not a target line or branch: the targets are %s", opts.Target, list)
}

// clone is the clone in a directory, read at a revision.
type clone struct{ dir string }

func (c clone) ReadFile(ctx context.Context, rev, path string) ([]byte, error) {
	return gitcli.ReadFileAt(ctx, c.dir, rev, path)
}
