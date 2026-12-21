package templates

import "slices"

// The names templates read, by the group whose value they are known with, as
// docs/design/CONFIG_SCHEMA.md ("The names") lists them. A name has one value
// wherever it exists, and exists from the point its value is known; a place may
// read every name that exists by then.
var (
	// ReleaseNames are known once the release is chosen.
	ReleaseNames = []string{"tag", "prefix", "bareTag", "version", "releaseType", "commit", "source", "sourceRepo", "sourceReleaseURL"}
	// TargetNames are known once the target branch is chosen.
	TargetNames = []string{"consumer", "consumerRepo", "line", "branch"}
	// ToolchainName is the Go toolchain the target branch pins, worked out only
	// where it is used.
	ToolchainName = "goToolchain"
	// LocationNames are known at one location of a holding.
	LocationNames = []string{"stage"}
	// ArtifactNames are known for one artifact of the release.
	ArtifactNames = []string{"image", "url", "file"}
	// SeriesNames are known for the series a stream has for a line.
	SeriesNames = []string{"series", "major", "minor"}
	// LandingNames are a landing's, worked out on the read side before the plan.
	LandingNames = []string{"chart", ChartPackageName, "chartBase", "chartVersion", "heldChartBase", "heldUpstream"}
	// ChartPackageName is a landing's package, known from its Holding, so a
	// landing's locations and its intake read it too.
	ChartPackageName = "chartPackage"
	// ChangeNames are ship's: known once its change is planned.
	ChangeNames = []string{"changedFiles", "changedFrom", "changedTo", "changes", "companions", "key", "marker"}
	// SyncNames are repo sync's own, of no one release.
	SyncNames = []string{"holdings", "count", "command", "phase", "strategy", "edit", "changes", "key", "marker"}
	// BackportNames are backport's own, of no one release.
	BackportNames = []string{"number", "title", "url", "numbers", "prs", "commits", "skipped", "conflicts", "key", "marker"}
	// WorkflowsSyncNames are gero workflows sync's own, for one target branch.
	WorkflowsSyncNames = []string{"files", "config", "unrendered", "key", "marker"}
	// WorkflowNames are a workflow template's own, known for one target branch
	// (docs/design/WORKFLOWS.md, "What a template reads").
	WorkflowNames = []string{"project", "repo", "k8sMin", "k8sMax", "goMinor", "automationCore", "geroVersion"}
)

// The names each place reads.
var (
	// ArtifactFileVars: an Artifact's name and file.
	ArtifactFileVars = Join(ReleaseNames)
	// AtVars: a Holding's at.file and at.key.
	AtVars = Join(TargetNames, LocationNames)
	// LandingAtVars: the at.file and at.key of a Holding with a landing.
	LandingAtVars = Join(AtVars, []string{ChartPackageName})
	// IntakeVars: a branch block's intake file and key.
	IntakeVars = Join(TargetNames, []string{"chart", ChartPackageName})
	// FormVars: a Holding's holds.form, for a release.
	FormVars = Join(ReleaseNames, TargetNames, ArtifactNames)
	// SeriesFormVars: a Holding's holds.form, for a series, which is written with
	// no release.
	SeriesFormVars = Join(TargetNames, SeriesNames)
	// EnvVars: an Edit's env.
	EnvVars = Join(ReleaseNames, TargetNames, []string{ToolchainName})
	// EditVars: an Edit's run, with and commitTitle, and its landing's names when it
	// follows one.
	EditVars = Join(ReleaseNames, TargetNames, ArtifactNames)
	// TextVars: a Project's pullRequests title and gero's pull request texts, and the
	// landing's names of a project that holds one.
	TextVars = Join(ReleaseNames, TargetNames, ChangeNames)
	// PrefixVars: a Project's pullRequests.branchPrefix, and the user file's: the
	// names every command that makes a branch knows.
	PrefixVars = Join(TargetNames)
	// WorkflowVars: a workflow template, for one target branch.
	WorkflowVars = Join([]string{"line", "branch"}, SeriesNames, []string{ToolchainName}, WorkflowNames)
	// WorkflowResolvers: the resolvers a workflow template may use.
	WorkflowResolvers = []string{ResolverAction, ResolverK3s}
)

// Join is the names of several groups, in order, each once.
func Join(groups ...[]string) []string {
	var out []string
	for _, g := range groups {
		for _, name := range g {
			if !slices.Contains(out, name) {
				out = append(out, name)
			}
		}
	}
	return out
}
