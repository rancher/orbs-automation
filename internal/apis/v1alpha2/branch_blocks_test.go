package v1alpha2

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// chartsBlocks is charts as two blocks: a branch pair for each line up to v2.15,
// and one pair shared by every line from v2.16.
const chartsBlocks = `  repo: {name: rancher/charts}
  branches:
    - id: charts-v2
      layout: stageBranches
      stages: [dev, stable]
      branch: {dev: staging, stable: production}
      lines: [v2.17, v2.16]
    - id: charts-v1
      layout: perLine
      stages: [dev, stable]
      lines:
        - {line: v2.15, branch: {dev: dev-v2.15, stable: release-v2.15}}
`

func TestBranchesAreABlockOrAListOfBlocks(t *testing.T) {
	p, rep := loadProject(t, chartsBlocks)

	require.NoError(t, rep.Err())
	require.NotNil(t, p)
	require.Len(t, p.Spec.Branches, 2, "a list is a list of blocks")
	v2, v1 := p.Spec.Branches[0], p.Spec.Branches[1]
	assert.Equal(t, "charts-v2", v2.ID)
	assert.Equal(t, LayoutStageBranches, v2.Layout)
	assert.Equal(t, map[string]string{"dev": "staging", "stable": "production"}, v2.Branch)
	assert.Equal(t, []BranchLine{{Line: "v2.17"}, {Line: "v2.16"}}, v2.Lines, "a line is its id alone")
	assert.Equal(t, "charts-v1", v1.ID)
	assert.Equal(t, LayoutPerLine, v1.Layout)
}

func TestALineOfAPerLineBlockIsItsIdAlone(t *testing.T) {
	p, rep := loadProject(t, "  repo: {name: a/b}\n  branches:\n    layout: perLine\n    lines: [v2.16]\n")

	require.NoError(t, rep.Err())
	require.NotNil(t, p)
	assert.Equal(t, []BranchLine{{Line: "v2.16"}}, p.Spec.Branches[0].Lines, "the id alone, with no branch written: the default branch")
}

func TestTheLinesOfAStageBranchesBlockHaveItsBranches(t *testing.T) {
	p, rep := loadProject(t, chartsBlocks)
	require.NoError(t, rep.Err())
	require.NotNil(t, p)

	shared := &Branch{Stages: map[string]string{"dev": "staging", "stable": "production"}}
	assert.Equal(t, []BranchLine{
		{Line: "v2.17", Branch: shared},
		{Line: "v2.16", Branch: shared},
		{Line: "v2.15", Branch: &Branch{Stages: map[string]string{"dev": "dev-v2.15", "stable": "release-v2.15"}}},
	}, p.Spec.Branches.Lines())
}

func TestTheLinesOfAStageBranchesBlockAreNotOnTheDefaultBranch(t *testing.T) {
	p, rep := loadProject(t, "  repo: {name: a/b}\n  branches:\n    layout: stageBranches\n    stages: [dev]\n    branch: {dev: staging}\n    lines: [v2.17, v2.16]\n")

	require.NoError(t, rep.Err(), "two lines with no branch of their own share the block's")
	assert.NotNil(t, p)
}

func TestBranchBlockRules(t *testing.T) {
	const repo = "  repo: {name: a/b}\n"
	tests := []struct {
		name, spec, path, want string
	}{
		{"stageBranches with no stages", repo + "  branches: {layout: stageBranches, branch: {dev: staging}, lines: [v2.16]}\n", "spec.branches.stages", "required"},
		{"stageBranches with no branch", repo + "  branches: {layout: stageBranches, stages: [dev], lines: [v2.16]}\n", "spec.branches.branch", "required"},
		{"a stage with no branch", repo + "  branches: {layout: stageBranches, stages: [dev, stable], branch: {dev: staging}, lines: [v2.16]}\n", "spec.branches.branch", "stable"},
		{"a branch of a stage the block does not have", repo + "  branches: {layout: stageBranches, stages: [dev], branch: {dev: staging, prod: p}, lines: [v2.16]}\n", "spec.branches.branch.prod", "stage"},
		{"a line of stageBranches with a branch of its own", repo + "  branches: {layout: stageBranches, stages: [dev], branch: {dev: staging}, lines: [{line: v2.16, branch: x}]}\n", "spec.branches.lines[0].branch", "shares"},
		{"a block branch on perLine", repo + "  branches: {layout: perLine, stages: [dev], branch: {dev: staging}, lines: [{line: v2.16, branch: x}]}\n", "spec.branches.branch", "stageBranches"},
		{"a single block beside another", repo + "  branches:\n    - {layout: single}\n    - {layout: perLine, lines: [{line: v2.16, branch: x}]}\n", "spec.branches[0].layout", "only block"},
		{"a line in two blocks", repo + "  branches:\n    - {layout: perLine, lines: [{line: v2.16, branch: x}]}\n    - {layout: perLine, lines: [{line: v2.16, branch: y}]}\n", "spec.branches[1].lines[0].line", "twice"},
		{"an id twice", repo + "  branches:\n    - {id: a, layout: perLine, lines: [{line: v2.16, branch: x}]}\n    - {id: a, layout: perLine, lines: [{line: v2.15, branch: y}]}\n", "spec.branches[1].id", "twice"},
	}
	require.NotEmpty(t, tests)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, rep := loadProject(t, tt.spec)

			assert.Nil(t, p, "a project that breaks a rule is dropped")
			assert.True(t, hasError(rep, tt.path, tt.want), "want an error at %s containing %q, got %v", tt.path, tt.want, rep.Findings)
		})
	}
}

func TestALineOfAStageBranchesBlockIsNotWarnedOfAnOmittedBranch(t *testing.T) {
	lines := doc("RancherLines", "rancher", "", "  lines:\n    - id: v2.16\n      dates: {ga: 2026-08-27, eom: 2027-02-27}\n")
	p := doc("Project", "p", "", projectSpec+"  branches: {layout: stageBranches, stages: [dev], branch: {dev: staging}, lines: [v2.16]}\n")

	rep := validateSet(t, lines, p)

	assert.Empty(t, rep.Findings, "the line is on the block's branches, not the default branch")
}

func TestAHoldingsStageIsAStageOfTheBlocksItsLinesFallIn(t *testing.T) {
	lines := doc("RancherLines", "rancher", "", "  lines:\n    - id: v2.16\n    - id: v2.15\n")
	charts := doc("Project", "charts", "", "  repo: {name: acme/charts}\n")
	chartStream := doc("Stream", "chart", "{project: charts}", "  scheme: semver\n  universal: true\n")
	chartArtifact := doc("Artifact", "chart-file", "{stream: chart}", "  kind: file\n  name: chart-{version}.tgz\n")
	holder := doc("Project", "holder", "", `  repo: {name: acme/holder}
  branches:
    - {layout: perLine, stages: [dev, stable], lines: [{line: v2.16, branch: {dev: d, stable: s}}]}
    - {layout: perLine, lines: [{line: v2.15, branch: release/v2.15}]}
`)
	at := "  at: {file: f.yaml, key: .a}\n"

	t.Run("lines in a block with the stage", func(t *testing.T) {
		h := doc("Holding", "h", "{project: holder, artifact: chart-file}", at+"  holds: {kind: release, stage: dev, lines: {since: v2.16}}\n")

		assert.Empty(t, validateSet(t, lines, charts, chartStream, chartArtifact, holder, h).Findings)
	})
	t.Run("lines in a block without it", func(t *testing.T) {
		h := doc("Holding", "h", "{project: holder, artifact: chart-file}", at+"  holds: {kind: release, stage: dev, lines: {until: v2.15}}\n")

		rep := validateSet(t, lines, charts, chartStream, chartArtifact, holder, h)

		assert.True(t, hasSetError(rep, `Holding "h"`, "spec.holds.stage", "v2.15"), "%v", rep.Findings)
	})
}

func TestAChartStreamOverBlocksOfDifferentStagesListsItsOwn(t *testing.T) {
	lines := doc("RancherLines", "rancher", "", "  lines:\n    - id: v2.16\n    - id: v2.15\n")
	charts := doc("Project", "charts", "", `  repo: {name: acme/charts}
  branches:
    - {layout: stageBranches, stages: [dev, stable], branch: {dev: staging, stable: production}, lines: [v2.16]}
    - {layout: perLine, stages: [dev], lines: [{line: v2.15, branch: {dev: dev-v2.15}}]}
`)
	stream := func(extra string) string {
		return doc("Stream", "chart", "{project: charts}", "  scheme: chartVersion\n  lines: [{line: v2.16, series: \"111.x\"}, {line: v2.15, series: \"110.x\"}]\n"+extra)
	}

	t.Run("stages from the blocks", func(t *testing.T) {
		rep := validateSet(t, lines, charts, stream(""))

		assert.True(t, hasSetError(rep, `Stream "chart"`, "spec.stages", "different stages"), "%v", rep.Findings)
	})
	t.Run("its own", func(t *testing.T) {
		rep := validateSet(t, lines, charts, stream("  stages: [{name: dev, prerelease: true}, {name: stable}]\n"))

		assert.Empty(t, rep.Findings)
	})
}
