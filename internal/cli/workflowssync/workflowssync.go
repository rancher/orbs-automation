// Package workflowssync holds the logic of gero workflows sync: what the
// command asks of the workflowssync domain and how it reports what came of it.
// It is framework-free: cmd/ owns the cobra wiring.
package workflowssync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/rancher/orbs-automation/internal/cli/proposer"
	"github.com/rancher/orbs-automation/internal/gero/clicfg"
	"github.com/rancher/orbs-automation/internal/platform/goreleases"
	"github.com/rancher/orbs-automation/internal/proposal"
	"github.com/rancher/orbs-automation/internal/ui"
	domain "github.com/rancher/orbs-automation/internal/workflowssync"
	"github.com/rancher/orbs-automation/internal/workspace"
)

// ErrFailed is returned, with the report still written, when a branch could
// not be rendered or its pull request failed.
var ErrFailed = errors.New("some branches failed")

// Options is what the user asked to sync; the command fills it from its
// arguments and flags.
type Options struct {
	Project   string // by config name or slug; "" for the repository of the working directory
	Target    string // limit the run to this target, a line or its branch; "" for every target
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
	if err := checkFormat(s.Output); err != nil {
		return err
	}
	refresh, err := proposer.RefreshMode(s, opts.Refresh)
	if err != nil {
		return err
	}
	ctx, ex, cleanup, err := proposer.Build(ctx, w, log, s, proposer.Options{NoPush: opts.NoPush, Yes: opts.Yes, Interactive: opts.Interactive, In: opts.In})
	if err != nil {
		return err
	}
	defer cleanup()
	home, _ := os.UserHomeDir()
	in := domain.Input{
		Project: opts.Project, Target: opts.Target, ConfigRef: opts.ConfigRef, Gero: opts.Gero, Team: s.Team,
		BranchPrefix: s.BranchPrefix, DefaultBranchPrefix: s.DefaultBranchPrefix(),
		DryRun: s.DryRun, NoPush: opts.NoPush, PushTo: opts.PushTo, CI: s.CI, Refresh: refresh,
	}
	ws := proposer.Workspace{Workspace: workspace.Open(s, cwd)}
	plan, err := domain.Run(ctx, ws, goreleases.Client{CacheDir: clicfg.CacheDir(os.Getenv, home)}, in, ex)
	if errors.Is(err, workspace.ErrNotProject) {
		return fmt.Errorf("%w: name the project to sync as the first argument", err)
	}
	if err != nil && len(plan.Branches) == 0 {
		return err
	}
	if rerr := report(w, s.Output, plan, opts.Preview); rerr != nil {
		return rerr
	}
	if err != nil {
		return err
	}
	return failed(plan)
}

func checkFormat(format string) error {
	if format != clicfg.OutputText && format != clicfg.OutputJSON {
		return fmt.Errorf("output format %q is not supported by workflows sync: use text or json", format)
	}
	return nil
}

// report writes what a sync would do or did, as text or as one json document.
func report(w io.Writer, format string, p domain.Plan, full bool) error {
	if err := checkFormat(format); err != nil {
		return err
	}
	if format == clicfg.OutputJSON {
		b, err := json.MarshalIndent(p, "", "  ")
		if err != nil {
			return err
		}
		_, err = w.Write(append(b, '\n'))
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Workflows sync: %s, from %s at %s\n", p.Project, p.ConfigBranch, short(p.ConfigCommit))
	if p.ConfigRef != "" && p.AutomationCore != p.ConfigCommit {
		fmt.Fprintf(&b, "warning: the config was read from %s, which the upstream's %[2]s does not hold: the files call the repo's own actions at %[2]s, the branch, and work once it holds the change\n",
			p.ConfigRef, p.AutomationCore)
	}
	table := [][]string{{"  LINE", "BRANCH", "STATUS"}}
	for _, br := range p.Branches {
		table = append(table, []string{"  " + br.Line, br.Branch, status(br)})
	}
	b.WriteString(ui.Align(table, nil))
	for _, br := range p.Branches {
		if br.Preview == nil && br.Result == nil {
			continue
		}
		b.WriteString("\n" + br.Branch + "\n")
		if pv := br.Preview; pv != nil {
			b.WriteString("  branch  " + pv.Branch + "\n  title   " + pv.Title + "\n")
			if full {
				b.WriteString("\n" + indent(pv.CommitMessage) + "\n\n" + indent(pv.Body) + "\n\n")
			}
		}
		if len(br.Unrendered) > 0 {
			b.WriteString("  no longer rendered, left in place: " + strings.Join(br.Unrendered, ", ") + "\n")
		}
		if r := br.Result; r != nil {
			b.WriteString("  " + string(r.Status))
			if r.PR != nil {
				fmt.Fprintf(&b, " #%d %s", r.PR.Number, r.PR.URL)
			}
			b.WriteString("\n")
			if r.Note != "" {
				b.WriteString("  " + r.Note + "\n")
			}
			if r.Error != "" {
				b.WriteString("  " + r.Error + "\n")
			}
			for _, c := range r.Commits {
				b.WriteString("  commit " + short(c.Hash) + " " + c.Subject + "\n")
			}
			for _, sup := range r.Superseded {
				fmt.Fprintf(&b, "  closed #%d, replaced by this\n", sup.Number)
			}
			for _, warning := range r.Warnings {
				b.WriteString("  " + warning + "\n")
			}
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// status is how a branch stands, in a few words.
func status(br domain.Branch) string {
	switch br.Status {
	case domain.StatusUpToDate:
		return "current"
	case domain.StatusFailed:
		return "failed: " + br.Error
	}
	var added, changed int
	for _, f := range br.Files {
		if f.Change == domain.Added {
			added++
		} else {
			changed++
		}
	}
	var parts []string
	if added > 0 {
		parts = append(parts, fmt.Sprintf("%d added", added))
	}
	if changed > 0 {
		parts = append(parts, fmt.Sprintf("%d changed", changed))
	}
	return strings.Join(parts, ", ")
}

// failed is ErrFailed when a branch could not be rendered, or its commit, push
// or pull request failed.
func failed(p domain.Plan) error {
	for _, br := range p.Branches {
		if br.Status == domain.StatusFailed || (br.Result != nil && (br.Result.Status == proposal.ResultFailed || br.Result.Status == proposal.ResultBlocked)) {
			return ErrFailed
		}
	}
	return nil
}

func short(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	return commit
}

// indent puts a block of text under its heading.
func indent(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = "    " + l
		}
	}
	return strings.Join(lines, "\n")
}
