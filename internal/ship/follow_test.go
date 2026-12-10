package ship

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/rancher/orbs-automation/internal/bump"
	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/chain/chaintest"
	"github.com/rancher/orbs-automation/internal/platform/git"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// followWorkspace serves a holder and a producer it follows by branch, from the
// host's refs and files, which are fields.
type followWorkspace struct {
	graph *chain.Graph
	refs  map[string]git.Refs
	files map[string]string // "slug@ref:path"
}

func (w followWorkspace) Project(key string) (*chain.Project, error) {
	if p := w.graph.Project(key); p != nil {
		return p, nil
	}
	return nil, fmt.Errorf("no project %s", key)
}
func (w followWorkspace) Bump() (*bump.Engine, error) { return nil, errors.New("not needed") }
func (w followWorkspace) UpstreamRefs(_ context.Context, slug string) (git.Refs, error) {
	return w.refs[slug], nil
}
func (w followWorkspace) UpstreamFile(_ context.Context, slug, ref, path string) ([]byte, error) {
	data, ok := w.files[slug+"@"+ref+":"+path]
	if !ok {
		return nil, fmt.Errorf("no %s at %s", path, ref)
	}
	return []byte(data), nil
}

// followFixture is a holder with a branch for each line, whose Dockerfile names the branch of
// a producer that has a pair of branches for each line, for the lines up to v2.15.
func followFixture(t *testing.T) followWorkspace {
	t.Helper()
	g := chaintest.Load(t,
		chaintest.Lines("v2.16", "v2.15", "v2.14"),
		chaintest.Doc("Project", "rancher", "", "  repo: {name: rancher/rancher, managedBy: shared}\n  branches:\n    layout: perLine\n    lines:\n      - {line: v2.16, branch: release/v2.16}\n      - {line: v2.15, branch: release/v2.15}\n      - {line: v2.14, branch: release/v2.14}\n"),
		chaintest.Doc("Project", "rancher-charts", "", "  repo: {name: rancher/charts, managedBy: release-team}\n  branches:\n    layout: perLine\n    stages: [dev, stable]\n    lines:\n      - {line: v2.16, branch: {dev: dev-v2.16, stable: release-v2.16}}\n      - {line: v2.15, branch: {dev: dev-v2.15, stable: release-v2.15}}\n      - {line: v2.14, branch: {dev: dev-v2.14, stable: release-v2.14}}\n"),
		chaintest.Doc("Holding", "rancher-follows-charts-branch", "{project: rancher, from: rancher-charts}", "  at: {file: package/Dockerfile, key: CHART_DEFAULT_BRANCH, format: dockerfile}\n  holds: {kind: branch, lines: {until: v2.15}}\n"),
	)
	return followWorkspace{
		graph: g,
		refs: map[string]git.Refs{
			"rancher/rancher": {Branches: []git.Branch{{Name: "release/v2.16", Commit: "sha-r216"}, {Name: "release/v2.15", Commit: "sha-r215"}, {Name: "release/v2.14", Commit: "sha-r214"}}},
			"rancher/charts":  {Branches: []git.Branch{{Name: "dev-v2.15", Commit: "sha-c215"}, {Name: "dev-v2.14", Commit: "sha-c214"}, {Name: "release-v2.15", Commit: "sha-cr215"}}},
		},
		files: map[string]string{
			"rancher/rancher@sha-r215:package/Dockerfile": "FROM x\nARG CHART_DEFAULT_BRANCH=dev-v2.15\n",
			"rancher/rancher@sha-r214:package/Dockerfile": "FROM x\nARG CHART_DEFAULT_BRANCH=dev-v2.15\n",
		},
	}
}

func followsOf(t *testing.T, w followWorkspace) []Followed {
	t.Helper()
	holder, err := w.Project("rancher")
	require.NoError(t, err)
	got, err := Follows(context.Background(), w, holder)
	require.NoError(t, err)
	return got
}

func TestFollowsAreTheBranchesAHolderNamesOfTheProjectItFollows(t *testing.T) {
	got := followsOf(t, followFixture(t))

	require.Len(t, got, 1)
	assert.Equal(t, "rancher/charts", got[0].Producer)
	assert.Equal(t, "rancher-charts", got[0].Name)
	assert.Empty(t, got[0].Error)
	require.Len(t, got[0].Targets, 2, "the lines the holding is for, and not v2.16")

	v215 := got[0].Targets[0]
	assert.Equal(t, Follow{
		Line: "v2.15", Branch: "release/v2.15", Head: "sha-r215", Holding: "rancher-follows-charts-branch", File: "package/Dockerfile",
		Held: "dev-v2.15", HeldLine: "v2.15", HeldStage: "dev", HeldHead: "sha-c215", Status: FollowCurrent,
	}, v215)
}

func TestFollowsABranchOfAnotherLineIsSaidSo(t *testing.T) {
	got := followsOf(t, followFixture(t))

	require.Len(t, got, 1)
	v214 := got[0].Targets[1]
	assert.Equal(t, "v2.14", v214.Line)
	assert.Equal(t, "dev-v2.15", v214.Held)
	assert.Equal(t, "v2.15", v214.HeldLine)
	assert.Equal(t, FollowOtherLine, v214.Status, "v2.14 follows the branch of v2.15")
}

func TestFollowsABranchTheProducerDoesNotKnowIsSaidSo(t *testing.T) {
	w := followFixture(t)
	w.files["rancher/rancher@sha-r215:package/Dockerfile"] = "ARG CHART_DEFAULT_BRANCH=staging\n"

	got := followsOf(t, w)

	require.Len(t, got, 1)
	v215 := got[0].Targets[0]
	assert.Equal(t, "staging", v215.Held)
	assert.Empty(t, v215.HeldLine)
	assert.Equal(t, FollowUnknownBranch, v215.Status)
}

func TestFollowsABranchThatCannotBeReadIsAnErrorOfItsOwn(t *testing.T) {
	w := followFixture(t)
	delete(w.files, "rancher/rancher@sha-r214:package/Dockerfile")

	got := followsOf(t, w)

	require.Len(t, got, 1)
	require.Len(t, got[0].Targets, 2)
	assert.NotEmpty(t, got[0].Targets[1].Error)
	assert.Equal(t, FollowCurrent, got[0].Targets[0].Status, "the other branch is read all the same")
}

func TestFollowsOfAProjectThatFollowsNothingAreNone(t *testing.T) {
	w := followFixture(t)
	charts, err := w.Project("rancher-charts")
	require.NoError(t, err)

	got, err := Follows(context.Background(), w, charts)

	require.NoError(t, err)
	assert.Empty(t, got)
}
