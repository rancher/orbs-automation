// Package refreshflag declares --refresh, which every command that proposes pull
// requests takes the same way (docs/specs/PUSH_TO_REPO.md#the-refresh-mode).
package refreshflag

import (
	"github.com/rancher/orbs-automation/internal/gero/clicfg"
	"github.com/spf13/pflag"
)

// Bind declares --refresh on flags and binds it to p: a mode, or always when it is
// given alone. Not given, p stays empty and the refresh setting decides.
func Bind(flags *pflag.FlagSet, p *string, what string) {
	flags.StringVar(p, "refresh", "", "which of your open PRs for this "+what+" to rebuild, each replaced if it differs or is behind: off, conflict, stale or always (alone, always); the default is your settings', off on a workstation and conflict in CI")
	flags.Lookup("refresh").NoOptDefVal = clicfg.RefreshAlways
}
