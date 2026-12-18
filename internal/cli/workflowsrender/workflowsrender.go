// Package workflowsrender holds the logic of gero workflows render: it renders a
// repo's workflow templates for one of its branches into a directory, with no pull
// request, for working on the templates (docs/design/WORKFLOWS.md). It reads the
// repo's clone through internal/workflowsclone. It is framework-free: cmd/ owns
// the cobra wiring.
package workflowsrender

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/rancher/orbs-automation/internal/gero/clicfg"
	"github.com/rancher/orbs-automation/internal/platform/goreleases"
	"github.com/rancher/orbs-automation/internal/workflows"
	"github.com/rancher/orbs-automation/internal/workflowsclone"
	"github.com/rancher/orbs-automation/internal/workspace"
)

// ConfigBranch is the branch that holds a repo's gero.yaml and templates, when
// the repo has one; else its default branch does.
const ConfigBranch = workflowsclone.ConfigBranch

// Workspace is what the command needs from the invocation's workspace.
type Workspace = workflowsclone.Workspace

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

func short(commit string) string { return workflowsclone.Short(commit) }

// render renders the target's workflows from the clone in dir and writes them
// under opts.Out, else into the clone.
func render(ctx context.Context, ws Workspace, dir string, goReleases workflows.GoReleases, opts Options) (Result, error) {
	if opts.Out == "" {
		opts.Out = dir
	}
	c, err := workflowsclone.Open(ctx, ws, dir, goReleases, workflowsclone.Request{Project: opts.Project, ConfigRef: opts.ConfigRef, Gero: opts.Gero})
	if err != nil {
		return Result{}, err
	}
	t, err := c.Pick(opts.Target)
	if err != nil {
		return Result{}, err
	}
	files, err := c.Render(ctx, t)
	if err != nil {
		return Result{}, err
	}
	res := Result{Project: c.Project.Name(), Line: t.Line, Branch: t.Branch, ConfigBranch: c.ConfigBranch, ConfigCommit: c.ConfigCommit, ConfigRef: c.ConfigRef, AutomationCore: c.AutomationCore, Out: opts.Out}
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
