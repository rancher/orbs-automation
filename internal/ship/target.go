package ship

import (
	"context"
	"fmt"

	"github.com/rancher/orbs-automation/internal/bump"
	"github.com/rancher/orbs-automation/internal/chain"
)

// head is the consumer's branch as the host has it, and its files at that
// commit. It is the first thing read of a target, by a run and by gero repo
// status alike.
func (r resolution) head(ws Reader, branch string) (Target, bump.Tree, error) {
	consumerSlug := r.route.Consumer.Slug()
	head, ok := r.consumerRefs.Branch(branch)
	if !ok {
		return Target{}, nil, fmt.Errorf("%w: %s has no branch %s", ErrBranchNotFound, consumerSlug, branch)
	}
	target := Target{Branch: head.Name, Commit: head.Commit}
	return target, bump.HostTree(ws, consumerSlug, target.Commit), nil
}

// checkTarget reads what one consumer branch holds and decides what a bump of it
// would be: nothing, blocked, or a PR, with the PR previewed. The images are the
// release's and are checked once by the caller. It returns an error when the
// branch or one of its files cannot be read.
func (r resolution) checkTarget(ctx context.Context, ws Reader, sp spec, in Input) (TargetPlan, error) {
	consumerSlug := r.route.Consumer.Slug()
	target, tree, err := r.head(ws, sp.branch())
	if err != nil {
		return TargetPlan{}, err
	}
	checks, err := r.route.Check(ctx, tree, sp.target, sp.release.Tag, sp.release.Commit)
	if err != nil {
		return TargetPlan{}, fmt.Errorf("read %s of %s: %w", target.Branch, consumerSlug, err)
	}

	tp := TargetPlan{Target: target, Line: sp.target.Line, Release: sp.release.Tag, Status: StatusReady}
	var stale []bump.HoldingCheck // the holdings that are not up to date
	var downgrade bool
	var pins []Companion // what the stale virtual holdings are for
	for _, c := range checks {
		if c.Absent {
			continue // no file of the pinning holding requires the module: nothing to hold
		}
		companionHolding := c.Holding.Virtual() && c.Holding.Producer() != r.producer // another release's, not the route's own
		tp.Holdings = append(tp.Holdings, HoldingPlan{
			Name: c.Holding.Name(), File: c.Change.Path, Current: c.Current, Want: c.Want,
			UpToDate: c.UpToDate, Downgrade: !c.UpToDate && c.Relation == bump.RelationOlder,
			Pinned: companionHolding, Project: c.Holding.Artifact().Project().Name(),
		})
		if companionHolding {
			comp := r.companionOf(c.Holding, sp.release.Tag)
			tp.Holdings[len(tp.Holdings)-1].Release = comp.Tag
			if c.HeldNewer {
				tp.Warnings = append(tp.Warnings, fmt.Sprintf("%s holds %s %s, newer than %s, which %s requires: it is kept",
					consumerSlug, comp.Module, c.Current, comp.Tag, comp.RequiredBy))
			}
			if !c.UpToDate {
				pins = append(pins, comp.Companion)
			}
		}
		if !c.UpToDate {
			stale = append(stale, c)
			downgrade = downgrade || c.Relation == bump.RelationOlder
		}
	}
	if len(stale) == 0 {
		tp.Status = StatusUpToDate
		return tp, nil
	}
	if downgrade {
		tp.Downgrade = true
		message := "the release is older than what the branch holds"
		if !in.AllowDowngrade {
			// Stop here, as for a branch that is up to date: nothing else is
			// worth showing for a bump that will not happen.
			tp.Status = StatusBlocked
			tp.Blockers = append(tp.Blockers, "downgrade: "+message+"; pass --allow-downgrade to ship it anyway")
			return tp, nil
		}
		tp.Warnings = append(tp.Warnings, "this is a downgrade: "+message)
	}
	// What the steps run in is only worked out for a target that has a PR to make:
	// one that holds what it should has nothing to run, whatever its go.mod says.
	env, err := r.route.EnvOf(ctx, tree, sp.target, sp.release.Tag)
	if err != nil {
		tp.Status = StatusBlocked
		tp.Blockers = append(tp.Blockers, "toolchain: "+err.Error())
		return tp, nil
	}
	tp.Env = env
	values, err := r.route.Values(ctx, tree, sp.target, sp.release.Tag, sp.release.Commit)
	if err != nil {
		tp.Status = StatusBlocked
		tp.Blockers = append(tp.Blockers, "values: "+err.Error())
		return tp, nil
	}
	commit, err := r.route.WriteCommit(sp.target)
	if err != nil {
		tp.Status = StatusBlocked
		tp.Blockers = append(tp.Blockers, "commit: "+err.Error())
		return tp, nil
	}
	pre, post := r.route.Steps(sp.target)
	preview, err := renderPreview(previewInput{
		producer: r.producer, consumer: r.route.Consumer, release: sp.release, target: target, line: sp.target.Line,
		checks: stale, steps: append(pre, post...), skipped: r.route.SkippedSteps(sp.target), pins: pins, env: env, userPrefix: in.BranchPrefix,
		values: values, commit: commit,
	})
	if err != nil {
		return TargetPlan{}, fmt.Errorf("render the PR: %w", err)
	}
	tp.Preview = &preview
	return tp, nil
}

// targetOf is the engine's target of a planned one: its branch and line, and the
// holdings the plan has for it.
func (r resolution) targetOf(tp TargetPlan) bump.Target {
	t := bump.Target{Branch: tp.Branch, Line: tp.Line}
	for _, hp := range tp.Holdings {
		for _, h := range r.route.Holdings {
			if h.Name() == hp.Name {
				t.Holdings = append(t.Holdings, h)
			}
			for _, v := range h.Pinned() { // a companion, written with the release its pin resolved
				if v.Name() == hp.Name {
					if t.Pinned == nil {
						t.Pinned = map[*chain.Holding]string{}
					}
					t.Holdings = append(t.Holdings, v)
					t.Pinned[v] = r.companionOf(v, tp.Release).Tag
				}
			}
		}
	}
	return t
}
