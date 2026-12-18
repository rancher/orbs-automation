// Package workflows renders a repo's workflow templates onto its branches
// (docs/design/WORKFLOWS.md): which branches are targets, the value of each name
// a template reads on one of them, and the files the templates make there, with
// every uses: line pinned. It reads the repo's clone and resolves what falls
// behind through the interfaces below, so it holds no network code of its own.
package workflows

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
	"time"

	"github.com/rancher/orbs-automation/internal/apis/lines"
	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/platform/gomodedit"
	"github.com/rancher/orbs-automation/internal/platform/semver"
	"github.com/rancher/orbs-automation/internal/platform/templates"
	"github.com/rancher/orbs-automation/internal/platform/yamledit"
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
func Targets(p *chain.Project, line func(id string) (lines.Line, bool), now time.Time) ([]Target, error) {
	if p.Layout() == chain.LayoutSingle {
		return nil, fmt.Errorf("Project %q has one branch, and workflows are rendered onto a project with a branch for each line", p.Name())
	}
	var out []Target
	for _, rt := range p.ReleaseTargets() {
		if rt.Branch == "" {
			continue
		}
		if l, ok := line(rt.Line); ok && l.PhaseAt(now) == lines.PhaseEOL {
			continue
		}
		out = append(out, Target{Line: rt.Line, Stage: rt.Stage, Branch: rt.Branch})
	}
	return out, nil
}

// Input is what a render reads besides the clone and the resolver.
type Input struct {
	Project   *chain.Project
	Line      func(id string) (lines.Line, bool) // a Rancher line's facts, its Kubernetes range above all
	Workflows chain.Workflows
	// ConfigRev is the revision that holds gero.yaml and the templates, and
	// ConfigCommit its commit.
	ConfigRev, ConfigCommit string
	// AutomationCore is the ref the files call the repo's own actions and
	// shared workflows at: ConfigCommit when the upstream holds it, else the
	// upstream branch's name, so it resolves on the host.
	AutomationCore string
	// AutomationCoreBranch is the upstream branch AutomationCore is a commit
	// of, which a rendered commit names in a comment.
	AutomationCoreBranch string
	// BranchRev is the revision a target branch's files are read at.
	BranchRev func(branch string) string
	// ConfigSource is where gero.yaml and the templates came from, as the
	// manifest names it: automation-core, or the revision of the clone asked for.
	ConfigSource string
	// Gero is the version of the gero that renders, and CentralConfig what the
	// central config was read from, such as "bundle v2026.12.3": the manifest
	// records both.
	Gero, CentralConfig string
}

// ManifestPath is where the manifest is written on a target branch.
const ManifestPath = ".github/workflows/GERO.md"

// File is one rendered workflow: where it goes on the branch, the template it is
// made from, and its content.
type File struct {
	Path         string
	Template     string // "" for the manifest
	TemplateBlob string // the git blob of the template
	Content      []byte
}

// Render renders the workflows of the target's line, in the order written: each
// template checked, filled with the target's values, its uses: lines pinned and
// the result checked to be YAML. The error names the template.
//
// Each file starts with a header naming its template. With the manifest on, the
// header points to it, and the manifest comes last.
func Render(ctx context.Context, clone Clone, res Resolver, in Input, t Target) ([]File, error) {
	v := &values{clone: clone, res: res, in: in, t: t, names: map[string]string{}, calls: map[string]resolved{}}
	var out []File
	for _, wf := range in.Workflows.For(t.Line) {
		template, content, err := v.render(ctx, wf.Template)
		if err != nil {
			return nil, fmt.Errorf("template %s for %s: %w", wf.Template, t.Branch, err)
		}
		content = append([]byte(header(wf.Template, in.Workflows.Manifest)), content...)
		out = append(out, File{Path: wf.Path, Template: wf.Template, TemplateBlob: gitBlob(template), Content: content})
	}
	if !in.Workflows.Manifest {
		return out, nil
	}
	manifest, err := v.manifest(ctx, out)
	if err != nil {
		return nil, err
	}
	return append(out, File{Path: ManifestPath, Content: manifest}), nil
}

// header is what a rendered file starts with: that gero made it, from which
// template, that Renovate may update its versions and pins, as verify and sync
// accept, and that its logic and structure are changed in the template, with the
// pointer to the manifest when there is one.
func header(template string, manifest bool) string {
	h := "# Generated by gero from " + template + ".\n" +
		"# Renovate PRs that update versions and pins here are allowed and expected.\n" +
		"# Do not change the workflow's logic or structure here: change the template\n" +
		"# and render it again.\n"
	if manifest {
		h += "# See " + ManifestPath + " for what made it.\n"
	}
	return h
}

// values works out the value of each name for one target, each the first time a
// template reads it.
type values struct {
	clone Clone
	res   Resolver
	in    Input
	t     Target

	goRead               bool
	goToolchain, goMinor string
	goErr                error

	// What the templates read and what was resolved for them, for the manifest:
	// each name's value, and each resolver call by its head as written.
	names map[string]string
	calls map[string]resolved
}

// resolved is one resolver call and what it resolved: a k3s release, or an
// action's pin.
type resolved struct {
	call    templates.Call
	release string
	pin     Pin
}

// render is one template as read, and filled, pinned and checked.
func (v *values) render(ctx context.Context, template string) (data, out []byte, err error) {
	data, err = v.clone.ReadFile(ctx, v.in.ConfigRev, template)
	if err != nil {
		return nil, nil, err
	}
	text := string(data)
	if err := templates.ValidateWith(text, templates.WorkflowVars, templates.WorkflowResolvers); err != nil {
		return nil, nil, err
	}
	uses, err := templates.Placeholders(text)
	if err != nil {
		return nil, nil, err
	}
	vars := map[string]string{}
	for _, name := range uses {
		if vars[name], err = v.value(ctx, name); err != nil {
			return nil, nil, err
		}
		v.names[name] = vars[name]
	}
	rendered, notes, err := templates.RenderWith(ctx, text, vars, v.notes(), templates.Resolvers{
		templates.ResolverK3s:    v.k3s,
		templates.ResolverAction: v.action,
	})
	if err != nil {
		return nil, nil, err
	}
	if err := yamledit.Valid([]byte(rendered)); err != nil {
		return nil, nil, fmt.Errorf("the rendered file: %w", err)
	}
	annotated, err := yamledit.Annotate([]byte(rendered), annotations(notes))
	if err != nil {
		return nil, nil, fmt.Errorf("the rendered file: %w", err)
	}
	return data, annotated, nil
}

// value is the value of one name for the target.
func (v *values) value(ctx context.Context, name string) (string, error) {
	p, t := v.in.Project, v.t
	switch name {
	case "project":
		return p.Name(), nil
	case "repo":
		return p.Slug(), nil
	case "line":
		return t.Line, nil
	case "branch":
		return t.Branch, nil
	case "series", "major", "minor":
		return v.series(name)
	case "k8sMin", "k8sMax":
		l, _ := v.in.Line(t.Line)
		value := l.Kubernetes.Min
		if name == "k8sMax" {
			value = l.Kubernetes.Max
		}
		if value == "" {
			return "", fmt.Errorf("<%% %s %%> has no value: line %s has no Kubernetes range in RancherLines", name, t.Line)
		}
		return value, nil
	case templates.ToolchainName, "goMinor":
		toolchain, minor, err := v.goOf(ctx)
		if name == "goMinor" {
			return minor, err
		}
		return toolchain, err
	case "automationCore":
		return v.in.AutomationCore, nil
	case "geroVersion":
		return v.res.Gero(ctx)
	}
	return "", fmt.Errorf("<%% %s %%> is not a name a workflow template reads", name)
}

// notes are the notes of names: automationCore, when it is a commit, notes the
// branch it tracks, so a reader sees where the commit comes from; the branch's
// name, the fallback, has none.
func (v *values) notes() map[string]string {
	core, branch := v.in.AutomationCore, v.in.AutomationCoreBranch
	if branch == "" || core == branch {
		return nil
	}
	return map[string]string{"automationCore": "tracking " + branch}
}

// series is the series the project's stream has for the line, or its major or
// minor.
func (v *values) series(name string) (string, error) {
	text := v.in.Project.SeriesOf(v.t.Line)
	s, ok := semver.ParseSeries(text)
	if !ok {
		return "", fmt.Errorf("<%% %s %%> has no value: Project %q has no series for %s", name, v.in.Project.Name(), v.t.Line)
	}
	var part string
	switch name {
	case "series":
		return s.String(), nil
	case "major":
		part, ok = s.Major()
	default:
		part, ok = s.Minor()
	}
	if !ok {
		return "", fmt.Errorf("<%% %s %%> has no value: the series %s of %s has none", name, text, v.t.Line)
	}
	return part, nil
}

var (
	goPatch   = regexp.MustCompile(`^[0-9]+\.[0-9]+(\.[0-9]+|(rc|beta)[0-9]+)$`) // 1.26.3, 1.27rc1
	goMinorRe = regexp.MustCompile(`^(?:go)?([0-9]+\.[0-9]+)`)                   // the minor of a version or a toolchain
)

// goOf is the toolchain the target branch's go.mod pins, and its minor: the
// toolchain line, else the go line when it names a patch, else the newest patch of
// its minor. It is read once.
func (v *values) goOf(ctx context.Context) (toolchain, minor string, err error) {
	if v.goRead {
		return v.goToolchain, v.goMinor, v.goErr
	}
	v.goRead = true
	v.goToolchain, v.goMinor, v.goErr = v.readGo(ctx)
	return v.goToolchain, v.goMinor, v.goErr
}

func (v *values) readGo(ctx context.Context) (toolchain, minor string, err error) {
	rev := v.in.BranchRev(v.t.Branch)
	data, err := v.clone.ReadFile(ctx, rev, "go.mod")
	if errors.Is(err, fs.ErrNotExist) {
		return "", "", fmt.Errorf("the template reads Go, and %s has no go.mod", rev)
	}
	if err != nil {
		return "", "", err
	}
	goVersion, toolchain, err := gomodedit.Directives(data)
	if err != nil {
		return "", "", fmt.Errorf("go.mod of %s: %w", rev, err)
	}
	switch {
	case toolchain != "" && toolchain != "default":
	case goPatch.MatchString(goVersion):
		toolchain = "go" + goVersion
	case goMinorRe.MatchString(goVersion):
		if toolchain, err = v.res.GoPatch(ctx, goVersion); err != nil {
			return "", "", fmt.Errorf("go.mod of %s says go %s: %w", rev, goVersion, err)
		}
	default:
		return "", "", fmt.Errorf("the template reads Go, and the go.mod of %s has no go line", rev)
	}
	m := goMinorRe.FindStringSubmatch(toolchain)
	if m == nil {
		return "", "", fmt.Errorf("go.mod of %s: toolchain %q is not a Go version", rev, toolchain)
	}
	return toolchain, m[1], nil
}

// k3s resolves <% k3s:minor %>: the newest stable k3s release of the minor.
func (v *values) k3s(ctx context.Context, c templates.Call) (templates.Value, error) {
	release, err := v.res.K3s(ctx, c.Value)
	if err != nil {
		return templates.Value{}, err
	}
	v.calls[c.Resolver+":"+c.Written] = resolved{call: c, release: release}
	return templates.Value{Text: release}, nil
}

// action resolves <% action:owner/repo[/path]@accepts %>: the action at the commit
// of the newest stable release accepts takes, with the release as a comment, the
// form Renovate reads.
func (v *values) action(ctx context.Context, c templates.Call) (templates.Value, error) {
	at := strings.LastIndex(c.Value, "@")
	action, accepts := c.Value[:at], c.Value[at+1:]
	parts := strings.SplitN(action, "/", 3)
	pin, err := v.res.Action(ctx, parts[0]+"/"+parts[1], accepts)
	if err != nil {
		return templates.Value{}, err
	}
	v.calls[c.Resolver+":"+c.Written] = resolved{call: c, pin: pin}
	return templates.Value{Text: action + "@" + pin.Commit, Note: pin.Version}, nil
}

// annotations are the notes of a render as yamledit places them.
func annotations(notes []templates.Note) []yamledit.Note {
	out := make([]yamledit.Note, 0, len(notes))
	for _, n := range notes {
		out = append(out, yamledit.Note{Line: n.Line, Value: n.Value, Text: n.Text})
	}
	return out
}
