package bump

import (
	"context"
	"testing"

	"github.com/rancher/orbs-automation/internal/chain/chaintest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAStepReadsTheReleasesAndTheTargetsNames(t *testing.T) {
	var order []string
	route := orderRoute(t, &order, nil,
		d("Edit", "bump", "{holding: cons-chart}", "  postEdit:\n    - {run: [echo, \"<% source %>\", \"<% sourceRepo %>\", \"<% consumer %>\", \"<% consumerRepo %>\", \"<% line %>\", \"<% branch %>\", \"<% releaseType %>\", \"<% sourceReleaseURL %>\", \"<% file %>\"]}\n"))

	_, err := route.Run(bg, files{"pkg.yaml": consPackage}, &recorder{order: &order}, Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings[1:2]}, "v1.0.1-rc.1", "abc", "/work", nil)

	require.NoError(t, err)
	assert.Equal(t, []string{"run echo prod acme/prod cons acme/cons v2.16 dev-v2.16 prerelease https://github.com/acme/prod/releases/tag/v1.0.1-rc.1 prod-1.0.1-rc.1.tgz"}, order)
}

func TestAnEnvReadsTheReleasesAndTheTargetsNames(t *testing.T) {
	var order []string
	route := orderRoute(t, &order, nil,
		d("Edit", "bump", "{holding: cons-chart}", "  env: {NOTE: \"<% source %>-<% version %> for <% consumer %> on <% branch %>\"}\n  postEdit:\n    - {run: x}\n"))

	got, err := route.EnvOf(bg, files{}, Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings[1:2]}, "v1.0.1")

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"NOTE": "prod-1.0.1 for cons on dev-v2.16"}, got)
}

func TestALocationReadsTheTargetsNames(t *testing.T) {
	h := holdings(t, "img\n  at: {file: '<% consumerRepo %>/<% consumer %>/<% line %>.yaml', key: .a}\n  holds: {kind: release}\n")[0]

	places, err := PlacesOf(h, "v2.16", "main")

	require.NoError(t, err)
	assert.Equal(t, "acme/cons/cons/v2.16.yaml", places[0].File)
}

func TestAnArtifactsFileReadsTheReleasesNames(t *testing.T) {
	g := chaintest.Load(t,
		chaintest.Lines("v2.16"),
		chaintest.Doc("Project", "prod", "", "  repo: {name: acme/prod, managedBy: orbs}\n"),
		chaintest.Doc("Stream", "prod", "{project: prod}", "  universal: true\n"),
		chaintest.Doc("Artifact", "bin", "{stream: prod}", "  kind: file\n  name: \"<% source %>-<% version %>-<% releaseType %>.tgz\"\n"),
		chaintest.Doc("Project", "cons", "", "  repo: {name: acme/cons}\n"),
		chaintest.Doc("Holding", "h", "{project: cons, artifact: bin}", "  at: {file: f.yaml, key: url}\n  holds: {kind: release, form: \"<% url %>\"}\n"),
	)

	rel, err := ReleaseOf(g.Holdings()[0], "v1.2.0", "abc")

	require.NoError(t, err)
	assert.Equal(t, "prod-1.2.0-stable.tgz", rel.File)
}

func TestAUsedStepsStepsRunInPlaceWithItsInputs(t *testing.T) {
	var order []string
	route := orderRoute(t, &order, nil,
		d("Step", "tidy", "", "  inputs: [note]\n  steps:\n    - {run: [echo, \"<% note %>\", \"<% source %>\"], joinNext: true}\n    - {run: [make, clean], commitTitle: \"Refresh <% note %>\"}\n"),
		d("Edit", "bump", "{holding: cons-chart}", "  postEdit:\n    - {run: [first]}\n    - {uses: {name: tidy, with: {note: \"v<% version %>\"}}}\n    - {run: [last]}\n"))
	var units []Unit

	_, err := route.Run(bg, files{"pkg.yaml": consPackage}, &recorder{order: &order}, Target{Branch: "dev-v2.16", Line: "v2.16", Holdings: route.Holdings[1:2]}, "v1.0.1", "abc", "/work", func(_ context.Context, u Unit) error {
		units = append(units, u)
		return nil
	})

	require.NoError(t, err)
	assert.Equal(t, []string{"run first", "run echo v1.0.1 prod", "run make clean", "run last"}, order)
	require.Len(t, units, 5, "the write and the four steps")
	assert.True(t, units[2].JoinNext, "the Step's echo joins the next commit")
	assert.Equal(t, "Refresh v1.0.1", units[3].Title)
}
