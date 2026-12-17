package workflowsrender

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rancher/orbs-automation/internal/bundlestore"
	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/chain/chaintest"
	"github.com/rancher/orbs-automation/internal/gero/clicfg"
	"github.com/rancher/orbs-automation/internal/platform/git"
	"github.com/rancher/orbs-automation/internal/workspace"
)

var ctx = context.Background()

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
      k3s: '<% k3s:$k8sMin|replace:x=y %>'
      go: 'go<% goMinor %>'
  scan:
    runs-on: ubuntu-latest
    steps:
      - uses: <% action:actions/checkout@v6 %>
`

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(cmd.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v\n%s", args, out)
	return strings.TrimSpace(string(out))
}

func commitFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		path := filepath.Join(dir, rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	}
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "--quiet", "-m", "files")
}

// upstream is BRO's repository: main for v2.14, release/v9.x for v2.13, and an
// automation-core branch with gero.yaml and the template when withCore. main
// holds them too, for a repo with no automation-core branch.
func upstream(t *testing.T, withCore bool) (dir, coreCommit, mainCommit string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir = t.TempDir()
	gitIn(t, dir, "init", "--quiet", "--initial-branch=main")
	commitFiles(t, dir, map[string]string{"go.mod": "module x\n\ngo 1.26.1\n", "gero.yaml": geroYAML, "templates/ci.yaml.tmpl": ciTemplate})
	mainCommit = gitIn(t, dir, "rev-parse", "HEAD")
	gitIn(t, dir, "checkout", "--quiet", "-b", "release/v9.x")
	commitFiles(t, dir, map[string]string{"go.mod": "module x\n\ngo 1.25.3\n"})
	if withCore {
		gitIn(t, dir, "checkout", "--quiet", "--orphan", "automation-core")
		gitIn(t, dir, "rm", "-r", "--quiet", "--cached", ".")
		commitFiles(t, dir, map[string]string{"gero.yaml": geroYAML, "templates/ci.yaml.tmpl": strings.Replace(ciTemplate, "name: CI", "name: CI from core", 1)})
		coreCommit = gitIn(t, dir, "rev-parse", "HEAD")
	}
	gitIn(t, dir, "checkout", "--quiet", "main")
	return dir, coreCommit, mainCommit
}

// cloneOf clones up with up as the remote named upstream.
func cloneOf(t *testing.T, up string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "work")
	gitIn(t, t.TempDir(), "clone", "--quiet", "--origin", "upstream", up, dir)
	return dir
}

// fakeWorkspace is the graph, the host's refs, and the real repo config loader.
type fakeWorkspace struct {
	graph *chain.Graph
	refs  map[string]git.Refs
}

func (w fakeWorkspace) Chain() (*chain.Graph, error) { return w.graph, nil }

func (w fakeWorkspace) ConfigSource() (workspace.ConfigSource, error) {
	return workspace.ConfigSource{Dir: workspace.CentralConfigDir{Dir: "/home/someone/config", Source: "flag"}}, nil
}

func (w fakeWorkspace) Project(key string) (*chain.Project, error) {
	if key == "" {
		key = "bro"
	}
	if p := w.graph.Project(key); p != nil {
		return p, nil
	}
	return nil, fmt.Errorf("%q is %w", key, workspace.ErrUnknownProject) // as the workspace says it
}

func (w fakeWorkspace) RepoWorkflows(fsys fs.FS) (chain.Workflows, error) {
	return (&workspace.Workspace{}).RepoWorkflows(fsys)
}

func (w fakeWorkspace) UpstreamRefs(_ context.Context, slug string) (git.Refs, error) {
	refs, ok := w.refs[slug]
	if !ok {
		return git.Refs{}, errors.New("no such repository")
	}
	return refs, nil
}

func (w fakeWorkspace) UpstreamFor(string) string { return "upstream" }

func newWorkspace(t *testing.T, withCore bool) fakeWorkspace {
	t.Helper()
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
		chaintest.Doc("Project", "k3s", "", "  repo: {name: k3s-io/k3s, external: true}\n  branches: {layout: single}\n"),
		chaintest.Doc("Stream", "k3s-1-31", "{project: k3s}", "  scheme: semver\n  tagPattern: \"v1.31.*\"\n  universal: true\n"),
		chaintest.Doc("Stream", "k3s-1-32", "{project: k3s}", "  scheme: semver\n  tagPattern: \"v1.32.*\"\n  universal: true\n"),
	)
	broBranches := []git.Branch{{Name: "main"}, {Name: "release/v9.x"}}
	if withCore {
		broBranches = append(broBranches, git.Branch{Name: ConfigBranch})
	}
	return fakeWorkspace{graph: g, refs: map[string]git.Refs{
		"rancher/bro":      {Branches: broBranches},
		"k3s-io/k3s":       {Tags: []git.Tag{{Name: "v1.31.14+k3s1", Commit: "a"}, {Name: "v1.32.9+k3s1", Commit: "b"}}},
		"actions/checkout": {Tags: []git.Tag{{Name: "v6.0.2", Commit: checkoutCommit}}},
	}}
}

func TestRenderWritesTheLineBranchFilesFromAutomationCore(t *testing.T) {
	up, core, _ := upstream(t, true)
	dir := cloneOf(t, up)
	out := t.TempDir()

	res, err := render(ctx, newWorkspace(t, true), dir, nil, Options{Target: "2.13", Out: out, Gero: "v9.9.9"})

	require.NoError(t, err)
	assert.Equal(t, Result{
		Project: "bro", Line: "v2.13", Branch: "release/v9.x",
		ConfigBranch: ConfigBranch, ConfigCommit: core, AutomationCore: core, Out: out,
		Files: []string{".github/workflows/ci.yaml", ".github/workflows/GERO.md"},
	}, res)
	manifest, err := os.ReadFile(filepath.Join(out, ".github/workflows/GERO.md"))
	require.NoError(t, err)
	for _, w := range []string{"| gero | v9.9.9 |", "| Templates | gero.yaml of automation-core at `" + core + "` |", "| Central config | a local directory |", "`templates/ci.yaml.tmpl`"} {
		assert.Contains(t, string(manifest), w)
	}
	assert.NotContains(t, string(manifest), "/home/someone", "no local path")
	got, err := os.ReadFile(filepath.Join(out, ".github/workflows/ci.yaml"))
	require.NoError(t, err)
	assert.Equal(t, "# Generated by gero from templates/ci.yaml.tmpl.\n# Renovate PRs that update versions and pins here are allowed and expected.\n# Do not change the workflow's logic or structure here: change the template\n# and render it again.\n# See .github/workflows/GERO.md for what made it.\n"+`name: CI from core
jobs:
  ci:
    uses: rancher/bro/.github/workflows/ci.yaml@`+core+`
    with:
      k3s: 'v1.31.14+k3s1'
      go: 'go1.25'
  scan:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@`+checkoutCommit+` # v6.0.2
`, string(got))
}

func TestRenderWithNoOutWritesIntoTheClone(t *testing.T) {
	up, _, _ := upstream(t, true)
	dir := cloneOf(t, up)

	res, err := render(ctx, newWorkspace(t, true), dir, nil, Options{Target: "2.13"})

	require.NoError(t, err)
	assert.Equal(t, dir, res.Out)
	got, err := os.ReadFile(filepath.Join(dir, ".github/workflows/ci.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(got), "name: CI from core")
}

func TestRenderFromAConfigRefReadsThatCommitOfTheClone(t *testing.T) {
	up, core, _ := upstream(t, true)
	dir := cloneOf(t, up)
	gitIn(t, dir, "checkout", "--quiet", "-b", "wip", "upstream/automation-core")
	commitFiles(t, dir, map[string]string{"templates/ci.yaml.tmpl": strings.Replace(ciTemplate, "name: CI", "name: CI from wip", 1)})
	wip := gitIn(t, dir, "rev-parse", "HEAD")
	gitIn(t, dir, "checkout", "--quiet", "main")
	out := t.TempDir()

	res, err := render(ctx, newWorkspace(t, true), dir, nil, Options{Target: "2.13", ConfigRef: "wip", Out: out})

	require.NoError(t, err)
	assert.Equal(t, wip, res.ConfigCommit)
	assert.Equal(t, "wip", res.ConfigRef)
	assert.NotEqual(t, core, res.ConfigCommit)
	got, err := os.ReadFile(filepath.Join(out, ".github/workflows/ci.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(got), "name: CI from wip")
	assert.Equal(t, ConfigBranch, res.AutomationCore, "the upstream lacks wip")
	assert.Contains(t, string(got), "ci.yaml@automation-core\n")
	assert.NotContains(t, string(got), wip)
	assert.Contains(t, string(got), "go: 'go1.25'", "the target branch is still the upstream's")
	manifest, err := os.ReadFile(filepath.Join(out, ".github/workflows/GERO.md"))
	require.NoError(t, err)
	assert.Contains(t, string(manifest), "| Templates | gero.yaml of wip at `"+wip+"` |")
}

func TestRenderFromAConfigRefTheUpstreamHoldsPinsItsCommit(t *testing.T) {
	up, older, _ := upstream(t, true)
	gitIn(t, up, "checkout", "--quiet", "automation-core")
	commitFiles(t, up, map[string]string{"README.md": "newer\n"})
	gitIn(t, up, "checkout", "--quiet", "main")
	dir := cloneOf(t, up)
	out := t.TempDir()

	res, err := render(ctx, newWorkspace(t, true), dir, nil, Options{Target: "2.13", ConfigRef: older, Out: out})

	require.NoError(t, err)
	assert.Equal(t, older, res.ConfigCommit)
	assert.Equal(t, older, res.AutomationCore)
	got, err := os.ReadFile(filepath.Join(out, ".github/workflows/ci.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(got), "ci.yaml@"+older+"\n")
}

func TestTheManifestNamesTheCentralConfigWithNoLocalPath(t *testing.T) {
	tests := map[string]struct {
		src  workspace.ConfigSource
		want string
	}{
		"a directory":          {workspace.ConfigSource{Dir: workspace.CentralConfigDir{Dir: "/home/someone/config"}}, "a local directory"},
		"a release":            {workspace.ConfigSource{Bundle: &bundlestore.Source{Tag: "v2026.12.3"}}, "bundle v2026.12.3"},
		"the one built in":     {workspace.ConfigSource{Bundle: &bundlestore.Source{Tag: "v2026.12.3", Embedded: true}}, "bundle v2026.12.3, built into gero"},
		"a file given by hand": {workspace.ConfigSource{Bundle: &bundlestore.Source{Tag: "v2026.12.3", File: "/home/someone/b.tar"}}, "bundle v2026.12.3, from a file"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tt.want, centralConfig(tt.src))
		})
	}
}

func TestRenderFromAConfigRefNeedsNoConfigBranchUpstream(t *testing.T) {
	up, _, mainCommit := upstream(t, false)
	dir := cloneOf(t, up)
	commitFiles(t, dir, map[string]string{"templates/ci.yaml.tmpl": strings.Replace(ciTemplate, "name: CI", "name: CI from head", 1)})
	out := t.TempDir()

	res, err := render(ctx, newWorkspace(t, false), dir, nil, Options{Target: "main", ConfigRef: "HEAD", Out: out})

	require.NoError(t, err)
	assert.Equal(t, gitIn(t, dir, "rev-parse", "HEAD"), res.ConfigCommit)
	assert.NotEqual(t, mainCommit, res.ConfigCommit)
	assert.Equal(t, "main", res.AutomationCore, "the default branch, as the upstream has no automation-core")
	got, err := os.ReadFile(filepath.Join(out, ".github/workflows/ci.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(got), "name: CI from head")
	assert.Contains(t, string(got), "ci.yaml@main\n")
}

func TestRenderFromAConfigRefTheCloneLacksIsAnError(t *testing.T) {
	up, _, _ := upstream(t, true)
	dir := cloneOf(t, up)

	_, err := render(ctx, newWorkspace(t, true), dir, nil, Options{Target: "main", ConfigRef: "nope", Out: t.TempDir()})

	require.Error(t, err)
	assert.Contains(t, err.Error(), `"nope" is not a commit of the clone`)
}

func TestReportOfAConfigRefWarnsTheFilesAreForComparing(t *testing.T) {
	res := Result{Project: "bro", Line: "v2.13", Branch: "release/v9.x", ConfigBranch: "wip", ConfigRef: "wip", ConfigCommit: "c0ffee0123456789", AutomationCore: ConfigBranch, Out: "/tmp/out", Files: []string{".github/workflows/ci.yaml"}}

	var text bytes.Buffer
	require.NoError(t, report(&text, clicfg.OutputText, res))

	assert.Contains(t, text.String(), "from wip at c0ffee0")
	assert.Contains(t, text.String(), "warning: the config was read from wip, which the upstream's automation-core does not hold: the files call the repo's own actions at automation-core, the branch, so they are for comparing, not for committing")
}

func TestReportOfAConfigRefTheUpstreamHoldsHasNoWarning(t *testing.T) {
	res := Result{Project: "bro", Line: "v2.13", Branch: "release/v9.x", ConfigBranch: "c0ffee0", ConfigRef: "c0ffee0", ConfigCommit: "c0ffee0123456789", AutomationCore: "c0ffee0123456789", Out: "/tmp/out", Files: []string{".github/workflows/ci.yaml"}}

	var text bytes.Buffer
	require.NoError(t, report(&text, clicfg.OutputText, res))

	assert.NotContains(t, text.String(), "warning")
}

func TestRenderOfARepoWithNoAutomationCoreReadsItsDefaultBranch(t *testing.T) {
	up, _, mainCommit := upstream(t, false)
	out := t.TempDir()

	res, err := render(ctx, newWorkspace(t, false), cloneOf(t, up), nil, Options{Target: "main", Out: out})

	require.NoError(t, err)
	assert.Equal(t, "main", res.ConfigBranch)
	assert.Equal(t, mainCommit, res.ConfigCommit)
	assert.Equal(t, "v2.14", res.Line)
	got, err := os.ReadFile(filepath.Join(out, ".github/workflows/ci.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(got), "name: CI\n")
	assert.Contains(t, string(got), "k3s: 'v1.32.9+k3s1'")
	assert.Contains(t, string(got), "go: 'go1.26'")
}

func TestRenderNeedsOneTargetItKnows(t *testing.T) {
	up, _, _ := upstream(t, true)
	dir := cloneOf(t, up)
	tests := map[string]struct {
		opts Options
		want []string
	}{
		"no target":          {Options{Out: t.TempDir()}, []string{"<line>", "main", "release/v9.x"}},
		"a branch it lacks":  {Options{Target: "release/v1.x", Out: t.TempDir()}, []string{"release/v1.x is not a target line or branch", "main", "release/v9.x"}},
		"a line it lacks":    {Options{Target: "v2.9", Out: t.TempDir()}, []string{"v2.9 is not a target line or branch", "v2.13"}},
		"an unknown project": {Options{Project: "nope", Target: "v2.13", Out: t.TempDir()}, []string{"nope"}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := render(ctx, newWorkspace(t, true), dir, nil, tt.opts)

			require.Error(t, err)
			for _, w := range tt.want {
				assert.Contains(t, err.Error(), w)
			}
		})
	}
}

func TestReportSaysWhatWasWritten(t *testing.T) {
	res := Result{Project: "bro", Line: "v2.13", Branch: "release/v9.x", ConfigBranch: ConfigBranch, ConfigCommit: "c0ffee0123456789", AutomationCore: "c0ffee0123456789", Out: "/tmp/out", Files: []string{".github/workflows/ci.yaml", ".github/workflows/release.yaml"}}

	var text bytes.Buffer
	require.NoError(t, report(&text, clicfg.OutputText, res))
	for _, w := range []string{"release/v9.x", "v2.13", "automation-core", "c0ffee0", "/tmp/out", ".github/workflows/ci.yaml", ".github/workflows/release.yaml"} {
		assert.Contains(t, text.String(), w)
	}

	var doc bytes.Buffer
	require.NoError(t, report(&doc, clicfg.OutputJSON, res))
	var back Result
	require.NoError(t, json.Unmarshal(doc.Bytes(), &back))
	assert.Equal(t, res, back)

	assert.Error(t, report(&doc, "yaml", res))
}
