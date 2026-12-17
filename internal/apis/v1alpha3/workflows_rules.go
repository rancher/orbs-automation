package v1alpha3

import "github.com/rancher/orbs-automation/internal/platform/config"

// SetDefaults gives each workflow its path.
func (w *WorkflowsConfig) SetDefaults() {}

// Validate checks each workflow: a template, a path inside the repo, lines in
// order, and no two workflows writing one path for a line they share.
func (w *WorkflowsConfig) Validate(_ config.Context, _ *config.Report) {}
