package cmd

import (
	"fmt"
	"os"

	"github.com/rancher/orbs-automation/internal/cli/cdpath"
	"github.com/spf13/cobra"
)

// addCd adds the command to root.
func addCd(root *cobra.Command) {
	root.AddCommand(&cobra.Command{
		Use:   "cd <name|owner/name>",
		Short: "Print the directory of a project's local clone, for a shell function to cd into",
		Long: `Print the local clone of a project, found only by your own config: a
repos.paths entry, else a clone under a repos.search directory (matched by
remote URL). The repository you are in plays no part, so the project is always
named, by its config name, an alias, or owner/name slug.

A program cannot change its parent shell's directory, so this only prints the
path. gero shell install adds a gero function to your shell profile that
makes gero cd <project> move you there; by hand it is

  cd "$(gero cd <project>)"

The command fails when the project is not in the central config, or has no
clone, or several equally good ones.`,
		Example: `  # Print where a project is cloned
  gero cd scc-operator

  # Move there, without the gero function gero shell install adds
  cd "$(gero cd scc-operator)"`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			out, err := cdpath.Path(settingsFrom(cmd), cwd, args)
			if err != nil {
				return err
			}
			_, err = fmt.Fprint(cmd.OutOrStdout(), out)
			return err
		},
	})
}
