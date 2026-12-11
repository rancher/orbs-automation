package proposal

import (
	"context"
	"fmt"
	"time"

	"github.com/rancher/orbs-automation/internal/gero/authorship"
)

// RefreshMode says which of the actor's open PRs a run rebuilds
// (docs/specs/PUSH_TO_REPO.md#the-refresh-mode). Each mode picks every PR the one
// before it picks, and more. The zero value is RefreshOff.
type RefreshMode string

// The refresh modes.
const (
	// RefreshOff rebuilds no open PR.
	RefreshOff RefreshMode = ""
	// RefreshConflict rebuilds an open PR whose branch no longer merges into its base.
	RefreshConflict RefreshMode = "conflict"
	// RefreshStale rebuilds an open PR whose base has moved since its branch was made.
	RefreshStale RefreshMode = "stale"
	// RefreshAlways rebuilds every open PR, even one that is not behind.
	RefreshAlways RefreshMode = "always"
)

// ParseRefreshMode reads a mode as it is written in a flag, the environment or the
// user file: off, conflict, stale or always.
func ParseRefreshMode(s string) (RefreshMode, error) {
	switch m := RefreshMode(s); m {
	case RefreshOff, RefreshConflict, RefreshStale, RefreshAlways:
		return m, nil
	case "off":
		return RefreshOff, nil
	}
	return RefreshOff, fmt.Errorf("must be off, conflict, stale or always, got %q", s)
}

// String is the mode as it is written: off for RefreshOff.
func (m RefreshMode) String() string {
	if m == RefreshOff {
		return "off"
	}
	return string(m)
}

// On reports whether the mode rebuilds anything. A mode that is on also lets a
// branch an earlier attempt left on the remote, with no open PR, be replaced.
func (m RefreshMode) On() bool { return m != RefreshOff }

// Picks reports whether the mode rebuilds an open PR whose branch is behind its
// base or not, and conflicts with it or not.
func (m RefreshMode) Picks(behind, conflicts bool) bool {
	switch m {
	case RefreshConflict:
		return conflicts
	case RefreshStale:
		return behind || conflicts
	case RefreshAlways:
		return true
	}
	return false
}

// RefreshPick is what a run's refresh mode made of an already open PR of the
// actor's: whether it is rebuilt, and what was found out to decide that.
type RefreshPick struct {
	Picked    bool // the mode rebuilds it
	Looked    bool // its branch was read, so Conflicts says something
	Conflicts bool // its branch no longer merges into the target
}

// PickRefresh decides whether the mode rebuilds an already open PR, reading only:
// it fetches the PR's branch and the target and tries the merge, so the one
// question before anything is written can list what will be rebuilt. A proposal
// whose PR is not already open is not picked. A PR whose branch cannot be read
// here, in another repository, under another name or for want of a fetch, is
// picked, so the refresh says why it leaves it alone.
func PickRefresh(ctx context.Context, ex *Executor, sess *Session, repo string, mode RefreshMode, d Decided, s Subject) RefreshPick {
	if !mode.On() || d.Done != nil || d.Decision.Action != PublishAlreadyOpen || sess.Pub == nil || d.Decision.Open == nil || s.Preview == nil {
		return RefreshPick{}
	}
	cannotTell := RefreshPick{Picked: true}
	if mode == RefreshAlways {
		return cannotTell // it rebuilds every one, so nothing needs reading
	}
	open, branch, g := d.Decision.Open, s.Preview.Branch, ex.Git
	if open.HeadOwner != sess.Pub.HeadOwnerOf(repo) || open.HeadRef != branch {
		return cannotTell
	}
	base, err := g.Fetch(ctx, sess.Clone, sess.Remote, s.Branch)
	if err != nil {
		return cannotTell
	}
	tip, err := g.Fetch(ctx, sess.Clone, sess.Pub.Push.Remote, branch)
	if err != nil {
		return cannotTell
	}
	mergeBase, err := g.MergeBaseDeepening(ctx, sess.Clone, sess.Remote, s.Branch, base, tip)
	if err != nil {
		return cannotTell
	}
	conflicts, err := g.MergeConflicts(ctx, sess.Clone, base, tip)
	if err != nil {
		return cannotTell
	}
	return RefreshPick{Picked: mode.Picks(mergeBase != base, conflicts), Looked: true, Conflicts: conflicts}
}

// refreshOpen rebuilds an already open PR of the actor's and replaces its branch
// when that would change it. It only does so for a branch that is the actor's to
// change: the PR's head is in the repository this run pushes to, under the name
// this run would use, and every commit on it is ours (authorship.AreOurs).
// Otherwise result.Note says which condition failed, and nothing is changed.
//
// The new branch is built from the current head of the target on a scratch
// branch, with the proposal's own write, and compared with the old one by the
// change each makes (Git.ChangeFingerprint), so the existing branch is not touched
// until it is known to differ. When they are the same and the old one is not
// behind, nothing is pushed. Otherwise the branch is replaced with a push that is
// only allowed while the remote's branch is still where it was seen, the PR's
// title and body are refreshed, and the refresh is recorded in the one comment
// gero keeps on the PR. A dry run does everything but the replacing and says it
// would.
func refreshOpen(ctx context.Context, ex *Executor, in EnactInput, result *TargetResult, sink Sink) {
	s, pub, clone, remote := in.Subject, in.Session.Pub, in.Session.Clone, in.Session.Remote
	open, branch, g := in.Decided.Decision.Open, s.Preview.Branch, ex.Git
	skip := func(format string, args ...any) { result.Note = "not refreshed: " + fmt.Sprintf(format, args...) }
	fail := func(format string, args ...any) {
		result.Status, result.Error = ResultFailed, fmt.Sprintf(format, args...)
	}

	if want := pub.HeadOwnerOf(in.Repo); open.HeadOwner != want {
		skip("its branch is in %s's repository, and this run pushes to %s's", open.HeadOwner, want)
		return
	}
	if open.HeadRef != branch {
		skip("its branch is %s, and this run would use %s", open.HeadRef, branch)
		return
	}
	base, err := g.Fetch(ctx, clone, remote, s.Branch)
	if err != nil {
		skip("could not read %s: %v", s.Branch, err)
		return
	}
	if base != s.Commit {
		skip("%s moved since it was checked; run it again", s.Branch)
		return
	}
	tip, err := g.Fetch(ctx, clone, pub.Push.Remote, branch)
	if err != nil {
		skip("could not read %s on %s: %v", branch, pub.Push.Remote, err)
		return
	}
	mergeBase, err := g.MergeBaseDeepening(ctx, clone, remote, s.Branch, base, tip)
	if err != nil {
		skip("%v", err)
		return
	}
	facts, err := g.CommitsSince(ctx, clone, mergeBase, tip)
	if err != nil {
		skip("%v", err)
		return
	}
	// In CI the commits are the bot's, made with an identity no git configuration
	// holds; on a workstation they carry what git has.
	email := in.Session.Committer.Email
	if email == "" {
		if email, err = g.Config(ctx, clone, "user.email"); err != nil {
			skip("%v", err)
			return
		}
	}
	if ours, why := authorship.AreOurs(facts, email); !ours {
		skip("%s", why)
		return
	}
	before, err := g.ChangeFingerprint(ctx, clone, mergeBase, tip)
	if err != nil {
		skip("%v", err)
		return
	}

	scratchName := branch + ".refresh"
	scratch := s
	preview := *s.Preview
	preview.Branch = scratchName
	scratch.Preview = &preview
	built := Commit(ctx, ex, CommitInput{Clone: clone, Remote: remote, Subject: scratch, DryRun: in.DryRun, CI: in.CI, Apply: in.Apply, ActorEmail: in.Session.Committer.Email}, sink)
	switch built.Status {
	case ResultCommitted, ResultWouldCommit:
	case ResultUpToDate:
		skip("a fresh build changes nothing, so there is nothing to put on the branch")
		return
	default:
		fail("rebuild %s: %s", branch, built.Error)
		return
	}
	after, err := g.ChangeFingerprint(ctx, clone, base, built.Tip())
	if err != nil {
		fail("compare the rebuilt branch with %s: %v", branch, err)
		return
	}
	now := time.Now
	if ex.Now != nil {
		now = ex.Now
	}
	stamp := now().UTC().Format("2006-01-02 15:04 UTC")
	behind := result.BehindBy > 0
	if before == after && !behind {
		if !in.DryRun {
			if err := g.DeleteBranch(ctx, clone, scratchName); err != nil {
				result.Warnings = append(result.Warnings, fmt.Sprintf("could not remove the scratch branch %s: %v", scratchName, err))
			}
		}
		result.Note = "identical to a fresh build"
		switch _, stale := DescriptionStale(*open, s); {
		case !stale:
		case in.DryRun:
			result.Note += "; would update the description"
		case pub.UpdateDescription(ctx, in.Repo, *open, s, result):
			result.Note += "; description updated"
			pub.RecordRefresh(ctx, in.Repo, open.Number, "- Updated the description ("+stamp+")", result)
		}
		return
	}
	result.Commits, result.Place, result.Reason = built.Commits, built.Place, built.Reason
	if in.DryRun {
		result.Status = ResultWouldRefresh
		return
	}
	// The commit is pushed as it is and not by the name of the local branch, which
	// may be checked out in the engineer's clone and so cannot be moved.
	if err := g.PushCommitReplacing(ctx, clone, pub.Push.Remote, branch, built.Tip(), tip); err != nil {
		fail("replace %s on %s: %v", branch, pub.Push.Remote, err)
		return
	}
	if err := g.ForceBranch(ctx, clone, branch, built.Tip()); err != nil {
		result.Warnings = append(result.Warnings, fmt.Sprintf("left %s in your clone as it was, since it is checked out or could not be moved: %v", branch, err))
	}
	if err := g.DeleteBranch(ctx, clone, scratchName); err != nil {
		result.Warnings = append(result.Warnings, fmt.Sprintf("could not remove the scratch branch %s: %v", scratchName, err))
	}
	result.Status, result.Pushed = ResultRefreshed, pub.Push.Remote
	emit(sink, Event{Kind: EventPushed, Branch: s.Branch, Line: s.Line, Remote: pub.Push.Remote, NewBranch: branch})
	emit(sink, Event{Kind: EventRefreshed, Branch: s.Branch, Line: s.Line, PR: result.PR})
	pub.UpdateDescription(ctx, in.Repo, *open, s, result)
	line := fmt.Sprintf("- Rebuilt on %s@%s (%s)", s.Branch, Short(base), stamp)
	if behind {
		line += fmt.Sprintf(", was %d behind", result.BehindBy)
	}
	pub.RecordRefresh(ctx, in.Repo, open.Number, line, result)
}
