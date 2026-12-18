package workflowssync

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/chain/chaintest"
	"github.com/rancher/orbs-automation/internal/platform/git"
	"github.com/rancher/orbs-automation/internal/platform/github/pulls"
	"github.com/rancher/orbs-automation/internal/proposal"
	"github.com/rancher/orbs-automation/internal/proposal/proposaltest"
	"github.com/rancher/orbs-automation/internal/workflowsclone"
	"github.com/rancher/orbs-automation/internal/workspace"
)

var bg = context.Background()

var (
	runGit   = proposaltest.RunGit
	put      = proposaltest.Put
	engineer = proposaltest.Engineer
	current  = proposaltest.Current
)

const checkoutCommit = "1111111111111111111111111111111111111111"

const geroYAML = `apiVersion: config.gero/v1alpha3
kind: WorkflowsConfig
name: bro
spec:
  workflows:
    - {template: templates/ci.yaml.tmpl}
`

const ciTemplate = `name: CI
jobs:
  ci:
    uses: rancher/bro/.github/workflows/ci.yaml@<% automationCore %>
    with:
      go: 'go<% goMinor %>'
  scan:
    runs-on: ubuntu-latest
    steps:
      - uses: <% action:actions/checkout@v6 %>
`

// oldManifest is a GERO.md that lists a file no entry renders any more.
const oldManifest = "# Workflows rendered by gero\n\n## Files\n\n| File | Template | Template blob | SHA-256 |\n|---|---|---|---|\n" +
	"| `.github/workflows/ci.yaml` | `templates/ci.yaml.tmpl` | `a` | `b` |\n" +
	"| `.github/workflows/old.yaml` | `templates/old.yaml.tmpl` | `c` | `d` |\n"

// upstream is BRO on the host: main for v2.14 and release/v9.x for v2.13, which
// holds a workflow the prototype left and a manifest that lists it, and
// automation-core with gero.yaml and the template.
func upstream(t *testing.T) (dir, core string) {
	t.Helper()
	dir = proposaltest.Remote(t)
	put(t, dir, "go.mod", "module x\n\ngo 1.26.1\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "--quiet", "-m", "go.mod")
	runGit(t, dir, "checkout", "--quiet", "-b", "release/v9.x")
	put(t, dir, "go.mod", "module x\n\ngo 1.25.3\n")
	put(t, dir, ".github/workflows/old.yaml", "name: old\n")
	put(t, dir, ".github/workflows/GERO.md", oldManifest)
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "--quiet", "-m", "the prototype's files")
	runGit(t, dir, "checkout", "--quiet", "--orphan", "automation-core")
	runGit(t, dir, "rm", "-r", "--quiet", "--cached", ".")
	runGit(t, dir, "clean", "-fdq")
	put(t, dir, "gero.yaml", geroYAML)
	put(t, dir, "templates/ci.yaml.tmpl", ciTemplate)
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "--quiet", "-m", "templates")
	core = runGit(t, dir, "rev-parse", "HEAD")
	runGit(t, dir, "checkout", "--quiet", "main")
	return dir, core
}

// fakeWorkspace is the graph and the host's refs, the real repo config loader,
// and the engineer's clone.
type fakeWorkspace struct {
	t     *testing.T
	graph *chain.Graph
	up    string
	clone string
	push  proposal.PushSettings
	// outside is a working directory that is no Project's repository.
	outside bool
}

func newWorkspace(t *testing.T) (*fakeWorkspace, string) {
	t.Helper()
	up, core := upstream(t)
	g := chaintest.Load(t,
		chaintest.Doc("Project", "bro", "", `  repo: {name: rancher/bro, managedBy: orbs}
  branches:
    layout: perLine
    lines:
      - {line: v2.14}
      - {line: v2.13, branch: release/v9.x}
`),
		chaintest.Doc("RancherLines", "rancher", "", `  lines:
    - id: v2.14
      kubernetes: {min: "1.32", max: "1.34"}
    - id: v2.13
      kubernetes: {min: "1.31", max: "1.33"}
`),
	)
	return &fakeWorkspace{t: t, graph: g, up: up, clone: engineer(t, up)}, core
}

func (w *fakeWorkspace) Chain() (*chain.Graph, error) { return w.graph, nil }

func (w *fakeWorkspace) ConfigSource() (workspace.ConfigSource, error) {
	return workspace.ConfigSource{Dir: workspace.CentralConfigDir{Dir: "/home/someone/config"}}, nil
}

func (w *fakeWorkspace) Project(key string) (*chain.Project, error) {
	if key == "" {
		if w.outside {
			return nil, workspace.ErrNotProject
		}
		key = "bro"
	}
	if p := w.graph.Project(key); p != nil {
		return p, nil
	}
	return nil, fmt.Errorf("%q is %w", key, workspace.ErrUnknownProject)
}

func (w *fakeWorkspace) RepoWorkflows(fsys fs.FS) (chain.Workflows, error) {
	return (&workspace.Workspace{}).RepoWorkflows(fsys)
}

func (w *fakeWorkspace) UpstreamRefs(_ context.Context, slug string) (git.Refs, error) {
	switch slug {
	case "actions/checkout":
		return git.Refs{Tags: []git.Tag{{Name: "v6.0.2", Commit: checkoutCommit}}}, nil
	case "rancher/bro":
		var refs git.Refs
		for _, line := range strings.Split(runGit(w.t, w.up, "for-each-ref", "--format=%(refname:short) %(objectname)", "refs/heads"), "\n") {
			name, commit, _ := strings.Cut(line, " ")
			refs.Branches = append(refs.Branches, git.Branch{Name: name, Commit: commit})
		}
		return refs, nil
	}
	return git.Refs{}, errors.New("no such repository")
}

func (w *fakeWorkspace) UpstreamFor(string) string                 { return "upstream" }
func (w *fakeWorkspace) CloneDir(string) (string, error)           { return w.clone, nil }
func (w *fakeWorkspace) Remote(string) (string, error)             { return "upstream", nil }
func (w *fakeWorkspace) PushSettings(string) proposal.PushSettings { return w.push }

func executor(t *testing.T) *proposal.Executor {
	return &proposal.Executor{Git: proposal.GitCLI{}, TempDir: t.TempDir()}
}

func branchOf(t *testing.T, p Plan, branch string) Branch {
	t.Helper()
	for _, b := range p.Branches {
		if b.Branch == branch {
			return b
		}
	}
	require.Failf(t, "no branch", "%s in %+v", branch, p.Branches)
	return Branch{}
}

var in = Input{Team: "orbs", Gero: "v9.9.9"}

func TestSyncWithoutAnExecutorOnlyPlansEachTarget(t *testing.T) {
	ws, core := newWorkspace(t)

	plan, err := Run(bg, ws, nil, in, nil)

	require.NoError(t, err)
	assert.Equal(t, "rancher/bro", plan.Project)
	assert.Equal(t, workflowsclone.ConfigBranch, plan.ConfigBranch)
	assert.Equal(t, core, plan.ConfigCommit)
	assert.Equal(t, core, plan.AutomationCore)
	require.Len(t, plan.Branches, 2)
	v9 := branchOf(t, plan, "release/v9.x")
	assert.Equal(t, StatusReady, v9.Status)
	assert.Equal(t, "v2.13", v9.Line)
	assert.Equal(t, runGit(t, ws.up, "rev-parse", "release/v9.x"), v9.Head)
	assert.Equal(t, []File{{Path: ".github/workflows/ci.yaml", Change: Added}, {Path: ".github/workflows/GERO.md", Change: Changed}}, v9.Files)
	assert.Equal(t, []string{".github/workflows/old.yaml"}, v9.Unrendered)
	require.NotNil(t, v9.Preview)
	assert.Equal(t, "[v9.x] Render workflows on v2.13", v9.Preview.Title)
	assert.Contains(t, v9.Preview.Body, "from `automation-core` at `"+core[:7]+"`")
	assert.Contains(t, v9.Preview.Body, "- `.github/workflows/ci.yaml` (added)")
	assert.Contains(t, v9.Preview.Body, "`.github/workflows/old.yaml`")
	assert.Contains(t, v9.Preview.Body, "source: workflows")
	assert.Contains(t, v9.Preview.CommitMessage, "- `.github/workflows/GERO.md` (changed)")
	assert.True(t, strings.HasSuffix(v9.Preview.CommitMessage, "Automation: gero ship\n"))
	assert.Nil(t, v9.Result, "nothing is done without an executor")
	main := branchOf(t, plan, "main")
	assert.Empty(t, main.Unrendered)
	assert.NotContains(t, main.Preview.Body, "No longer rendered")
}

func TestSyncCommitsTheRenderedFilesOnABranchAndLeavesTheRest(t *testing.T) {
	ws, core := newWorkspace(t)

	plan, err := Run(bg, ws, nil, Input{Team: "orbs", Target: "2.13", NoPush: true}, executor(t))

	require.NoError(t, err)
	v9 := branchOf(t, plan, "release/v9.x")
	require.NotNil(t, v9.Result)
	assert.Equal(t, proposal.ResultCommitted, v9.Result.Status, v9.Result.Error)
	require.Len(t, v9.Result.Commits, 1, "every file and the manifest in one commit")
	ci := runGit(t, ws.clone, "show", v9.Result.Branch+":.github/workflows/ci.yaml")
	assert.Contains(t, ci, "# Generated by gero from templates/ci.yaml.tmpl.")
	assert.Contains(t, ci, "ci.yaml@"+core+" # tracking automation-core\n")
	assert.Contains(t, ci, "actions/checkout@"+checkoutCommit+" # v6.0.2")
	assert.Contains(t, runGit(t, ws.clone, "show", v9.Result.Branch+":.github/workflows/GERO.md"), "| Branch | release/v9.x |")
	assert.Equal(t, "name: old", runGit(t, ws.clone, "show", v9.Result.Branch+":.github/workflows/old.yaml"), "a file no longer rendered is left")
	assert.Contains(t, runGit(t, ws.clone, "log", "-1", "--format=%B", v9.Result.Branch), "Automation: gero ship")
	assert.Equal(t, "main", current(t, ws.clone), "the engineer's checkout is untouched")
}

func TestSyncOfABranchThatHoldsWhatItRendersIsUpToDate(t *testing.T) {
	ws, _ := newWorkspace(t)
	first, err := Run(bg, ws, nil, Input{Team: "orbs", Target: "main", NoPush: true}, executor(t))
	require.NoError(t, err)
	made := branchOf(t, first, "main").Result.Branch
	runGit(t, ws.up, "fetch", "--quiet", ws.clone, made+":"+made)
	runGit(t, ws.up, "merge", "--quiet", "--ff-only", made)

	plan, err := Run(bg, ws, nil, Input{Team: "orbs", Target: "main"}, nil)

	require.NoError(t, err)
	main := branchOf(t, plan, "main")
	assert.Equal(t, StatusUpToDate, main.Status)
	assert.Empty(t, main.Files)
	assert.Nil(t, main.Preview)
}

func TestSyncOfOneTargetRendersOnlyIt(t *testing.T) {
	ws, _ := newWorkspace(t)

	plan, err := Run(bg, ws, nil, Input{Team: "orbs", Target: "release/v9.x"}, nil)

	require.NoError(t, err)
	require.Len(t, plan.Branches, 1)
	assert.Equal(t, "release/v9.x", plan.Branches[0].Branch)

	plan, err = Run(bg, ws, nil, Input{Team: "orbs", Project: "bro", Target: "v2.13"}, nil)
	require.NoError(t, err)
	require.Len(t, plan.Branches, 1, "a line, with its v, of a named project")
	assert.Equal(t, "release/v9.x", plan.Branches[0].Branch)

	_, err = Run(bg, ws, nil, Input{Team: "orbs", Project: "bro", Target: "2.99"}, nil)
	assert.ErrorContains(t, err, "2.99 is not a target line or branch")
}

func TestSyncOfALoneArgumentThatIsNoTargetSyncsThatProject(t *testing.T) {
	ws, _ := newWorkspace(t)

	plan, err := Run(bg, ws, nil, Input{Team: "orbs", Target: "rancher/bro"}, nil)

	require.NoError(t, err)
	assert.Equal(t, "rancher/bro", plan.Project)
	assert.Len(t, plan.Branches, 2, "every target of the project")

	ws.outside = true
	plan, err = Run(bg, ws, nil, Input{Team: "orbs", Target: "bro"}, nil)
	require.NoError(t, err, "outside a Project's repository")
	assert.Len(t, plan.Branches, 2)

	ws.outside = false
	_, err = Run(bg, ws, nil, Input{Team: "orbs", Target: "2.99"}, nil)
	assert.ErrorContains(t, err, "2.99 is not a target line or branch of bro, nor a project: the targets are main (v2.14), release/v9.x (v2.13)")
}

func TestSyncFromAConfigRefTheUpstreamLacksCallsTheBranchAndSaysSo(t *testing.T) {
	ws, _ := newWorkspace(t)
	runGit(t, ws.clone, "checkout", "--quiet", "-b", "wip", "upstream/automation-core")
	put(t, ws.clone, "templates/ci.yaml.tmpl", strings.Replace(ciTemplate, "name: CI", "name: CI from wip", 1))
	runGit(t, ws.clone, "commit", "--quiet", "-am", "wip")
	wip := runGit(t, ws.clone, "rev-parse", "HEAD")
	runGit(t, ws.clone, "checkout", "--quiet", "main")

	plan, err := Run(bg, ws, nil, Input{Team: "orbs", Target: "main", ConfigRef: "wip", NoPush: true}, executor(t))

	require.NoError(t, err)
	assert.Equal(t, "wip", plan.ConfigRef)
	assert.Equal(t, wip, plan.ConfigCommit)
	assert.Equal(t, workflowsclone.ConfigBranch, plan.AutomationCore)
	main := branchOf(t, plan, "main")
	assert.Contains(t, main.Preview.Body, "from `wip` at `"+wip[:7]+"`, which the upstream's `automation-core` does not hold: the files call the repo's own actions at `automation-core`, the branch")
	require.NotNil(t, main.Result)
	ci := runGit(t, ws.clone, "show", main.Result.Branch+":.github/workflows/ci.yaml")
	assert.Contains(t, ci, "name: CI from wip")
	assert.Contains(t, ci, "ci.yaml@automation-core\n")
}

func TestSyncRefusesAProjectTheTeamDoesNotOwn(t *testing.T) {
	ws, _ := newWorkspace(t)

	_, err := Run(bg, ws, nil, Input{Team: "other"}, nil)

	require.ErrorIs(t, err, ErrNotOwned)
	assert.ErrorContains(t, err, "bro")
}

// publishing is a run that pushes to the clone's upstream and opens the PRs,
// with the fake GitHub.
func publishing(t *testing.T) (*fakeWorkspace, *proposal.Executor, *proposaltest.FakeRemote, *proposaltest.Log) {
	t.Helper()
	ws, _ := newWorkspace(t)
	lg := &proposaltest.Log{}
	remote := &proposaltest.FakeRemote{Log: lg}
	ws.push = proposal.PushSettings{Upstream: "upstream"}
	ex := executor(t)
	ex.Publish = &proposal.Publisher{Git: proposal.GitCLI{}, Remote: remote}
	return ws, ex, remote, lg
}

func TestSyncOpensOnePRForEachBranchWithAMarker(t *testing.T) {
	ws, ex, _, lg := publishing(t)

	plan, err := Run(bg, ws, nil, Input{Team: "orbs", Refresh: proposal.RefreshOff}, ex)

	require.NoError(t, err)
	for _, branch := range []string{"main", "release/v9.x"} {
		res := branchOf(t, plan, branch).Result
		require.NotNil(t, res, branch)
		assert.Equal(t, proposal.ResultOpened, res.Status, res.Error)
		assert.Equal(t, res.Tip(), runGit(t, ws.up, "rev-parse", res.Branch), "the branch is on the remote")
	}
	assert.Equal(t, 2, lg.Count("create "))
	assert.True(t, lg.Has(`create rancher/bro head=`), lg.Calls)
	assert.True(t, lg.Has(`create rancher/bro head=`+branchOf(t, plan, "release/v9.x").Result.Branch+` base=release/v9.x title="[v9.x] Render workflows on v2.13"`), lg.Calls)
}

func TestSyncFindsItsOpenPRAgainAndMakesNothing(t *testing.T) {
	ws, ex, remote, lg := publishing(t)
	checked, err := Run(bg, ws, nil, Input{Team: "orbs", Target: "main"}, nil)
	require.NoError(t, err)
	fp := branchOf(t, checked, "main").fingerprint
	require.NotEmpty(t, fp)
	m := proposal.Marker{Source: Source, Consumer: "rancher/bro", Target: "main", Version: fp}
	remote.Open = pulls.Open{PRs: []pulls.PR{proposaltest.PR(77, "danpock", m.String())}}

	plan, err := Run(bg, ws, nil, Input{Team: "orbs", Target: "main", Refresh: proposal.RefreshOff}, ex)

	require.NoError(t, err)
	res := branchOf(t, plan, "main").Result
	require.NotNil(t, res)
	assert.Equal(t, proposal.ResultAlreadyOpen, res.Status)
	assert.Equal(t, 77, res.PR.Number)
	assert.False(t, lg.Has("create"))
}

func TestSyncDryRunLeavesNothingBehind(t *testing.T) {
	ws, _ := newWorkspace(t)
	ex := executor(t)

	plan, err := Run(bg, ws, nil, Input{Team: "orbs", Target: "main", NoPush: true, DryRun: true}, ex)

	require.NoError(t, err)
	main := branchOf(t, plan, "main")
	require.NotNil(t, main.Result)
	assert.Equal(t, proposal.ResultWouldCommit, main.Result.Status, main.Result.Error)
	assert.Empty(t, runGit(t, ws.clone, "branch", "--list", main.Preview.Branch))
	entries, err := os.ReadDir(ex.TempDir)
	require.NoError(t, err)
	assert.Empty(t, entries)
}
