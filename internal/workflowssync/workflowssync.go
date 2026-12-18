// Package workflowssync keeps a repo's rendered workflows current: for each
// target branch, it renders the workflows as gero workflows render does,
// compares them with what the upstream's branch holds, and proposes the
// rendered files where they differ, in one pull request for each branch. It is a
// source of proposals for internal/proposal, which carries each out, as
// internal/reposync is (docs/design/WORKFLOWS.md).
package workflowssync

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/gero/texts"
	"github.com/rancher/orbs-automation/internal/gero/workdir"
	"github.com/rancher/orbs-automation/internal/platform/templates"
	"github.com/rancher/orbs-automation/internal/proposal"
	"github.com/rancher/orbs-automation/internal/workflows"
	"github.com/rancher/orbs-automation/internal/workflowsclone"
	"github.com/rancher/orbs-automation/internal/workspace"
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
	// Target limits the run to one target: a line, written with or without its
	// v, or one of its branches; "" for every target. With no Project, one that
	// is no target of the working directory's repository is the Project.
	Target string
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
	project, target := in.Project, in.Target
	if project == "" && target != "" {
		var err error
		if project, target, err = lone(ws, target); err != nil {
			return Plan{}, err
		}
	}
	p, err := ws.Project(project)
	if err != nil {
		return Plan{}, err
	}
	if !p.Owned(in.Team) && !p.Shared() {
		return Plan{}, notOwned(p, in.Team)
	}
	dir, err := ws.CloneDir(p.Slug())
	if err != nil {
		return Plan{}, err
	}
	c, err := workflowsclone.Open(ctx, ws, dir, goReleases, workflowsclone.Request{Project: p.Slug(), ConfigRef: in.ConfigRef, Gero: in.Gero})
	if err != nil {
		return Plan{}, err
	}
	targets := c.Targets
	if target != "" {
		t, err := c.Pick(target)
		if err != nil {
			return Plan{}, err
		}
		targets = []workflows.Target{t}
	}
	plan := Plan{
		Project: p.Slug(), ConfigBranch: c.ConfigBranch, ConfigCommit: c.ConfigCommit,
		ConfigRef: c.ConfigRef, AutomationCore: c.AutomationCore,
	}
	for _, t := range targets {
		plan.Branches = append(plan.Branches, check(ctx, c, in, t))
	}
	if ex == nil {
		return plan, nil
	}
	return plan, runSync(ctx, ws, in, ex, p, &plan)
}

// lone reads an argument given alone, with no Project: a target of the
// working directory's repository, else the Project it names.
func lone(ws Workspace, arg string) (project, target string, err error) {
	here, err := ws.Project("")
	if errors.Is(err, workspace.ErrNotProject) {
		return arg, "", nil
	}
	if err != nil {
		return "", "", err
	}
	g, err := ws.Chain()
	if err != nil {
		return "", "", err
	}
	targets, err := workflowsclone.TargetsOf(g, here)
	if err != nil {
		return "", "", err
	}
	if _, ok := workflowsclone.Match(targets, arg); ok {
		return "", arg, nil
	}
	if _, err := ws.Project(arg); errors.Is(err, workspace.ErrUnknownProject) {
		return "", "", fmt.Errorf("%s is not a target line or branch of %s, nor a project: the targets are %s", arg, here.Name(), workflowsclone.Names(targets))
	}
	return arg, "", nil
}

// notOwned says why gero opens no pull request to a Project.
func notOwned(p *chain.Project, team string) error {
	who := "the active team"
	if team != "" {
		who = team
	}
	if by := p.ManagedByLabel(); by != "" {
		return fmt.Errorf("%w: %s is not owned by %s, so gero only renders it, and %s keeps its workflows", ErrNotOwned, p.Name(), who, by)
	}
	return fmt.Errorf("%w: %s is not owned by %s, so gero only renders it", ErrNotOwned, p.Name(), who)
}

// check renders a target branch and compares the files with what the
// upstream's branch holds.
func check(ctx context.Context, c *workflowsclone.Clone, in Input, t workflows.Target) Branch {
	b := Branch{Branch: t.Branch, Line: t.Line}
	fail := func(err error) Branch {
		b.Status, b.Error = StatusFailed, err.Error()
		return b
	}
	files, err := c.Render(ctx, t)
	if err != nil {
		return fail(err)
	}
	b.Head, b.rendered = c.Head(t.Branch), files
	rendered := map[string]bool{}
	for _, f := range files {
		rendered[f.Path] = true
		held, err := c.ReadFile(ctx, b.Head, f.Path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			b.Files = append(b.Files, File{Path: f.Path, Change: Added})
		case err != nil:
			return fail(fmt.Errorf("read %s of %s: %w", f.Path, t.Branch, err))
		case !bytes.Equal(held, f.Content):
			b.Files = append(b.Files, File{Path: f.Path, Change: Changed})
		}
	}
	manifest, err := c.ReadFile(ctx, b.Head, workflows.ManifestPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fail(fmt.Errorf("read %s of %s: %w", workflows.ManifestPath, t.Branch, err))
	}
	for _, path := range workflows.ManifestListed(manifest) {
		if !rendered[path] {
			b.Unrendered = append(b.Unrendered, path)
		}
	}
	if len(b.Files) == 0 {
		b.Status = StatusUpToDate
		return b
	}
	b.Status = StatusReady
	b.fingerprint = fingerprint(files)
	preview, err := previewOf(c, in, b)
	if err != nil {
		return fail(err)
	}
	b.Preview = &preview
	return b
}

// fingerprint says what a pull request writes, so a later run knows its own
// pull request as the same, and an older one as stale.
func fingerprint(files []workflows.File) string {
	h := sha256.New()
	for _, f := range files {
		fmt.Fprintf(h, "%s\x00%d\x00", f.Path, len(f.Content))
		h.Write(f.Content)
	}
	return hex.EncodeToString(h.Sum(nil))[:8]
}

// marker is what identifies the pull request of a branch.
func (b Branch) marker(project string) proposal.Marker {
	return proposal.Marker{Source: Source, Consumer: project, Target: b.Branch, Version: b.fingerprint}
}

// subject is the branch as the publisher knows it.
func (b Branch) subject() proposal.Subject {
	return proposal.Subject{Branch: b.Branch, Commit: b.Head, Line: b.Line, Preview: b.Preview}
}

// previewOf is the text a sync of the branch would write: the branch, the pull
// request's title and body, and the commit message.
func previewOf(c *workflowsclone.Clone, in Input, b Branch) (proposal.Preview, error) {
	p := c.Project
	prs := p.PullRequests()
	var files []string
	for _, f := range b.Files {
		files = append(files, fmt.Sprintf("- `%s` (%s)", f.Path, f.Change))
	}
	config := fmt.Sprintf("`%s` at `%s`", c.ConfigBranch, workflowsclone.Short(c.ConfigCommit))
	if c.AutomationCore != c.ConfigCommit {
		config += fmt.Sprintf(", which the upstream's `%[1]s` does not hold: the files call the repo's own actions at `%[1]s`, the branch, and work once it holds the change; the next sync pins them to a commit", c.AutomationCore)
	}
	var unrendered string
	if len(b.Unrendered) > 0 {
		var rows []string
		for _, path := range b.Unrendered {
			rows = append(rows, "- `"+path+"`")
		}
		unrendered = "## No longer rendered\n" +
			"The branch's " + "`" + workflows.ManifestPath + "`" + " lists these files and no entry of `gero.yaml` renders them for this branch any more. They are left in place: remove them in this pull request if nothing needs them.\n\n" +
			strings.Join(rows, "\n")
	}
	key := proposal.BranchKey(Source, b.fingerprint, b.Branch)
	vars := map[string]string{
		"consumer": p.Name(), "consumerRepo": p.Slug(), "line": b.Line, "branch": b.Branch,
		"files": strings.Join(files, "\n"), "config": config, "unrendered": unrendered,
		"key": key, "marker": b.marker(p.Slug()).String(),
	}
	prefixVars := map[string]string{"consumer": p.Name(), "consumerRepo": p.Slug(), "line": b.Line, "branch": b.Branch}
	prefix := proposal.FirstNonEmpty(in.BranchPrefix, prs.BranchPrefix, in.DefaultBranchPrefix, texts.DefaultBranchPrefix())
	renderedPrefix, err := templates.Render(prefix, prefixVars)
	if err != nil {
		return proposal.Preview{}, fmt.Errorf("branch prefix %q: %w", prefix, err)
	}
	title, err := templates.Render(texts.WorkflowsSyncTitle(), vars)
	if err != nil {
		return proposal.Preview{}, fmt.Errorf("title: %w", err)
	}
	commit, err := templates.Render(texts.WorkflowsSyncCommitMessage(), vars)
	if err != nil {
		return proposal.Preview{}, fmt.Errorf("commit message: %w", err)
	}
	body, err := templates.Render(texts.WorkflowsSyncBody(), vars)
	if err != nil {
		return proposal.Preview{}, fmt.Errorf("body: %w", err)
	}
	return proposal.Preview{
		Branch: renderedPrefix + key, Key: key, Title: title, Labels: prs.Labels,
		CommitMessage: commit, Body: proposal.CollapseBlankLines(body),
	}, nil
}

// runSync makes the commit of each ready branch and, with a publisher, pushes
// it and opens its pull request, after the one question when the run writes to
// GitHub: the conveyor of internal/proposal, as repo sync runs it.
func runSync(ctx context.Context, ws Workspace, in Input, ex *proposal.Executor, p *chain.Project, plan *Plan) error {
	var ready []int
	for i, b := range plan.Branches {
		if b.Status == StatusReady && b.Preview != nil {
			ready = append(ready, i)
		}
	}
	if len(ready) == 0 {
		return nil
	}
	sess, err := proposal.Begin(ctx, ws, ex, proposal.SessionInput{Repo: p, PushTo: in.PushTo, CI: in.CI, Refresh: in.Refresh.On(), NoPush: in.NoPush})
	if err != nil {
		return err
	}
	plan.Clone, plan.Remote, plan.Push, plan.Actor = sess.Clone, sess.Remote, sess.Push, sess.Actor
	refs, err := ws.UpstreamRefs(ctx, p.Slug())
	if err != nil {
		return fmt.Errorf("read the branches of %s: %w", p.Slug(), err)
	}
	decided := make([]proposal.Decided, len(ready))
	picks := make([]proposal.RefreshPick, len(ready))
	for k, i := range ready {
		b := plan.Branches[i]
		decided[k] = proposal.Decide(ctx, sess.Pub, sess.Me, proposal.DecideInput{
			Repo: p.Slug(), Subject: b.subject(), Marker: b.marker(p.Slug()), Compare: sameFingerprint,
			Branches: refs.Branches, Noun: "workflows sync",
		}, nil)
		picks[k] = proposal.PickRefresh(ctx, ex, sess, p.Slug(), in.Refresh, decided[k], b.subject())
	}
	c, writes := confirmation(p.Slug(), plan, ready, decided, picks, in.Refresh.On())
	if err := sess.Confirm(ctx, ex, in.DryRun, c, writes); err != nil {
		return err
	}
	for k, i := range ready {
		b := plan.Branches[i]
		plan.Branches[i].Result = proposal.Enact(ctx, ex, proposal.EnactInput{
			Repo: p.Slug(), Session: sess, Subject: b.subject(), Marker: b.marker(p.Slug()), Decided: decided[k],
			DryRun: in.DryRun, CI: in.CI, Refresh: picks[k],
			Apply: func(w *proposal.Work, onCommit func(proposal.CommitInfo)) (proposal.ApplyResult, error) {
				return write(ctx, w, b, sess.Committer.Name, sess.Committer.Email, ex.Sign, onCommit)
			},
		}, nil)
	}
	return nil
}

// write writes the rendered files of a branch in the work directory and
// commits them, in one commit.
func write(ctx context.Context, w *proposal.Work, b Branch, name, email string, sign *bool, onCommit func(proposal.CommitInfo)) (proposal.ApplyResult, error) {
	for _, f := range b.rendered {
		path := filepath.Join(w.Dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return proposal.ApplyResult{}, err
		}
		if err := os.WriteFile(path, f.Content, 0o644); err != nil {
			return proposal.ApplyResult{}, err
		}
	}
	hash, err := w.Commit(ctx, workdir.GitCommit{Message: b.Preview.CommitMessage, Name: name, Email: email, Sign: sign})
	if err != nil {
		return proposal.ApplyResult{}, err
	}
	subject, _, _ := strings.Cut(b.Preview.CommitMessage, "\n")
	info := proposal.CommitInfo{Hash: hash, Subject: subject}
	if onCommit != nil {
		onCommit(info)
	}
	return proposal.ApplyResult{Commits: []proposal.CommitInfo{info}}, nil
}

// sameFingerprint orders two syncs of a branch: the same files are the same,
// and any other is older, since a later run rendered something else.
func sameFingerprint(found, mine string) (int, bool) {
	if found == mine {
		return 0, true
	}
	return -1, true
}

// confirmation is what the run is about to do, and whether that writes
// anything: a pull request to open, one to rebuild, or an older one to close.
func confirmation(project string, plan *Plan, ready []int, decided []proposal.Decided, picks []proposal.RefreshPick, refresh bool) (proposal.Confirmation, bool) {
	c := proposal.Confirmation{Consumer: project, Release: "a workflows sync"}
	if plan.Push != nil {
		c.Push = *plan.Push
	}
	for k, i := range ready {
		b, st := plan.Branches[i], decided[k]
		switch {
		case st.Done != nil:
		case st.Decision.Action == proposal.PublishAlreadyOpen && picks[k].Picked:
			c.Refreshes = append(c.Refreshes, b.Line)
		case st.Decision.Action == proposal.PublishAlreadyOpen:
			c.Already = append(c.Already, b.Line)
		default:
			c.Opens = append(c.Opens, b.Line)
		}
		c.Closes = append(c.Closes, proposal.Refs(st.Decision.Supersede)...)
	}
	c.MayReplace = refresh && len(c.Opens) > 0
	return c, len(c.Opens) > 0 || len(c.Closes) > 0 || len(c.Refreshes) > 0
}
