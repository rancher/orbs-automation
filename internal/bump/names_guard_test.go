package bump

import (
	"context"
	"strings"
	"testing"

	"github.com/rancher/orbs-automation/internal/apis/v1alpha3"
	"github.com/rancher/orbs-automation/internal/chain/chaintest"
	"github.com/rancher/orbs-automation/internal/platform/templates"
	"github.com/stretchr/testify/require"
)

// everyName is a template that reads each of the names given once: a place that
// renders it supplies every name the account lets it read.
func everyName(names ...[]string) string {
	var parts []string
	for _, n := range templates.Join(names...) {
		parts = append(parts, "<% "+n+" %>")
	}
	return strings.Join(parts, "_")
}

// The account of names (templates/names.go) says what each place may read; these
// render each place with every name it allows, through the engine's own renderers,
// so a name that validation accepts and a renderer does not supply fails here.
func TestEachPlaceOfTheEngineRendersEveryNameTheAccountLetsItRead(t *testing.T) {
	t.Run("an Edit's steps and env, of a landing, its location and its intake", func(t *testing.T) {
		location, err := templates.Render(everyName(templates.LandingAtVars)+".yaml", map[string]string{
			"consumer": "charts", "consumerRepo": "acme/charts", "line": "v2.15", "branch": "dev-v2.15", "stage": "dev", templates.ChartPackageName: "prod",
		})
		require.NoError(t, err)
		g := chaintest.Load(t,
			chaintest.Lines("v2.16", "v2.15"),
			chaintest.Doc("Project", "prod", "", "  repo: {name: acme/prod, managedBy: orbs}\n"),
			chaintest.Doc("Stream", "prod", "{project: prod}", "  lines: [{line: v2.15, series: \"1.x\"}]\n"),
			chaintest.Doc("Artifact", "chart", "{stream: prod}", "  kind: helmChart\n  name: prod\n"),
			chaintest.Doc("Project", "charts", "", "  repo: {name: acme/charts}\n  branches:\n    layout: perLine\n    stages: [dev]\n    lines: [{line: v2.15, branch: {dev: dev-v2.15}}]\n"+
				"    intake: {helmChart: {version: {file: \""+everyName(templates.IntakeVars)+".yaml\", key: version}}}\n"),
			chaintest.Doc("Stream", "chart", "{project: charts}", "  scheme: chartVersion\n  lines: [{line: v2.15, floor: 110}]\n"),
			chaintest.Doc("Holding", "lands", "{project: charts, artifact: chart}", "  at: {file: '"+everyName(templates.LandingAtVars)+".yaml', key: url}\n  holds: {kind: release, form: \"<% url %>\", stage: dev, accept: all}\n  landing: {pattern: upstreamPatch}\n"),
			chaintest.Doc("Edit", "e", "{holding: lands}", "  env: {NOTE: \""+everyName(templates.EnvVars)+"\"}\n"+
				"  postEdit:\n    - {run: [echo, \""+everyName(templates.EditVars, v1alpha3.LandingNames)+"\"], commitTitle: \""+everyName(templates.EditVars, v1alpha3.LandingNames)+"\"}\n"),
		)
		e, err := NewEngine(Builtin(), g)
		require.NoError(t, err)
		e.ReadReleaseFilesWith(releaseFiles{"https://github.com/acme/prod/releases/download/v1.0.1/prod-1.0.1.tgz": chartArchive(t, ">= 2.15.0-0")})
		route := e.RoutesFrom(g.Project("prod"))[0]
		targets, err := route.TargetsFor("v2.15")
		require.NoError(t, err)
		intake, err := templates.Render(everyName(templates.IntakeVars)+".yaml", map[string]string{
			"consumer": "charts", "consumerRepo": "acme/charts", "line": "v2.15", "branch": "dev-v2.15", "chart": "prod", templates.ChartPackageName: "prod",
		})
		require.NoError(t, err)
		tree := files{
			location: "url: https://github.com/acme/prod/releases/download/v1.0.0/prod-1.0.0.tgz\n",
			intake:         "version: 110.0.0\n",
			"go.mod":       "module m\n\ngo 1.26.3\n",
		}

		_, err = route.EnvOf(bg, tree, targets[0], "v1.0.1")
		require.NoError(t, err, "env")
		_, err = route.Run(bg, tree, &recorder{order: &[]string{}}, targets[0], "v1.0.1", "abc", "/work", func(context.Context, Unit) error { return nil })
		require.NoError(t, err, "steps, their commits and the intake")
	})
	t.Run("a location", func(t *testing.T) {
		h := holdings(t, "img\n  at: {file: '"+everyName(templates.AtVars)+".yaml', key: .a}\n  holds: {kind: release, stage: dev}\n")[0]

		_, err := PlacesOf(h, "v2.16", "dev-v2.16")
		require.NoError(t, err)
	})
	t.Run("a form", func(t *testing.T) {
		h := holdings(t, "img\n  at: {file: f.yaml, key: .a}\n  holds: {kind: release, form: \""+everyName(templates.FormVars)+"\"}\n")[0]
		rel, err := ReleaseOf(h, "v1.0.1", "abc")
		require.NoError(t, err)

		_, err = FormOf(h, rel, "v2.16", "main")
		require.NoError(t, err)
	})
	t.Run("a series form", func(t *testing.T) {
		h := seriesHolding(t, everyName(templates.SeriesFormVars), ", lines: {until: v2.14}")

		_, err := SeriesFormOf(h, "v2.14", "rel-v2.14")
		require.NoError(t, err)
	})
	t.Run("an artifact's file", func(t *testing.T) {
		g := chaintest.Load(t,
			chaintest.Lines("v2.16"),
			chaintest.Doc("Project", "prod", "", "  repo: {name: acme/prod, managedBy: orbs}\n"),
			chaintest.Doc("Stream", "prod", "{project: prod}", "  universal: true\n"),
			chaintest.Doc("Artifact", "bin", "{stream: prod}", "  kind: file\n  name: \""+everyName(templates.ArtifactFileVars)+".tgz\"\n"),
			chaintest.Doc("Project", "cons", "", "  repo: {name: acme/cons}\n"),
			chaintest.Doc("Holding", "h", "{project: cons, artifact: bin}", "  at: {file: f.yaml, key: url}\n  holds: {kind: release, form: \"<% url %>\"}\n"),
		)

		_, err := ReleaseOf(g.Holdings()[0], "v1.0.1", "abc")
		require.NoError(t, err)
	})
}
