// Package workflowssync holds the logic of gero workflows sync: what the
// command asks of the workflowssync domain and how it reports what came of it.
// It is framework-free: cmd/ owns the cobra wiring.
package workflowssync

import (
	"context"
	"errors"
	"io"
	"log/slog"

	"github.com/rancher/orbs-automation/internal/gero/clicfg"
	domain "github.com/rancher/orbs-automation/internal/workflowssync"
)

// ErrFailed is returned, with the report still written, when a branch could
// not be rendered or its pull request failed.
var ErrFailed = errors.New("some branches failed")

// Options is what the user asked to sync; the command fills it from its
// arguments and flags.
type Options struct {
	Project   string   // by config name or slug; "" for the repository of the working directory
	Lines     []string // limit the run to these targets, each a line or its branch
	ConfigRef string
	Gero      string // the version of this gero, as it was built
	Preview   bool   // print the commit message and PR body too
	NoPush    bool
	PushTo    string
	// Refresh is --refresh: a refresh mode, or empty when it was not given, which
	// leaves it to the settings.
	Refresh string
	Yes     bool
	// Interactive says In is a terminal the question can be asked on.
	Interactive bool
	In          io.Reader
}

// Run renders each target branch and proposes what differs, one pull request
// for each branch, and writes the report to w, as text or as one document in
// json, even when the error returned is ErrFailed.
func Run(ctx context.Context, w io.Writer, log *slog.Logger, s clicfg.Settings, cwd string, opts Options) error {
	return errors.New("not built")
}

// report writes what a sync would do or did, as text or as one json document.
func report(w io.Writer, format string, p domain.Plan, full bool) error {
	return nil
}

// failed is ErrFailed when a branch could not be rendered, or its commit, push
// or pull request failed.
func failed(p domain.Plan) error {
	return nil
}
