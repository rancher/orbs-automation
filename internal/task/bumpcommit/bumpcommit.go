// Package bumpcommit is the task that applies one change set to a prepared
// branch and commits it: the edit and its commits are never separated. One
// action, run alone or as a step of a longer process (docs/specs/PROJECT_LAYOUT.md,
// Tasks).
package bumpcommit

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/rancher/orbs-automation/internal/bump"
	"github.com/rancher/orbs-automation/internal/gero/workdir"
	"github.com/rancher/orbs-automation/internal/platform/git/gitcli"
)

// ErrNothingChanged is returned when the edit and the steps left nothing to
// commit, so the branch was already up to date.
var ErrNothingChanged = errors.New("the edit changed nothing")

// Input is the change to apply, and where.
type Input struct {
	// Work is the branch to edit and commit in, as createbranch made it.
	Work    *workdir.Work
	Route   bump.Route  // the holdings of the producer in the consumer, with their edits
	Target  bump.Target // the consumer branch and the holdings written there
	Tag     string      // the release being shipped
	Commit  string      // the commit the tag is at
	Message string      // the commit message of the edit
	// StepMessage is the commit message for a step that changed files. Without it
	// the message is just what ran.
	StepMessage func(bump.Unit) (string, error)
	// StrategyMessage is the commit message for a strategy that changed files.
	// Without it the message says which strategy ran and what it changed.
	StrategyMessage func(bump.Unit) (string, error)
	// OnCommit, when set, is called with each commit as it is made.
	OnCommit func(workdir.CommitInfo)
	Name     string // the commit's author and committer, or empty for the clone's git config
	Email    string
	Sign     *bool // nil leaves it to git (commit.gpgSign)
}

// Output is what the run did.
type Output struct {
	Commits []workdir.CommitInfo // the commits made, oldest first
	Changes []bump.Change        // what the holdings and the strategies changed
}

// Tip is the newest commit, or "" when there is none.
func (o Output) Tip() string {
	if len(o.Commits) == 0 {
		return ""
	}
	return o.Commits[len(o.Commits)-1].Hash
}

// Run runs the engine's lifecycle in the work directory (the pre-edit steps, the
// write of the holdings, the strategies and the post-edit steps) and commits after
// each of them that changed files: the write and a strategy with Message, a step
// with StepMessage, and a strategy with StrategyMessage. A unit that changes nothing makes no commit. A step that fails
// is the engine's *StepError, and the caller aborts the work, which removes the
// commits made so far. A run in which nothing changed is ErrNothingChanged.
func Run(ctx context.Context, runner bump.StepRunner, in Input) (Output, error) {
	w := in.Work
	var commits []workdir.CommitInfo
	after := func(ctx context.Context, u bump.Unit) error {
		if u.JoinNext {
			return nil // what the step changed stays in the tree, and the next commit takes it
		}
		message := in.Message
		switch u.Kind {
		case bump.UnitStep:
			var err error
			if message, err = messageFor(in, u); err != nil {
				return fmt.Errorf("the commit message for %s: %w", strings.Join(u.Run, " "), err)
			}
		case bump.UnitStrategy:
			var err error
			if message, err = strategyMessageFor(in, u); err != nil {
				return fmt.Errorf("the commit message for the %s strategy: %w", u.Strategy, err)
			}
		}
		message = bump.WithTitle(message, u.Title) // the title the config gives, with gero's body
		hash, err := w.Commit(ctx, workdir.GitCommit{Message: message, Name: in.Name, Email: in.Email, Sign: in.Sign})
		if errors.Is(err, gitcli.ErrNothingToCommit) {
			return nil
		}
		if err != nil {
			return err
		}
		subject, _, _ := strings.Cut(message, "\n")
		commit := workdir.CommitInfo{Hash: hash, Subject: subject}
		// The files are for the report. A failure to list them leaves them out and
		// never fails a commit that was made.
		if files, err := w.CommitFiles(ctx, hash); err == nil {
			commit.Files = files
		}
		commits = append(commits, commit)
		if in.OnCommit != nil {
			in.OnCommit(commit)
		}
		return nil
	}
	res, err := in.Route.Run(ctx, bump.DirTree(w.Dir), runner, in.Target, in.Tag, in.Commit, w.Dir, after)
	if err != nil {
		return Output{}, err
	}
	if len(commits) == 0 {
		return Output{}, ErrNothingChanged
	}
	return Output{Commits: commits, Changes: res.Changes}, nil
}

// messageFor is the commit message of a step, from StepMessage or, when there
// is none, just what ran.
func messageFor(in Input, u bump.Unit) (string, error) {
	if in.StepMessage == nil {
		return "Run `" + strings.Join(u.Run, " ") + "`", nil
	}
	return in.StepMessage(u)
}

// strategyMessageFor is the commit message of a strategy, from StrategyMessage or,
// when there is none, which strategy ran and what it changed.
func strategyMessageFor(in Input, u bump.Unit) (string, error) {
	if in.StrategyMessage != nil {
		return in.StrategyMessage(u)
	}
	message := "Run " + u.Strategy
	if len(u.Changes) > 0 {
		lines := make([]string, len(u.Changes))
		for i, c := range u.Changes {
			lines[i] = "- " + c.Description
		}
		message += "\n\n" + strings.Join(lines, "\n")
	}
	return message, nil
}
