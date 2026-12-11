// Package shipflags declares the flags that gero ship and gero ci:ship share.
// It is in cmd/ because a flag set is the CLI framework's: internal/cli does not
// import it.
package shipflags

import (
	"github.com/rancher/orbs-automation/internal/cli/ship"
	"github.com/rancher/orbs-automation/internal/gero/clicfg"
	"github.com/spf13/cobra"
)

// Bind declares on cmd the flags that gero ship and gero ci:ship share, and binds
// them to in. What is only the workstation's to say (asking, pushing or not,
// where to push) is declared by gero ship alone.
func Bind(cmd *cobra.Command, in *ship.Options) {
	flags := cmd.Flags()
	flags.StringVar(&in.To, "to", "", "the consumer to ship to, when the project ships to several")
	flags.StringSliceVarP(&in.Lines, "line", "l", nil, "ship only to this Rancher line of the consumer (v2.15), on whichever branch it keeps that line, instead of every line the release goes to; repeat it or separate lines with commas for several")
	flags.BoolVarP(&in.Prerelease, "prerelease", "r", false, "let prereleases count")
	flags.BoolVar(&in.AllowDowngrade, "allow-downgrade", false, "ship a release older than what the consumer holds")
	flags.BoolVarP(&in.Preview, "preview", "p", false, "print the commit message, the PR body and the commit each step would make too")
	flags.StringVar(&in.Refresh, "refresh", "", "which of your open PRs for this release to rebuild, each replaced if it differs or is behind: off, conflict, stale or always (alone, always); the default is your settings', off on a workstation and conflict in CI")
	flags.Lookup("refresh").NoOptDefVal = clicfg.RefreshAlways
}
