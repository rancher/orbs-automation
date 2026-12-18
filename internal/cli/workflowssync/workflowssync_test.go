package workflowssync

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rancher/orbs-automation/internal/gero/clicfg"
	"github.com/rancher/orbs-automation/internal/proposal"
	domain "github.com/rancher/orbs-automation/internal/workflowssync"
)

const core = "c0ffee0123456789c0ffee0123456789c0ffee01"

func plan() domain.Plan {
	return domain.Plan{
		Project: "rancher/bro", ConfigBranch: "automation-core", ConfigCommit: core, AutomationCore: core,
		Branches: []domain.Branch{
			{Branch: "main", Line: "v2.14", Status: domain.StatusUpToDate},
			{
				Branch: "release/v9.x", Line: "v2.13", Status: domain.StatusReady,
				Files:      []domain.File{{Path: ".github/workflows/ci.yaml", Change: domain.Added}, {Path: ".github/workflows/GERO.md", Change: domain.Changed}},
				Unrendered: []string{".github/workflows/old.yaml"},
				Preview: &proposal.Preview{
					Branch: "gero/workflows-1234abcd-v9.x", Title: "[v9.x] Render workflows on v2.13",
					CommitMessage: "Render workflows on v2.13\n\nAutomation: gero ship\n", Body: "## Summary\nRender them.\n",
				},
				Result: &proposal.TargetResult{Status: proposal.ResultOpened, PR: &proposal.PRRef{Number: 104, URL: "https://github.com/rancher/bro/pull/104"}},
			},
			{Branch: "release/v8.x", Line: "v2.12", Status: domain.StatusFailed, Error: "template templates/ci.yaml.tmpl: boom"},
		},
	}
}

func TestReportSaysWhatEachBranchNeedsAndWhatWasDone(t *testing.T) {
	var text bytes.Buffer
	require.NoError(t, report(&text, clicfg.OutputText, plan(), false))

	out := text.String()
	for _, w := range []string{
		"Workflows sync: rancher/bro, from automation-core at c0ffee0",
		"current", "1 added, 1 changed", "failed: template templates/ci.yaml.tmpl: boom",
		"[v9.x] Render workflows on v2.13", "gero/workflows-1234abcd-v9.x",
		"no longer rendered, left in place: .github/workflows/old.yaml",
		"opened #104 https://github.com/rancher/bro/pull/104",
	} {
		assert.Contains(t, out, w)
	}
	assert.NotContains(t, out, "Render them.", "the body only with --preview")
	assert.NotContains(t, out, "warning")
}

func TestReportWithPreviewShowsTheCommitMessageAndBody(t *testing.T) {
	var text bytes.Buffer
	require.NoError(t, report(&text, clicfg.OutputText, plan(), true))

	assert.Contains(t, text.String(), "    Render them.")
	assert.Contains(t, text.String(), "    Automation: gero ship")
}

func TestReportOfAConfigRefTheUpstreamLacksWarns(t *testing.T) {
	p := plan()
	p.ConfigBranch, p.ConfigRef, p.AutomationCore = "wip", "wip", "automation-core"

	var text bytes.Buffer
	require.NoError(t, report(&text, clicfg.OutputText, p, false))

	assert.Contains(t, text.String(), "warning: the config was read from wip, which the upstream's automation-core does not hold: the files call the repo's own actions at automation-core, the branch, and work once it holds the change")
}

func TestReportInJSONIsThePlan(t *testing.T) {
	var doc bytes.Buffer
	require.NoError(t, report(&doc, clicfg.OutputJSON, plan(), false))

	var back domain.Plan
	require.NoError(t, json.Unmarshal(doc.Bytes(), &back))
	assert.Equal(t, plan().Branches[1].Files, back.Branches[1].Files)
	assert.Equal(t, plan().Branches[1].Unrendered, back.Branches[1].Unrendered)
	assert.Equal(t, 104, back.Branches[1].Result.PR.Number)

	assert.Error(t, report(&doc, "yaml", plan(), false))
}

func TestARunWithAFailedBranchFails(t *testing.T) {
	assert.ErrorIs(t, failed(plan()), ErrFailed)

	p := plan()
	p.Branches = p.Branches[:2]
	assert.NoError(t, failed(p))

	p.Branches[1].Result = &proposal.TargetResult{Status: proposal.ResultFailed, Error: "push"}
	assert.ErrorIs(t, failed(p), ErrFailed)
}
