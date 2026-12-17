package workflows

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rancher/orbs-automation/internal/apis/lines"
	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/chain/chaintest"
)

var (
	ctx = context.Background()
	now = time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
)

const (
	coreCommit = "c0ffee0000000000000000000000000000000001"
	checkout   = "1111111111111111111111111111111111111111"
	publish    = "2222222222222222222222222222222222222222"
)

// graph is a project like BRO: a branch for each line, the newest on main, and
// v2.12 past its end of life at now.
func graph(t *testing.T) *chain.Graph {
	t.Helper()
	return chaintest.Load(t,
		chaintest.Doc("Project", "bro", "", `  repo: {name: rancher/backup-restore-operator, managedBy: orbs}
  branches:
    layout: perLine
    lines:
      - {line: v2.15}
      - {line: v2.14, branch: release/v10.x}
      - {line: v2.13, branch: release/v9.x}
      - {line: v2.12, branch: release/v8.x}
`),
		chaintest.Doc("Stream", "bro", "{project: bro}", `  scheme: semver
  lines:
    - {line: v2.15, series: "11.x"}
    - {line: v2.14, series: "10.x"}
    - {line: v2.13, series: "9.x"}
    - {line: v2.12, series: "8.x"}
`),
		chaintest.Doc("RancherLines", "rancher", "", `  lines:
    - id: v2.15
      kubernetes: {min: "1.33", max: "1.35"}
    - id: v2.14
      kubernetes: {min: "1.32", max: "1.34"}
    - id: v2.13
      dates: {ga: 2025-11-01, eol: 2027-06-01}
      kubernetes: {min: "1.31", max: "1.33"}
    - id: v2.12
      dates: {ga: 2025-01-01, eol: 2026-06-01}
      kubernetes: {min: "1.30", max: "1.32"}
`),
	)
}

// fakeClone is the files of each revision.
type fakeClone map[string]map[string]string

func (c fakeClone) ReadFile(_ context.Context, rev, path string) ([]byte, error) {
	data, ok := c[rev][path]
	if !ok {
		return nil, fmt.Errorf("%s at %s: %w", path, rev, fs.ErrNotExist)
	}
	return []byte(data), nil
}

// fakeResolver answers from maps and counts what it is asked.
type fakeResolver struct {
	k3s     map[string]string
	actions map[string]Pin // by repo@accepts
	gero    string
	goPatch map[string]string
	asked   map[string]int
}

func newResolver() *fakeResolver {
	return &fakeResolver{
		k3s: map[string]string{"1.31": "v1.31.14+k3s1", "1.33": "v1.33.9+k3s2"},
		actions: map[string]Pin{
			"actions/checkout@v6":            {Commit: checkout, Version: "v6.0.2"},
			"rancher/ecm-distro-tools@v0.77": {Commit: publish, Version: "v0.77.1"},
		},
		gero:    "v0.4.1",
		goPatch: map[string]string{"1.26": "go1.26.2"},
		asked:   map[string]int{},
	}
}

func (r *fakeResolver) K3s(_ context.Context, minor string) (string, error) {
	r.asked["k3s "+minor]++
	if v, ok := r.k3s[minor]; ok {
		return v, nil
	}
	return "", fmt.Errorf("no k3s release of %s", minor)
}

func (r *fakeResolver) Action(_ context.Context, repo, accepts string) (Pin, error) {
	r.asked["action "+repo+"@"+accepts]++
	if p, ok := r.actions[repo+"@"+accepts]; ok {
		return p, nil
	}
	return Pin{}, fmt.Errorf("no release of %s for %s", repo, accepts)
}

func (r *fakeResolver) Gero(context.Context) (string, error) {
	r.asked["gero"]++
	return r.gero, nil
}

func (r *fakeResolver) GoPatch(_ context.Context, minor string) (string, error) {
	r.asked["go "+minor]++
	if v, ok := r.goPatch[minor]; ok {
		return v, nil
	}
	return "", fmt.Errorf("no patch of go %s", minor)
}

func input(t *testing.T, entries ...chain.Workflow) Input {
	t.Helper()
	g := graph(t)
	return Input{
		Project:      g.Project("bro"),
		Line:         g.Line,
		Workflows:    chain.Workflows{Name: "bro", Entries: entries},
		ConfigRev:    "upstream/automation-core",
		ConfigCommit: coreCommit,
		BranchRev:    func(branch string) string { return "upstream/" + branch },
	}
}

func clone(templates map[string]string, goMods map[string]string) fakeClone {
	c := fakeClone{"upstream/automation-core": templates}
	for branch, goMod := range goMods {
		c["upstream/"+branch] = map[string]string{"go.mod": goMod}
	}
	return c
}

var v9 = Target{Line: "v2.13", Branch: "release/v9.x"}

func TestTargetsAreTheBranchesOfLinesNotPastTheirEnd(t *testing.T) {
	g := graph(t)

	got, err := Targets(g.Project("bro"), g.Line, now)

	require.NoError(t, err)
	assert.Equal(t, []Target{
		{Line: "v2.15", Branch: "main"},
		{Line: "v2.14", Branch: "release/v10.x"},
		{Line: "v2.13", Branch: "release/v9.x"},
	}, got)
}

func TestTargetsOfAProjectWithOneBranchIsAnError(t *testing.T) {
	g := chaintest.Load(t, chaintest.Doc("Project", "one", "", "  repo: {name: rancher/one, managedBy: orbs}\n  branches: {layout: single}\n"))

	_, err := Targets(g.Project("one"), g.Line, now)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "branch for each line")
}

func TestRenderFillsEveryNameForTheTarget(t *testing.T) {
	tmpl := `project: <% project %>
repo: <% repo %>
line: <% line %>
branch: <% branch %>
series: '<% series %>'
major: '<% major %>'
k8s: '<% k8sMin %>-<% k8sMax %>'
go: '<% goToolchain %> <% goMinor %>'
core: <% automationCore %>
gero: <% geroVersion %>
k3s: '["<% k8sMin|k3s %>", "<% k8sMax|k3s %>"]'
`
	c := clone(map[string]string{"templates/all.yaml.tmpl": tmpl}, map[string]string{"release/v9.x": "module x\n\ngo 1.25.3\n"})
	res := newResolver()

	files, err := Render(ctx, c, res, input(t, chain.Workflow{Template: "templates/all.yaml.tmpl", Path: ".github/workflows/all.yaml"}), v9)

	require.NoError(t, err)
	require.Len(t, files, 1)
	assert.Equal(t, ".github/workflows/all.yaml", files[0].Path)
	assert.Equal(t, "templates/all.yaml.tmpl", files[0].Template)
	assert.Equal(t, `project: bro
repo: rancher/backup-restore-operator
line: v2.13
branch: release/v9.x
series: '9.x'
major: '9'
k8s: '1.31-1.33'
go: 'go1.25.3 1.25'
core: `+coreCommit+`
gero: v0.4.1
k3s: '["v1.31.14+k3s1", "v1.33.9+k3s2"]'
`, string(files[0].Content))
}

func TestGoComesFromTheTargetBranchGoMod(t *testing.T) {
	tests := map[string]struct{ goMod, toolchain, minor string }{
		"a go line with a patch":            {"module x\n\ngo 1.25.3\n", "go1.25.3", "1.25"},
		"a toolchain line, which wins":      {"module x\n\ngo 1.25.0\n\ntoolchain go1.25.7\n", "go1.25.7", "1.25"},
		"a go line with a minor, resolved":  {"module x\n\ngo 1.26\n", "go1.26.2", "1.26"},
		"a toolchain of a newer minor wins": {"module x\n\ngo 1.25\n\ntoolchain go1.26.1\n", "go1.26.1", "1.26"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			c := clone(map[string]string{"t.tmpl": "go: '<% goToolchain %>'\nminor: '<% goMinor %>'\n"}, map[string]string{"release/v9.x": tt.goMod})

			files, err := Render(ctx, c, newResolver(), input(t, chain.Workflow{Template: "t.tmpl", Path: "w.yaml"}), v9)

			require.NoError(t, err)
			require.Len(t, files, 1)
			assert.Equal(t, "go: '"+tt.toolchain+"'\nminor: '"+tt.minor+"'\n", string(files[0].Content))
		})
	}
}

func TestAValueIsResolvedOnlyWhenATemplateReadsIt(t *testing.T) {
	c := clone(map[string]string{"t.tmpl": "line: <% line %>\n"}, nil) // no go.mod either
	res := newResolver()

	files, err := Render(ctx, c, res, input(t, chain.Workflow{Template: "t.tmpl", Path: "w.yaml"}), v9)

	require.NoError(t, err)
	require.Len(t, files, 1)
	assert.Equal(t, "line: v2.13\n", string(files[0].Content))
	assert.Empty(t, res.asked)
}

func TestEveryUsesLineIsPinnedButTheRepoOwnAndLocalOnes(t *testing.T) {
	tmpl := `jobs:
  ci:
    uses: rancher/backup-restore-operator/.github/workflows/ci.yaml@<% automationCore %>
  build:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v6
      - name: publish
        uses: "rancher/ecm-distro-tools/actions/publish-image@v0.77" # was v0.77.0
      - uses: ./actions/local
      - uses: docker://alpine:3
`
	c := clone(map[string]string{"t.tmpl": tmpl}, nil)
	res := newResolver()

	files, err := Render(ctx, c, res, input(t, chain.Workflow{Template: "t.tmpl", Path: "w.yaml"}), v9)

	require.NoError(t, err)
	require.Len(t, files, 1)
	assert.Equal(t, `jobs:
  ci:
    uses: rancher/backup-restore-operator/.github/workflows/ci.yaml@`+coreCommit+`
  build:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@`+checkout+` # v6.0.2
      - name: publish
        uses: rancher/ecm-distro-tools/actions/publish-image@`+publish+` # v0.77.1
      - uses: ./actions/local
      - uses: docker://alpine:3
`, string(files[0].Content))
	assert.Equal(t, map[string]int{"action actions/checkout@v6": 1, "action rancher/ecm-distro-tools@v0.77": 1}, res.asked)
}

func TestALineGetsOnlyTheWorkflowsWhoseLinesHoldIt(t *testing.T) {
	c := clone(map[string]string{"new.tmpl": "new: 1\n", "old.tmpl": "old: 1\n", "all.tmpl": "all: 1\n"}, nil)
	in := input(t,
		chain.Workflow{Template: "all.tmpl", Path: "all.yaml"},
		chain.Workflow{Template: "new.tmpl", Path: "r.yaml", Lines: lines.Range{Since: "v2.14"}},
		chain.Workflow{Template: "old.tmpl", Path: "r.yaml", Lines: lines.Range{Until: "v2.13"}},
	)

	files, err := Render(ctx, c, newResolver(), in, v9)

	require.NoError(t, err)
	require.Len(t, files, 2)
	assert.Equal(t, "all: 1\n", string(files[0].Content))
	assert.Equal(t, "old: 1\n", string(files[1].Content))
}

func TestRenderErrorsNameTheTemplate(t *testing.T) {
	tests := []struct {
		name, tmpl string
		goMod      string
		want       []string
	}{
		{"a name a template cannot read", "x: <% tag %>\n", "", []string{"tag"}},
		{"a placeholder that does not parse", "x: <% line\n", "", []string{"unclosed"}},
		{"a lookup that fails", "x: <% k8sMax|k3s %>\n", "", []string{"1.33", "no k3s release"}},
		{"an action with no release", "steps:\n  - uses: actions/nope@v1\n", "", []string{"actions/nope", "v1"}},
		{"a file that is not YAML", "x: [<% line %>\n", "", []string{"YAML"}},
		{"Go read on a branch with no go.mod", "x: <% goMinor %>\n", "", []string{"go.mod"}},
		{"Go read from a go.mod with no go line", "x: <% goMinor %>\n", "module x\n", []string{"go.mod", "go line"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			goMods := map[string]string{}
			if tt.goMod != "" {
				goMods["release/v9.x"] = tt.goMod
			}
			res := newResolver()
			delete(res.k3s, "1.33")

			_, err := Render(ctx, clone(map[string]string{"bad.tmpl": tt.tmpl}, goMods), res, input(t, chain.Workflow{Template: "bad.tmpl", Path: "w.yaml"}), v9)

			require.Error(t, err)
			assert.Contains(t, err.Error(), "bad.tmpl")
			for _, w := range tt.want {
				assert.Contains(t, err.Error(), w)
			}
		})
	}
}

func TestAMissingTemplateIsAnError(t *testing.T) {
	_, err := Render(ctx, clone(map[string]string{}, nil), newResolver(), input(t, chain.Workflow{Template: "gone.tmpl", Path: "w.yaml"}), v9)

	require.ErrorIs(t, err, fs.ErrNotExist)
	assert.Contains(t, err.Error(), "gone.tmpl")
}

func TestALineWithNoKubernetesRangeCannotFillIt(t *testing.T) {
	in := input(t, chain.Workflow{Template: "t.tmpl", Path: "w.yaml"})
	in.Line = func(string) (lines.Line, bool) { return lines.Line{}, false }

	_, err := Render(ctx, clone(map[string]string{"t.tmpl": "x: '<% k8sMin %>'\n"}, nil), newResolver(), in, v9)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "k8sMin")
	assert.Contains(t, err.Error(), "v2.13")
	assert.False(t, errors.Is(err, fs.ErrNotExist))
	assert.True(t, strings.Contains(err.Error(), "Kubernetes"))
}
