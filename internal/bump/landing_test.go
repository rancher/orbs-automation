package bump

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"testing"

	"github.com/rancher/orbs-automation/internal/apis/v1alpha3"
	"github.com/rancher/orbs-automation/internal/chain/chaintest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// chartArchive is a chart archive whose Chart.yaml states a Rancher range.
func chartArchive(t *testing.T, rancherVersion string) []byte {
	t.Helper()
	body := "name: prod\nannotations:\n  catalog.cattle.io/rancher-version: \"" + rancherVersion + "\"\n"
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	require.NoError(t, tw.WriteHeader(&tar.Header{Name: "prod/Chart.yaml", Mode: 0o644, Size: int64(len(body))}))
	_, err := tw.Write([]byte(body))
	require.NoError(t, err)
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())
	return buf.Bytes()
}

// releaseFiles is a host's release files, by address.
type releaseFiles map[string][]byte

func (f releaseFiles) ReadReleaseFile(_ context.Context, url string) ([]byte, error) {
	if data, ok := f[url]; ok {
		return data, nil
	}
	return nil, fmt.Errorf("no file at %s", url)
}

const (
	landedPackage = "url: https://github.com/acme/prod/releases/download/v1.0.0/prod-1.0.0.tgz\n" +
		"crd: https://github.com/acme/prod/releases/download/v1.0.0/prod-crd-1.0.0.tgz\n" +
		"version: 110.0.4\n"
	prodArchiveURL = "https://github.com/acme/prod/releases/download/v1.0.1/prod-1.0.1.tgz"
)

// landingRoute is prod's chart and CRD chart landing in charts' v2.15 dev branch,
// whose branches keep a chart's base in its package file and whose v2.15 floor is
// 110, by the pattern given; files reads the release's files when it is not nil.
// Its package is the chart's name, and its locations and charts' intake spell the
// package file out, the intake by <% chart %>.
func landingRoute(t *testing.T, pattern string, files ReleaseFiles) (Route, Target) {
	t.Helper()
	return landingRouteIn(t, pattern, "", files)
}

// landingRouteIn is landingRoute with the Holding's landing filing the chart in
// the package given, when it is not empty; then the Holding's locations and
// charts' intake name the package file by <% chartPackage %>.
func landingRouteIn(t *testing.T, pattern, pkg string, files ReleaseFiles) (Route, Target) {
	t.Helper()
	landing, intake, file := "{pattern: "+pattern+"}", "packages/<% chart %>/package.yaml", "packages/prod/package.yaml"
	if pkg != "" {
		landing, intake, file = "{pattern: "+pattern+", package: "+pkg+"}", "packages/<% chartPackage %>/package.yaml", "packages/<% chartPackage %>/package.yaml"
	}
	g := chaintest.Load(t,
		chaintest.Lines("v2.16", "v2.15"),
		chaintest.Doc("Project", "prod", "", "  repo: {name: acme/prod, managedBy: orbs}\n"),
		chaintest.Doc("Stream", "prod", "{project: prod}", "  lines: [{line: v2.15, series: \"1.x\"}]\n"),
		chaintest.Doc("Artifact", "charts", "{stream: prod}", "  kind: helmChart\n  parts: [{name: prod}, {name: prod-crd}]\n"),
		chaintest.Doc("Project", "charts", "", "  repo: {name: acme/charts}\n  branches:\n    layout: perLine\n    stages: [dev]\n    lines: [{line: v2.15, branch: {dev: dev-v2.15}}]\n    intake: {helmChart: {version: {file: \""+intake+"\", key: version}}}\n"),
		chaintest.Doc("Stream", "chart", "{project: charts}", "  scheme: chartVersion\n  lines: [{line: v2.15, floor: 110}]\n"),
		chaintest.Doc("Holding", "charts-holds-prod", "{project: charts, artifact: charts}",
			"  at:\n    - {file: '"+file+"', key: url, part: prod}\n    - {file: '"+file+"', key: crd, part: prod-crd}\n"+
				"  holds: {kind: release, form: \"<% url %>\", stage: dev, accept: all}\n  landing: "+landing+"\n"),
	)
	e, err := NewEngine(Builtin(), g)
	require.NoError(t, err)
	if files != nil {
		e.ReadReleaseFilesWith(files)
	}
	r := e.RoutesFrom(g.Project("prod"))[0]
	targets, err := r.TargetsFor("v2.15")
	require.NoError(t, err)
	require.Len(t, targets, 1)
	return r, targets[0]
}

func TestALandingsChartVersionIsAValueOfTheTarget(t *testing.T) {
	route, target := landingRoute(t, "followUpstream", releaseFiles{prodArchiveURL: chartArchive(t, ">= 2.15.0-0 < 2.16.0-0")})
	tree := files{"packages/prod/package.yaml": landedPackage}

	got, err := route.Values(bg, tree, target, "v1.0.1", "abc")

	require.NoError(t, err)
	assert.Equal(t, "prod", got["chart"], "its first part's name")
	assert.Equal(t, "prod", got["chartPackage"], "the chart's name, when the landing gives no package")
	assert.Equal(t, "110.0.5", got["chartBase"])
	assert.Equal(t, "110.0.5+up1.0.1", got["chartVersion"])
	assert.Equal(t, "110.0.4", got["heldChartBase"])
	assert.Equal(t, "1.0.0", got["heldUpstream"])
	assert.Equal(t, landedPackage, tree["packages/prod/package.yaml"], "nothing is written")
}

func TestALandingsPatternFormsItsMinorAndPatch(t *testing.T) {
	route, target := landingRoute(t, "upstreamPatch", releaseFiles{prodArchiveURL: chartArchive(t, ">= 2.15.0-0 < 2.16.0-0")})

	got, err := route.Values(bg, files{"packages/prod/package.yaml": landedPackage}, target, "v1.0.1", "abc")

	require.NoError(t, err)
	assert.Equal(t, "110.0.1", got["chartBase"])
}

func TestALandingWritesItsBaseAtTheIntakeWithItsHolding(t *testing.T) {
	route, target := landingRoute(t, "followUpstream", releaseFiles{prodArchiveURL: chartArchive(t, ">= 2.15.0-0 < 2.16.0-0")})
	tree := files{"packages/prod/package.yaml": landedPackage}
	var units []Unit

	_, err := route.Run(bg, tree, &recorder{order: &[]string{}}, target, "v1.0.1", "abc", "/work", func(_ context.Context, u Unit) error {
		units = append(units, u)
		return nil
	})

	require.NoError(t, err)
	assert.Equal(t, "url: https://github.com/acme/prod/releases/download/v1.0.1/prod-1.0.1.tgz\n"+
		"crd: https://github.com/acme/prod/releases/download/v1.0.1/prod-crd-1.0.1.tgz\n"+
		"version: 110.0.5\n", tree["packages/prod/package.yaml"])
	require.Len(t, units, 1)
	assert.Len(t, units[0].Changes, 3, "the write is both URLs and the base, in one unit")
}

func TestALandingFiledInAPackageReadsAndWritesItsPackageFile(t *testing.T) {
	route, target := landingRouteIn(t, "followUpstream", "suite/prod", releaseFiles{prodArchiveURL: chartArchive(t, ">= 2.15.0-0 < 2.16.0-0")})
	tree := files{"packages/suite/prod/package.yaml": landedPackage}

	got, err := route.Values(bg, tree, target, "v1.0.1", "abc")
	require.NoError(t, err)
	assert.Equal(t, "prod", got["chart"], "still the chart's name")
	assert.Equal(t, "suite/prod", got["chartPackage"])
	assert.Equal(t, "110.0.4", got["heldChartBase"], "read at the intake in the package")

	_, err = route.Run(bg, tree, &recorder{order: &[]string{}}, target, "v1.0.1", "abc", "/work", func(context.Context, Unit) error { return nil })
	require.NoError(t, err)
	assert.Equal(t, "url: https://github.com/acme/prod/releases/download/v1.0.1/prod-1.0.1.tgz\n"+
		"crd: https://github.com/acme/prod/releases/download/v1.0.1/prod-crd-1.0.1.tgz\n"+
		"version: 110.0.5\n", tree["packages/suite/prod/package.yaml"])
}

func TestALandingsFloorIsReadFromTheReleasesChart(t *testing.T) {
	t.Run("with nothing to read the release's files", func(t *testing.T) {
		route, target := landingRoute(t, "followUpstream", nil)

		_, err := route.Values(bg, files{"packages/prod/package.yaml": landedPackage}, target, "v1.0.1", "abc")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "floor")
	})
	t.Run("a range whose minimum charts has no floor for", func(t *testing.T) {
		route, target := landingRoute(t, "followUpstream", releaseFiles{prodArchiveURL: chartArchive(t, ">= 2.11.0-0")})

		_, err := route.Values(bg, files{"packages/prod/package.yaml": landedPackage}, target, "v1.0.1", "abc")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "v2.11")
	})
}

func TestALandingGivesTheNamesTheConfigAllows(t *testing.T) {
	route, target := landingRoute(t, "followUpstream", releaseFiles{prodArchiveURL: chartArchive(t, ">= 2.15.0-0 < 2.16.0-0")})
	land, err := route.landingOf(bg, files{"packages/prod/package.yaml": landedPackage}, target, route.holdingsOf(target), "v1.0.1", "abc")
	require.NoError(t, err)

	var names []string
	for name := range land.values {
		names = append(names, name)
	}
	assert.ElementsMatch(t, v1alpha3.LandingNames, names)
}
