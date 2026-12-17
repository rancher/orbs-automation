package cmd

import (
	"context"
	"os"

	"github.com/rancher/orbs-automation/cmd/version"
	"github.com/rancher/orbs-automation/internal/cli/workflowsrender"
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
are fetched first. Every value that falls behind is resolved now: the k3s
releases, the newest stable gero, and the pin of every uses: line.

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
		&cobra.Command{
			Use:   "sync",
			Short: "Render canonical workflows into a target repository",
			RunE: func(*cobra.Command, []string) error {
				return errs.NotImplemented("gero workflows sync",
					"Renders the canonical workflows into .github/workflows/ of a target repository, "+
						"shows a dry-run diff first, then opens a PR or commits the changes. Honors --dry-run.")
			},
		},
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
