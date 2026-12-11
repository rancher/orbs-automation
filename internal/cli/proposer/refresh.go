package proposer

import (
	"fmt"

	"github.com/rancher/orbs-automation/internal/gero/clicfg"
	"github.com/rancher/orbs-automation/internal/proposal"
)

// RefreshMode is the refresh mode of a run: --refresh when it was given (flag is
// not empty), else the refresh setting, which has the context's default. A value
// that is not a mode is an error naming where it came from.
func RefreshMode(s clicfg.Settings, flag string) (proposal.RefreshMode, error) {
	if flag != "" {
		m, err := proposal.ParseRefreshMode(flag)
		if err != nil {
			return proposal.RefreshOff, fmt.Errorf("--refresh: %w", err)
		}
		return m, nil
	}
	m, err := proposal.ParseRefreshMode(s.Refresh)
	if err != nil {
		return proposal.RefreshOff, fmt.Errorf("refresh: %w", err)
	}
	return m, nil
}
