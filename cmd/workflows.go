package cmd

import (
	"context"
	"os"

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
		Use:   "render [project]",
		Short: "Render a repo's workflow templates for one branch into a directory",
		Long: `Render the workflow templates a repo's gero.yaml names for one of its branches,
into a directory, with no pull request: for working on the templates.

gero.yaml and the templates are read from the upstream's automation-core branch,
else its default branch, and the target branch's go.mod from the upstream; both
are fetched first. Every value that falls behind is resolved now: the k3s
releases, the newest stable gero, and the pin of every uses: line.

Name the target with --branch, or --line for the line's branch. The project is
the repository of the working directory, unless named. Each file is written under
--out at its path, such as <out>/.github/workflows/ci.yaml.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			if len(args) == 1 {
				opts.Project = args[0]
			}
			return workflowsrender.Run(ctx, cmd.OutOrStdout(), settingsFrom(cmd), cwd, opts)
		},
	}
	renderCmd.Flags().StringVar(&opts.Branch, "branch", "", "the target branch")
	renderCmd.Flags().StringVarP(&opts.Line, "line", "l", "", "the line whose branch is the target, such as v2.13")
	renderCmd.Flags().StringVar(&opts.Out, "out", "", "the directory to write the files under (required)")
	_ = renderCmd.MarkFlagRequired("out")
	renderCmd.MarkFlagsMutuallyExclusive("branch", "line")
	renderCmd.MarkFlagsOneRequired("branch", "line")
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
