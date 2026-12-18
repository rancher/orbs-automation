package cmd

import (
	"context"
	"os"

	"github.com/rancher/orbs-automation/cmd/refreshflag"
	"github.com/rancher/orbs-automation/cmd/version"
	"github.com/rancher/orbs-automation/internal/cli/logging"
	"github.com/rancher/orbs-automation/internal/cli/termfacts"
	"github.com/rancher/orbs-automation/internal/cli/workflowsrender"
	"github.com/rancher/orbs-automation/internal/cli/workflowssync"
	"github.com/rancher/orbs-automation/internal/gero/errs"
	"github.com/spf13/cobra"
)

// addWorkflows adds the command to root.
func addWorkflows(root *cobra.Command) {
	workflowsCmd := &cobra.Command{
		Use:   "workflows",
		Short: "Render and check workflows in target repositories",
	}
	var opts workflowsrender.Options
	renderCmd := &cobra.Command{
		Use:   "render [project] <line>",
		Short: "Render a repo's workflow templates for one branch into a directory",
		Long: `Render the workflow templates a repo's gero.yaml names for one of its branches,
into a directory, with no pull request: for working on the templates.

gero.yaml and the templates are read from the upstream's automation-core branch,
else its default branch, and the target branch's go.mod from the upstream; both
are fetched first. Every value that falls behind is resolved now: what each
resolver names, such as an action's newest stable release, and the newest
stable gero.

The target is one of the Project's release lines (v2.15, or 2.15), or a branch
of it (release/v2.15, main). With two arguments the first is the Project;
otherwise it is the repository of the working directory. Each file is written
at its path in the clone of the Project, whichever branch it has checked out, or
under --out, such as <out>/.github/workflows/ci.yaml.

--config-ref reads gero.yaml and the templates from a revision of the clone
instead, such as a local branch with a template change, without fetching it. The
files call the repo's own actions at that commit only when the upstream's
automation-core branch holds it; otherwise at automation-core, the branch, so
every ref resolves on the host. Those files are for comparing with the branch,
not for committing, and the report says so.`,
		Example: `  # The main branch, written into the clone in the working directory
  gero workflows render main

  # A template change on a local branch, not pushed yet
  gero workflows render main --config-ref my-change --out /tmp/render

  # A line of a named project, by its line
  gero workflows render backup-restore-operator v2.15 --out /tmp/render`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			if len(args) == 2 {
				opts.Project, args = args[0], args[1:]
			}
			opts.Target = args[0]
			opts.Gero = version.Version
			return workflowsrender.Run(ctx, cmd.OutOrStdout(), settingsFrom(cmd), cwd, opts)
		},
	}
	renderCmd.Flags().StringVar(&opts.ConfigRef, "config-ref", "", "read gero.yaml and the templates from this revision of the clone, such as HEAD or a branch, instead of the upstream's")
	renderCmd.Flags().StringVar(&opts.Out, "out", "", "the directory to write the files under, instead of the clone")
	workflowsCmd.AddCommand(
		renderCmd,
		workflowsSyncCommand(),
		&cobra.Command{
			Use:   "verify",
			Short: "Check rendered workflows for drift",
			RunE: func(*cobra.Command, []string) error {
				return errs.NotImplemented("gero workflows verify",
					"Read-only. Compares a target repository's rendered workflows with the canonical "+
						"templates and reports any drift.")
			},
		},
	)
	root.AddCommand(workflowsCmd)
}

// workflowsSyncCommand is gero workflows sync: render each target branch and propose
// what differs, one pull request for each branch.
func workflowsSyncCommand() *cobra.Command {
	var opts workflowssync.Options
	cmd := &cobra.Command{
		Use:   "sync [project] [line]",
		Short: "Render a repo's workflows for each of its branches and open a pull request where they differ",
		Long: `Render the workflow templates a repo's gero.yaml names for each of its target
branches, or one, as gero workflows render does, compare them with what the
upstream's branch holds, and open one pull request for each branch whose files
differ. It writes every rendered file and GERO.md in one commit.

A file that the branch's GERO.md lists and that no entry renders for it any more
is left in place, and named in the pull request for a reviewer to remove.

The target is one of the Project's release lines (v2.15, or 2.15), or a branch
of it (release/v2.15, main), as gero workflows render takes it; leave it out to
sync every target. With two arguments the first is the Project, by its config
name or owner/name slug; otherwise it is the repository of the working directory.
A lone argument that is no target of that repository, or given outside one, is
the Project, and every target of it is synced.

--config-ref reads gero.yaml and the templates from a revision of the clone, as
gero workflows render does. When the upstream's automation-core branch lacks
that commit, the files call the repo's own actions at automation-core, the
branch, and the pull request says so: they work once it holds the change, so the
pull requests to the branches can be opened beside the one to automation-core.
The next sync pins them to a commit.

It works as gero repo sync does: in your own clone, on a new branch (or a
worktree when the clone is dirty); it asks once before it pushes the branches and
opens the pull requests, and --yes goes on without asking. A later sync that
renders other files closes your own earlier pull request for the branch.
--no-push stops after the commits and --dry-run does everything but write.
--refresh says whether your pull request that is already open is rebuilt: off,
conflict, stale or always; --refresh alone is always.`,
		Example: `  # What a sync of the repo you are in would do, with the pull request texts
  gero workflows sync --dry-run --preview

  # The main branch of the repo you are in
  gero workflows sync main

  # Every branch of a named project
  gero workflows sync backup-restore-operator

  # One line of a named project
  gero workflows sync backup-restore-operator v2.15

  # Pull requests from a template change beside its automation-core pull request
  gero workflows sync --config-ref my-change`,
		Args: cobra.MaximumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			if len(args) == 2 {
				opts.Project, args = args[0], args[1:]
			}
			if len(args) == 1 {
				opts.Target = args[0]
			}
			s := settingsFrom(cmd)
			opts.Yes = opts.Yes || s.NonInteractive
			opts.Gero = version.Version
			log := logging.New(cmd.ErrOrStderr(), s.LogLevel, s.CI)
			opts.In, opts.Interactive = cmd.InOrStdin(), termfacts.IsTerminal(os.Stdin)
			return workflowssync.Run(ctx, cmd.OutOrStdout(), log, s, cwd, opts)
		},
	}
	flags := cmd.Flags()
	flags.StringVar(&opts.ConfigRef, "config-ref", "", "read gero.yaml and the templates from this revision of the clone, such as HEAD or a branch, instead of the upstream's")
	flags.BoolVarP(&opts.Preview, "preview", "p", false, "print the commit message and the PR body too")
	flags.StringVarP(&opts.PushTo, "push-to", "T", "", "push the branches to the fork or the upstream, instead of what your settings say")
	flags.BoolVarP(&opts.Yes, "yes", "y", false, "go on without asking before pushing branches and opening PRs")
	flags.BoolVar(&opts.Yes, "non-interactive", false, "the same as --yes: never ask")
	flags.BoolVar(&opts.NoPush, "no-push", false, "commit on a branch in your clone for review, but do not push or open a PR")
	refreshflag.Bind(flags, &opts.Refresh, "sync")
	return cmd
}
