package repostatus

import (
	"context"
	"testing"

	"github.com/rancher/orbs-automation/internal/chain/chaintest"
	"github.com/rancher/orbs-automation/internal/platform/git"
	"github.com/rancher/orbs-automation/internal/ship"
	"github.com/rancher/orbs-automation/internal/workspace"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// assetsWorkspace is rancher-assets: one branch, its lines listed and its stages
// in CalVer tags.
func assetsWorkspace(t *testing.T) *fakeWorkspace {
	t.Helper()
	return &fakeWorkspace{
		t: t,
		docs: []string{
			chaintest.Lines("v2.16", "v2.15"),
			chaintest.Doc("Project", "rancher-assets", "", "  repo: {name: rancher/rancher-assets, managedBy: release-team}\n"),
			chaintest.Doc("Stream", "rancher-assets", "{project: rancher-assets}", "  scheme: calverLineStage\n  requiresPrerelease: true\n  lines: [{line: v2.16}, {line: v2.15}]\n"),
		},
		current: "rancher/rancher-assets",
		paths:   map[string]workspace.RepoPath{"rancher/rancher-assets": {Path: "/src/assets", Source: workspace.PathCwd}},
		tags: []git.Tag{
			tag("v2.16-20261030T1111Z-dev"), tag("v2.16-20261101T0900Z-dev"), tag("v2.16-20261029T0000Z"),
			tag("v2.15-20260915T1243Z"), tag("v2.15-20260915T1243Z-dev"), tag("v2.14-20260401T1000Z"), tag("main-abc1234"),
		},
		branches: []git.Branch{{Name: "main", Commit: "sha-head-main"}},
	}
}

func TestStatusOfAProjectWithItsLinesInTagsHasARowForEachLineOnItsOneBranch(t *testing.T) {
	got, err := gather(context.Background(), assetsWorkspace(t), opener(nil, assert.AnError), nil)

	require.NoError(t, err)
	require.Len(t, got.Targets, 2, "the lines it lists, and not v2.14, which has a tag")
	v216, v215 := got.Targets[0], got.Targets[1]
	assert.Equal(t, "v2.16", v216.Line)
	assert.Equal(t, "main", v216.Branch)
	assert.True(t, v216.IsDefaultBranch)
	assert.Equal(t, "sha-head-main", v216.Head)
	assert.Equal(t, "v2.15", v215.Line)
	assert.Equal(t, "main", v215.Branch)
}

func TestStatusOfAProjectWithItsLinesInTagsShowsTheNewestReleaseAndDevTagOfEachLine(t *testing.T) {
	got, err := gather(context.Background(), assetsWorkspace(t), opener(nil, assert.AnError), nil)
	require.NoError(t, err)

	v216, v215 := got.Targets[0], got.Targets[1]
	assert.Equal(t, info("v2.16-20261029T0000Z"), v216.LatestStable, "the release stage is the stable one")
	assert.Equal(t, info("v2.16-20261101T0900Z-dev"), v216.LatestPrerelease, "a dev tag newer than it")
	assert.Equal(t, info("v2.15-20260915T1243Z"), v215.LatestStable)
	assert.Nil(t, v215.LatestPrerelease, "its dev tag is the same commit as the release")
}

func TestStatusOfAProjectWithItsLinesInTagsHasNoStateAndNoNextTag(t *testing.T) {
	got, err := gather(context.Background(), assetsWorkspace(t), opener(nil, assert.AnError), nil)
	require.NoError(t, err)

	for _, target := range got.Targets {
		assert.Empty(t, target.State, "a tag a person makes has a next one; these are made by CI")
		assert.Empty(t, target.Next)
	}
}

// chartsWorkspace is rancher-charts: a branch for each stage of each line, and a stream
// whose scheme is not built, so its releases cannot be listed.
func chartsWorkspace(t *testing.T) *fakeWorkspace {
	t.Helper()
	return &fakeWorkspace{
		t: t,
		docs: []string{
			chaintest.Lines("v2.15"),
			chaintest.Doc("Project", "rancher-charts", "", "  repo: {name: rancher/charts, managedBy: release-team}\n  branches:\n    layout: perLine\n    stages: [dev, stable]\n    lines:\n      - {line: v2.15, branch: {dev: dev-v2.15, stable: release-v2.15}}\n"),
			chaintest.Doc("Stream", "rancher-charts", "{project: rancher-charts}", "  scheme: chartVersion\n  lines: [{line: v2.15, floor: 110}]\n"),
		},
		current:  "rancher/charts",
		paths:    map[string]workspace.RepoPath{"rancher/charts": {Path: "/src/charts", Source: workspace.PathCwd}},
		branches: []git.Branch{{Name: "dev-v2.15", Commit: "sha-dev"}, {Name: "release-v2.15", Commit: "sha-rel"}},
	}
}

func TestStatusShowsTheBranchHeadsOfAProjectWhoseSchemeIsNotBuilt(t *testing.T) {
	got, err := gather(context.Background(), chartsWorkspace(t), opener(nil, assert.AnError), nil)

	require.NoError(t, err)
	require.Len(t, got.Targets, 2)
	assert.Equal(t, "dev-v2.15", got.Targets[0].Branch)
	assert.Equal(t, "sha-dev", got.Targets[0].Head, "the head is the host's fact, whatever the scheme")
	assert.Equal(t, 110, got.Targets[0].Floor, "a chart's line gives its floor")
	assert.Empty(t, got.Targets[0].Series)
	assert.Equal(t, "sha-rel", got.Targets[1].Head)
	assert.Nil(t, got.Targets[0].LatestStable, "its releases cannot be listed yet")
	assert.Empty(t, got.Targets[0].State)
}

func TestRenderTextHasAFollowsSectionForTheBranchesAProjectNames(t *testing.T) {
	st := Status{
		Slug:    "rancher/rancher",
		Targets: []Target{{Line: "v2.15", Branch: "release/v2.15", Head: "sha-r215"}},
		Follows: []ship.Followed{{Producer: "rancher/charts", Name: "rancher-charts", Targets: []ship.Follow{
			{Line: "v2.15", Branch: "release/v2.15", Head: "sha-r215", Holding: "rancher-follows-charts-branch", Held: "dev-v2.15", HeldLine: "v2.15", HeldStage: "dev", HeldHead: "sha-c215", Status: ship.FollowCurrent},
			{Line: "v2.14", Branch: "release/v2.14", Head: "sha-r214", Holding: "rancher-follows-charts-branch", Held: "dev-v2.15", HeldLine: "v2.15", HeldStage: "dev", HeldHead: "sha-c215", Status: ship.FollowOtherLine},
			{Line: "v2.13", Branch: "release/v2.13", Head: "sha-r213", Holding: "rancher-follows-charts-branch", Error: "read package/Dockerfile: no such key"},
		}}},
	}

	out := renderText(st, nil)

	assert.Contains(t, out, "Follows: rancher-charts (rancher/charts)")
	assert.Contains(t, out, "dev-v2.15 (dev)")
	assert.Contains(t, out, "sha-c21", "the head of the branch it names")
	assert.Contains(t, out, "current")
	assert.Contains(t, out, "other line: v2.15")
	assert.Contains(t, out, "unreadable: read package/Dockerfile: no such key")
}
