package ship

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rancher/orbs-automation/internal/platform/github/pulls"
	"github.com/rancher/orbs-automation/internal/proposal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const scratchV215 = botV215 + ".refresh"

// refreshing is a run that has already opened the PR once, so the branch is on
// the remote and the fake GitHub reports its PR as open, and then asks to refresh.
func refreshing(t *testing.T) (*realWorkspace, string, *proposal.Executor, *fakeRemote, *log, Input) {
	t.Helper()
	ws, clone, ex, remote, lg := publishing(t)
	ex.Now = func() time.Time { return time.Date(2026, 11, 6, 15, 4, 0, 0, time.UTC) }
	first, err := Ship(bg, ws, &fakeProber{}, realRun(), ex, nil)
	require.NoError(t, err)
	require.Equal(t, proposal.ResultOpened, onlyResult(t, first).Status)
	open := existing(104, "danpock", "v0.5.3")
	preview := first.Targets[0].Preview
	open.Title, open.Body = preview.Title, preview.Body                           // as the PR was made
	open.HeadOwner, open.HeadRef, open.Base = "rancher", botV215, "release/v2.15" // pushed to the upstream
	remote.Open = pulls.Open{PRs: []pulls.PR{open}}
	lg.Calls = nil
	in := realRun()
	in.Refresh = proposal.RefreshAlways
	return ws, clone, ex, remote, lg, in
}

// withGenerate makes the method run the script after the edit, so a fresh build
// has a commit that the first one did not.
func withGenerate(ws *realWorkspace) {
	ws.links[0].Post = []stepSpec{{Run: "./scripts/gen.sh"}}
}

func TestRefreshOfABranchThatIsIdenticalToAFreshBuildChangesNothing(t *testing.T) {
	ws, clone, ex, remote, lg, in := refreshing(t)
	localBefore := runGit(t, clone, "rev-parse", botV215)
	remoteBefore := runGit(t, ws.up, "rev-parse", botV215)

	plan, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	res := onlyResult(t, plan)
	assert.Equal(t, proposal.ResultAlreadyOpen, res.Status)
	assert.Contains(t, res.Note, "identical")
	for _, write := range []string{"push", "update", "edit comment", "comment #104", "close"} {
		assert.False(t, lg.Has(write), "nothing is written for an identical branch: %s", write)
	}
	assert.Equal(t, localBefore, runGit(t, clone, "rev-parse", botV215))
	assert.Equal(t, remoteBefore, runGit(t, ws.up, "rev-parse", botV215))
	assert.False(t, branchExistsIn(t, clone, scratchV215), "the scratch branch is gone")
	_ = remote
}

// targetMoves puts a commit on the target that the PR's branch does not have, as
// a busy base does, and has GitHub say the PR is behind by it.
func targetMoves(t *testing.T, ws *realWorkspace, remote *fakeRemote) {
	t.Helper()
	runGit(t, ws.up, "checkout", "--quiet", "release/v2.15")
	put(t, ws.up, "unrelated.txt", "the target moved on")
	runGit(t, ws.up, "add", ".")
	runGit(t, ws.up, "commit", "--quiet", "-m", "unrelated")
	runGit(t, ws.up, "checkout", "--quiet", "main")
	remote.Behind = 1
}

func TestRefreshOfABranchThatIsBehindIsReplacedEvenWhenTheChangeIsIdentical(t *testing.T) {
	ws, clone, ex, remote, lg, in := refreshing(t)
	targetMoves(t, ws, remote)
	oldTip := runGit(t, ws.up, "rev-parse", botV215)

	plan, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	res := onlyResult(t, plan)
	require.Equal(t, proposal.ResultRefreshed, res.Status, "behind is out of date, so it is rebuilt on the current head")
	assert.Equal(t, 1, res.BehindBy)
	newTip := runGit(t, ws.up, "rev-parse", botV215)
	assert.NotEqual(t, oldTip, newTip)
	assert.Equal(t, "1", runGit(t, ws.up, "rev-list", "--count", "release/v2.15.."+botV215), "on top of the moved target")
	assert.False(t, branchExistsIn(t, clone, scratchV215))
	require.True(t, lg.Has("comment #104 "))
	assert.Contains(t, lg.Calls[lg.Index("comment #104 ")], "was 1 behind")
}

func TestRefreshOfABranchThatIsBehindIsOnlyReportedWithoutTheFlag(t *testing.T) {
	ws, _, ex, remote, lg, _ := refreshing(t)
	targetMoves(t, ws, remote)
	oldTip := runGit(t, ws.up, "rev-parse", botV215)

	plan, err := Ship(bg, ws, &fakeProber{}, realRun(), ex, nil)

	require.NoError(t, err)
	res := onlyResult(t, plan)
	assert.Equal(t, proposal.ResultAlreadyOpen, res.Status)
	assert.Equal(t, 1, res.BehindBy)
	assert.Equal(t, oldTip, runGit(t, ws.up, "rev-parse", botV215))
	assert.False(t, lg.Has("update"))
}

const staleBody = "## Summary\nan older text\n\n"

func TestRefreshUpdatesAStaleDescriptionAndKeepsOtherHiddenBlocksWhenTheBranchIsFine(t *testing.T) {
	ws, _, ex, remote, lg, in := refreshing(t)
	pr := &remote.Open.PRs[0]
	fresh := pr.Body
	pr.Title = "an older title"
	pr.Body = staleBody + ownMarker(pr.Body) + "\n\n" + trackerBlock + "\n"
	oldTip := runGit(t, ws.up, "rev-parse", botV215)

	plan, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	res := onlyResult(t, plan)
	assert.Equal(t, proposal.ResultAlreadyOpen, res.Status, "the branch is as it should be")
	assert.Contains(t, res.Note, "description")
	require.True(t, lg.Has("update #104"), "the title and body are brought up to date")
	assert.Equal(t, "[v2.15] Update scc-operator to v0.5.3", remote.UpdatedTitle)
	assert.Equal(t, proposal.MergeBody(pr.Body, fresh), remote.UpdatedBody)
	assert.Contains(t, remote.UpdatedBody, trackerBlock, "what another part of gero put there stays")
	assert.NotContains(t, remote.UpdatedBody, "an older text")
	assert.Equal(t, oldTip, runGit(t, ws.up, "rev-parse", botV215), "and the branch is not pushed")
	assert.False(t, lg.Has("push"))
	require.True(t, lg.Has("comment #104 "), "the update is recorded")
	assert.Contains(t, lg.Calls[lg.Index("comment #104 ")], "Updated the description")
}

func TestRefreshUpdatesATitleThatDiffersAloneAndNeverTouchesABodyThatDoesNot(t *testing.T) {
	ws, _, ex, remote, lg, in := refreshing(t)
	remote.Open.PRs[0].Title = "an older title"

	_, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	require.True(t, lg.Has("update #104"))
	assert.Equal(t, remote.Open.PRs[0].Body, remote.UpdatedBody, "the body was already right")
}

func TestRefreshLeavesTheDescriptionAloneWhenOnlyTheLineEndingsDiffer(t *testing.T) {
	ws, _, ex, remote, lg, in := refreshing(t)
	remote.Open.PRs[0].Body = strings.ReplaceAll(remote.Open.PRs[0].Body, "\n", "\r\n") + "\r\n"

	_, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	assert.False(t, lg.Has("update"), "GitHub stores the line endings it likes")
}

func TestRefreshADryRunSaysItWouldUpdateTheDescriptionAndWritesNothing(t *testing.T) {
	ws, _, ex, remote, lg, in := refreshing(t)
	remote.Open.PRs[0].Body = staleBody + ownMarker(remote.Open.PRs[0].Body) + "\n"
	in.DryRun = true

	plan, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	res := onlyResult(t, plan)
	assert.Contains(t, res.Note, "would update the description")
	for _, write := range []string{"push", "update", "edit comment", "comment #104", "close"} {
		assert.False(t, lg.Has(write), "a dry run does not %s", write)
	}
}

func TestRefreshOfAReplacedBranchMergesTheBodyToo(t *testing.T) {
	ws, _, ex, remote, _, in := refreshing(t)
	pr := &remote.Open.PRs[0]
	pr.Body += "\n" + trackerBlock + "\n"
	withGenerate(ws)

	_, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	assert.Contains(t, remote.UpdatedBody, trackerBlock, "a replaced branch does not erase the tracker's block")
	assert.Contains(t, remote.UpdatedBody, "Ran `./scripts/gen.sh`", "and the new text is there")
}

// ownMarker is the marker block of a body made by gero ship.
func ownMarker(body string) string {
	for _, b := range proposal.GeroBlocks(body) {
		if b.Kind == "ship" {
			return b.Text
		}
	}
	return ""
}

func TestRefreshOfABranchThatDiffersReplacesItAndRecordsIt(t *testing.T) {
	ws, clone, ex, remote, lg, in := refreshing(t)
	oldTip := runGit(t, ws.up, "rev-parse", botV215)
	withGenerate(ws)
	rec := &recording{}

	plan, err := Ship(bg, ws, &fakeProber{}, in, ex, rec)

	require.NoError(t, err)
	res := onlyResult(t, plan)
	assert.Equal(t, proposal.ResultRefreshed, res.Status)
	require.NotNil(t, res.PR)
	assert.Equal(t, 104, res.PR.Number, "the same PR")
	assert.Equal(t, "upstream", res.Pushed)
	require.Len(t, res.Commits, 2, "the edit and what the script made")
	assert.NotEmpty(t, res.Place, "where the rebuild was made, as for any build")
	newTip := runGit(t, ws.up, "rev-parse", botV215)
	assert.NotEqual(t, oldTip, newTip)
	assert.Equal(t, res.Tip(), newTip, "the remote's branch is the rebuilt one")
	assert.Equal(t, newTip, runGit(t, clone, "rev-parse", botV215), "and so is the local one")
	assert.False(t, branchExistsIn(t, clone, scratchV215))
	assert.Equal(t, "2", runGit(t, ws.up, "rev-list", "--count", "release/v2.15.."+botV215))
	assert.True(t, lg.Has(`update #104 title="[v2.15] Update scc-operator to v0.5.3"`), "the title and body are refreshed")
	assert.Contains(t, rec.kinds(), EventRefreshed)
	assert.Contains(t, rec.kinds(), EventPushed)
	require.True(t, lg.Has("comment #104 "), "recorded in a comment")
	comment := lg.Calls[lg.Index("comment #104 ")]
	assert.Contains(t, comment, "<!-- gero:refresh v1 -->")
	assert.Contains(t, comment, "Rebuilt on release/v2.15@")
	assert.Contains(t, comment, "2026-11-06")
	_ = remote
}

func TestRefreshReplacesABranchThatIsCheckedOutInTheClone(t *testing.T) {
	ws, clone, ex, _, _, in := refreshing(t)
	runGit(t, clone, "checkout", "--quiet", botV215) // the engineer is on it
	oldTip := runGit(t, ws.up, "rev-parse", botV215)
	withGenerate(ws)

	plan, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	res := onlyResult(t, plan)
	require.Equal(t, proposal.ResultRefreshed, res.Status, "error: %s", res.Error)
	newTip := runGit(t, ws.up, "rev-parse", botV215)
	assert.NotEqual(t, oldTip, newTip)
	assert.Equal(t, res.Tip(), newTip, "the remote has the rebuilt commit")
	assert.Equal(t, oldTip, runGit(t, clone, "rev-parse", botV215), "the checked-out branch is not moved under them")
	require.NotEmpty(t, res.Warnings)
	assert.Contains(t, res.Warnings[0], "checked out")
	assert.False(t, branchExistsIn(t, clone, scratchV215))
}

func TestRefreshEditsTheOneCommentInPlaceAndDoesNotAddAnother(t *testing.T) {
	ws, _, ex, remote, lg, in := refreshing(t)
	remote.PRComments = []pulls.Comment{
		{ID: 40, Author: "alice", Body: "a comment of someone else's\n<!-- gero:refresh v1 -->"},
		{ID: 55, Author: "danpock", Body: "Rebuilt by gero ship:\n\n- Rebuilt on release/v2.15@1111111 (2026-11-01 09:00 UTC)\n\n<!-- gero:refresh v1 -->"},
	}
	withGenerate(ws)

	plan, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	assert.Equal(t, proposal.ResultRefreshed, onlyResult(t, plan).Status)
	assert.False(t, lg.Has("comment #104 "), "no second comment")
	require.True(t, lg.Has("edit comment 55 "))
	edited := lg.Calls[lg.Index("edit comment 55 ")]
	assert.Contains(t, edited, "2026-11-01 09:00 UTC", "the earlier line is kept")
	assert.Contains(t, edited, "2026-11-06 15:04 UTC", "and the new one is added")
	assert.False(t, lg.Has("edit comment 40"), "never someone else's comment")
}

func TestRefreshACommentOfSomeoneElsesIsNeverEditedSoANewOneIsMade(t *testing.T) {
	ws, _, ex, remote, lg, in := refreshing(t)
	remote.PRComments = []pulls.Comment{{ID: 40, Author: "alice", Body: "<!-- gero:refresh v1 -->"}}
	withGenerate(ws)

	_, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	assert.False(t, lg.Has("edit comment"))
	assert.True(t, lg.Has("comment #104 "))
}

func TestRefreshWillNotReplaceABranchWithACommitThatIsNotOurs(t *testing.T) {
	ws, _, ex, _, lg, in := refreshing(t)
	runGit(t, ws.up, "checkout", "--quiet", botV215)
	put(t, ws.up, "hand-made.txt", "someone's fixup")
	runGit(t, ws.up, "add", ".")
	runGit(t, ws.up, "commit", "--quiet", "--author=Dev <dev@example.com>", "-m", "a fixup by hand")
	runGit(t, ws.up, "checkout", "--quiet", "main")
	withGenerate(ws)
	handTip := runGit(t, ws.up, "rev-parse", botV215)

	plan, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	res := onlyResult(t, plan)
	assert.Equal(t, proposal.ResultAlreadyOpen, res.Status)
	assert.Contains(t, res.Note, "not refreshed")
	assert.Contains(t, res.Note, "trailer")
	assert.Equal(t, handTip, runGit(t, ws.up, "rev-parse", botV215), "their commit is untouched")
	assert.False(t, lg.Has("update"))
}

func TestRefreshWillNotTouchABranchInAnotherRepository(t *testing.T) {
	ws, _, ex, remote, lg, in := refreshing(t)
	remote.Open.PRs[0].HeadOwner = "someone-else"
	withGenerate(ws)

	plan, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	res := onlyResult(t, plan)
	assert.Equal(t, proposal.ResultAlreadyOpen, res.Status)
	assert.Contains(t, res.Note, "not refreshed")
	assert.Contains(t, res.Note, "someone-else")
	assert.False(t, lg.Has("update"))
}

func TestRefreshWillNotTouchABranchWithAnotherName(t *testing.T) {
	ws, _, ex, remote, _, in := refreshing(t)
	remote.Open.PRs[0].HeadRef = "dan/scc-operator-v0.5.3-v2.15"
	withGenerate(ws)

	plan, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	res := onlyResult(t, plan)
	assert.Contains(t, res.Note, "not refreshed")
	assert.Contains(t, res.Note, "dan/scc-operator-v0.5.3-v2.15")
	assert.Contains(t, res.Note, botV215)
}

func TestRefreshADryRunSaysItWouldAndChangesNothing(t *testing.T) {
	ws, clone, ex, _, lg, in := refreshing(t)
	localBefore := runGit(t, clone, "rev-parse", botV215)
	remoteBefore := runGit(t, ws.up, "rev-parse", botV215)
	withGenerate(ws)
	in.DryRun = true

	plan, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	res := onlyResult(t, plan)
	assert.Equal(t, proposal.ResultWouldRefresh, res.Status)
	assert.Len(t, res.Commits, 2)
	for _, write := range []string{"push", "update", "edit comment", "comment #104", "close"} {
		assert.False(t, lg.Has(write), "a dry run does not %s", write)
	}
	assert.Equal(t, remoteBefore, runGit(t, ws.up, "rev-parse", botV215))
	assert.Equal(t, localBefore, runGit(t, clone, "rev-parse", botV215), "nor does it move the local branch")
	assert.False(t, branchExistsIn(t, clone, scratchV215))
}

func TestRefreshAFailureToUpdateTheBodyOrRecordItIsAWarningAndTheBranchStaysReplaced(t *testing.T) {
	ws, _, ex, remote, _, in := refreshing(t)
	remote.UpdateErr = errors.New("update refused")
	remote.CommentsErr = errors.New("cannot list comments")
	withGenerate(ws)

	plan, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	res := onlyResult(t, plan)
	assert.Equal(t, proposal.ResultRefreshed, res.Status)
	require.Len(t, res.Warnings, 2)
	assert.Contains(t, res.Warnings[0], "update refused")
	assert.Contains(t, res.Warnings[1], "cannot list comments")
}

func TestWithoutRefreshAnOpenPRIsNotRebuiltEvenIfItWouldDiffer(t *testing.T) {
	ws, _, ex, _, lg, _ := refreshing(t)
	withGenerate(ws)

	plan, err := Ship(bg, ws, &fakeProber{}, realRun(), ex, nil)

	require.NoError(t, err)
	assert.Equal(t, proposal.ResultAlreadyOpen, onlyResult(t, plan).Status)
	assert.False(t, lg.Has("push"))
	assert.False(t, lg.Has("update"))
}

func TestRefreshIsPartOfWhatTheConfirmationAsksAbout(t *testing.T) {
	ws, _, ex, _, _, in := refreshing(t)
	q := &asked{answer: true}
	ex.Confirm = q.confirm
	withGenerate(ws)

	_, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	require.Len(t, q.got, 1)
	assert.Equal(t, []string{"v2.15"}, q.got[0].Refreshes, "named by line, as the report names it")
	assert.Empty(t, q.got[0].Opens)
}

func TestShipThePlanSaysWhetherRefreshWasAsked(t *testing.T) {
	ws, _, ex, _, _, in := refreshing(t)

	asked, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)
	require.NoError(t, err)
	plain, err := Ship(bg, ws, &fakeProber{}, realRun(), ex, nil)
	require.NoError(t, err)

	assert.Equal(t, proposal.RefreshAlways, asked.Refresh)
	assert.Equal(t, proposal.RefreshOff, plain.Refresh)
}

// targetConflicts changes, on the target, the line the PR's branch changes, as a
// bump of someone else's to the same holding does, so the PR no longer merges.
// The rebuild still finds the holding and writes the release over it.
func targetConflicts(t *testing.T, ws *realWorkspace, remote *fakeRemote) {
	t.Helper()
	runGit(t, ws.up, "checkout", "--quiet", "release/v2.15")
	put(t, ws.up, "build.yaml", "defaultSccOperatorImage: rancher/scc-operator:v0.5.2-hotfix\n")
	runGit(t, ws.up, "add", ".")
	runGit(t, ws.up, "commit", "--quiet", "-m", "someone else's change to the same line")
	runGit(t, ws.up, "checkout", "--quiet", "main")
	remote.Behind = 1
}

// refreshingWith is refreshing, under a mode.
func refreshingWith(t *testing.T, mode proposal.RefreshMode) (*realWorkspace, string, *proposal.Executor, *fakeRemote, *log, Input) {
	t.Helper()
	ws, clone, ex, remote, lg, in := refreshing(t)
	in.Refresh = mode
	return ws, clone, ex, remote, lg, in
}

func TestRefreshConflictRebuildsAPRThatNoLongerMerges(t *testing.T) {
	ws, _, ex, remote, lg, in := refreshingWith(t, proposal.RefreshConflict)
	targetConflicts(t, ws, remote)
	oldTip := runGit(t, ws.up, "rev-parse", botV215)

	plan, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	res := onlyResult(t, plan)
	require.Equal(t, proposal.ResultRefreshed, res.Status)
	assert.True(t, res.Conflicts, "what picked it is in the result")
	assert.NotEqual(t, oldTip, runGit(t, ws.up, "rev-parse", botV215))
	runGit(t, ws.up, "merge-tree", "--write-tree", "release/v2.15", botV215) // fails the test when it still conflicts
	assert.True(t, lg.Has("comment #104 "), "the refresh is recorded")
}

func TestRefreshConflictLeavesAPRThatIsOnlyBehindAndBuildsNothing(t *testing.T) {
	ws, clone, ex, remote, lg, in := refreshingWith(t, proposal.RefreshConflict)
	targetMoves(t, ws, remote)
	oldTip := runGit(t, ws.up, "rev-parse", botV215)
	rec := &recording{}

	plan, err := Ship(bg, ws, &fakeProber{}, in, ex, rec)

	require.NoError(t, err)
	res := onlyResult(t, plan)
	assert.Equal(t, proposal.ResultAlreadyOpen, res.Status)
	assert.Equal(t, 1, res.BehindBy)
	assert.False(t, res.Conflicts)
	assert.Empty(t, res.Note, "it was not picked, so there is nothing to say of a refresh")
	assert.Equal(t, oldTip, runGit(t, ws.up, "rev-parse", botV215))
	for _, e := range rec.events {
		assert.NotEqual(t, EventCommit, e.Kind, "no scratch build for a PR the mode does not pick")
	}
	assert.False(t, branchExistsIn(t, clone, scratchV215))
	for _, write := range []string{"push", "update", "edit comment", "comment #104"} {
		assert.False(t, lg.Has(write), "nothing is written for a PR the mode does not pick: %s", write)
	}
}

func TestRefreshConflictLeavesAPRThatIsCurrentEvenIfAFreshBuildWouldDiffer(t *testing.T) {
	ws, _, ex, _, lg, in := refreshingWith(t, proposal.RefreshConflict)
	withGenerate(ws)

	plan, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	assert.Equal(t, proposal.ResultAlreadyOpen, onlyResult(t, plan).Status)
	assert.False(t, lg.Has("push"))
}

func TestRefreshStaleRebuildsAPRThatIsOnlyBehind(t *testing.T) {
	ws, _, ex, remote, _, in := refreshingWith(t, proposal.RefreshStale)
	targetMoves(t, ws, remote)
	oldTip := runGit(t, ws.up, "rev-parse", botV215)

	plan, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	res := onlyResult(t, plan)
	require.Equal(t, proposal.ResultRefreshed, res.Status)
	assert.False(t, res.Conflicts)
	assert.NotEqual(t, oldTip, runGit(t, ws.up, "rev-parse", botV215))
}

func TestRefreshStaleRebuildsAPRThatNoLongerMerges(t *testing.T) {
	ws, _, ex, remote, _, in := refreshingWith(t, proposal.RefreshStale)
	targetConflicts(t, ws, remote)

	plan, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	assert.Equal(t, proposal.ResultRefreshed, onlyResult(t, plan).Status)
}

func TestRefreshStaleLeavesAPRThatIsNotBehindEvenIfAFreshBuildWouldDiffer(t *testing.T) {
	ws, _, ex, _, lg, in := refreshingWith(t, proposal.RefreshStale)
	withGenerate(ws)

	plan, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	assert.Equal(t, proposal.ResultAlreadyOpen, onlyResult(t, plan).Status)
	assert.False(t, lg.Has("push"), "only always rebuilds a PR whose base has not moved")
}

func TestRefreshAlwaysRebuildsAPRThatIsNotBehindWhenAFreshBuildDiffers(t *testing.T) {
	ws, _, ex, _, _, in := refreshingWith(t, proposal.RefreshAlways)
	withGenerate(ws)

	plan, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	assert.Equal(t, proposal.ResultRefreshed, onlyResult(t, plan).Status)
}

func TestRefreshTheConfirmationListsOnlyThePRsTheModePicks(t *testing.T) {
	ws, _, ex, remote, _, in := refreshingWith(t, proposal.RefreshConflict)
	targetMoves(t, ws, remote)
	q := &asked{answer: true}
	ex.Confirm = q.confirm

	_, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	for _, c := range q.got {
		assert.Empty(t, c.Refreshes, "a PR that is only behind is not rebuilt under conflict, so it is not asked about")
	}
}

// In CI the commits are the bot's, made with an identity that no git
// configuration holds, so the clone's own user.email is not whose they are: a
// refresh in CI rebuilds the bot's open PR, as it does an engineer's.
func TestRefreshInCIRebuildsTheBotsOwnBranch(t *testing.T) {
	ws, clone, ex, remote, lg := publishing(t)
	runGit(t, clone, "config", "user.email", "runner@example.com")
	bot := proposal.Identity{Name: "rancher-bot[bot]", Email: "123+rancher-bot[bot]@users.noreply.github.com"}
	ex.Identify = identifying(bot, nil)
	ex.Now = func() time.Time { return time.Date(2026, 11, 6, 15, 4, 0, 0, time.UTC) }
	in := realRun()
	in.CI = true
	first, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)
	require.NoError(t, err)
	require.Equal(t, proposal.ResultOpened, onlyResult(t, first).Status)
	open := existing(104, "danpock", "v0.5.3")
	preview := first.Targets[0].Preview
	open.Title, open.Body = preview.Title, preview.Body
	open.HeadOwner, open.HeadRef, open.Base = "rancher", botV215, "release/v2.15"
	remote.Open = pulls.Open{PRs: []pulls.PR{open}}
	lg.Calls = nil
	targetMoves(t, ws, remote)
	in.Refresh = proposal.RefreshAlways

	plan, err := Ship(bg, ws, &fakeProber{}, in, ex, nil)

	require.NoError(t, err)
	res := onlyResult(t, plan)
	require.Equal(t, proposal.ResultRefreshed, res.Status, "note: %s", res.Note)
	assert.Equal(t, bot.Email, runGit(t, ws.up, "log", "-1", "--format=%ae", botV215), "rebuilt as the bot")
}
