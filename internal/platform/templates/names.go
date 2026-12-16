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
	LandingNames = []string{"chart", "chartBase", "chartVersion", "heldChartBase", "heldUpstream"}
	// ChangeNames are known once the change is planned.
	ChangeNames = []string{"changedFiles", "changedFrom", "changedTo", "changes", "companions", "key", "marker"}
)

// The names each place reads.
var (
	// ArtifactFileVars: an Artifact's name and file.
	ArtifactFileVars = []string{"tag", "version"}
	// AtVars: a Holding's at.file and at.key.
	AtVars = []string{"line", "stage", "branch"}
	// IntakeVars: a branch block's intake file and key.
	IntakeVars = []string{"chart"}
	// FormVars: a Holding's holds.form, for a release.
	FormVars = []string{"image", "tag", "prefix", "bareTag", "version", "url", "file", "sourceRepo", "commit", "base", "upstream"}
	// SeriesFormVars: a Holding's holds.form, for a series.
	SeriesFormVars = []string{"series", "major", "minor"}
	// EnvVars: an Edit's env.
	EnvVars = []string{"goToolchain", "line", "branch"}
	// EditVars: an Edit's run, with and commitTitle, and its landing's names when it
	// follows one.
	EditVars = FormVars
	// TextVars: a Project's pullRequests title and gero's pull request texts, and the
	// landing's names of a project that holds one.
	TextVars = []string{
		"project", "source", "sourceRepo", "tag", "version", "releaseType", "branch", "targetBranch",
		"consumer", "sourceReleaseURL", "file", "from", "to", "companions", "changes", "marker", "key",
	}
)

// join is the names of several groups, in order, each once.
func join(groups ...[]string) []string {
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
