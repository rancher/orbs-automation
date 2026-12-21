package bump

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rancher/orbs-automation/internal/appconfig"
	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/platform/config"
)

const (
	broPackage = "url: https://github.com/rancher/backup-restore-operator/releases/download/v11.0.6/rancher-backup-11.0.6.tgz\n" +
		"version: 110.0.5\n" +
		"additionalCharts:\n" +
		"  - workingDir: charts-crd\n" +
		"    upstreamOptions:\n" +
		"      url: https://github.com/rancher/backup-restore-operator/releases/download/v11.0.6/rancher-backup-crd-11.0.6.tgz\n"
	broPatch   = "+appVersion: v11.0.6\n"
	broRelease = "rancher-backup:\n  - 110.0.5+up11.0.6\nrancher-backup-crd:\n  - 110.0.5+up11.0.6\n"
)

// broChart is the address of the chart archive of BRO's v11.0.7-rc.1, whose range
// starts at v2.15.
const broChart = "https://github.com/rancher/backup-restore-operator/releases/download/v11.0.7-rc.1/rancher-backup-11.0.7-rc.1.tgz"

// broIntoCharts is the route of the real config from BRO into charts, and its
// target on the v2.15 dev branch.
func broIntoCharts(t *testing.T) (Route, Target) {
	t.Helper()
	cfg, rep := appconfig.Load(os.DirFS("../../config"), config.Context{Now: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)})
	require.NoError(t, rep.Err())
	g := chain.Build(cfg)
	e, err := NewEngine(Builtin(), g)
	require.NoError(t, err)
	e.ReadReleaseFilesWith(releaseFiles{broChart: chartArchive(t, ">= 2.15.0-0 < 2.16.0-0")})
	for _, r := range e.RoutesFrom(g.Project("backup-restore-operator")) {
		if r.Consumer.Name() != "rancher-charts" {
			continue
		}
		targets, err := r.TargetsFor("v2.15")
		require.NoError(t, err)
		require.NotEmpty(t, targets)
		return r, targets[0]
	}
	t.Fatal("no route from backup-restore-operator into rancher-charts")
	return Route{}, Target{}
}

// The team's push-to-charts makes these commits, in this order: the previous RC
// removed, the package file, the chart's patches, its assets, and release.yaml.
func TestTheChartsBumpOfTheConfigCommitsAsTheTeamsScriptDoes(t *testing.T) {
	route, target := broIntoCharts(t)
	tree := files{
		"packages/rancher-backup/package.yaml":                             broPackage,
		"packages/rancher-backup/generated-changes/patch/Chart.yaml.patch": broPatch,
		"release.yaml": broRelease,
	}
	var order []string
	var commits []Unit

	_, err := route.Run(bg, tree, &recorder{order: &order}, target, "v11.0.7-rc.1", "abc", "/work", func(_ context.Context, u Unit) error {
		if !u.JoinNext {
			commits = append(commits, u)
		}
		return nil
	})

	require.NoError(t, err)
	var titles []string
	for _, u := range commits {
		titles = append(titles, u.Title)
	}
	assert.Equal(t, []string{
		"chore(charts): Remove previous RC rancher-backup 110.0.5+up11.0.6",
		"chore(charts): Update rancher-backup package.yaml for v11.0.7-rc.1",
		"chore(charts): Refresh rancher-backup chart patches",
		"chore(charts): Generate rancher-backup chart assets",
		"chore(charts): Update release.yaml for rancher-backup 110.0.6+up11.0.7-rc.1",
	}, titles)
	require.Len(t, commits, 5)
	require.NotEmpty(t, commits[1].Changes)
	for _, c := range commits[1].Changes {
		assert.Equal(t, "packages/rancher-backup/package.yaml", c.Path, "the action writes the package file only")
	}
	assert.Equal(t, "rancher-backup:\n  - 110.0.6+up11.0.7-rc.1\n  - 110.0.5+up11.0.6\nrancher-backup-crd:\n  - 110.0.6+up11.0.7-rc.1\n  - 110.0.5+up11.0.6\n", tree["release.yaml"], "the chart and its CRD chart listed")
	assert.Equal(t, "+appVersion: v11.0.7-rc.1\n", tree["packages/rancher-backup/generated-changes/patch/Chart.yaml.patch"])
}

// A webhook release into charts v1 plans with the names of its own landing: its
// chart, and the base by webhook's pattern, <floor>.0.<upstream patch>.
func TestWebhookIntoChartsV1HasTheNamesOfItsOwnLanding(t *testing.T) {
	cfg, rep := appconfig.Load(os.DirFS("../../config"), config.Context{Now: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)})
	require.NoError(t, rep.Err())
	g := chain.Build(cfg)
	e, err := NewEngine(Builtin(), g)
	require.NoError(t, err)
	e.ReadReleaseFilesWith(releaseFiles{
		"https://github.com/rancher/webhook/releases/download/v0.11.4/rancher-webhook-0.11.4.tgz": chartArchive(t, ">= 2.15.0-0 < 2.16.0-0"),
	})
	var route Route
	for _, r := range e.RoutesFrom(g.Project("webhook")) {
		if r.Consumer.Name() == "rancher-charts" {
			route = r
		}
	}
	require.NotNil(t, route.Consumer, "a route from webhook into rancher-charts")
	targets, err := route.TargetsFor("v2.15")
	require.NoError(t, err)
	require.NotEmpty(t, targets)
	tree := files{"packages/rancher-webhook/package.yaml": "url: https://github.com/rancher/webhook/releases/download/v0.11.3/rancher-webhook-0.11.3.tgz\nversion: 110.0.3\n"}

	got, err := route.Values(bg, tree, targets[0], "v0.11.4", "abc")

	require.NoError(t, err)
	assert.Equal(t, "rancher-webhook", got["chart"])
	assert.Equal(t, "110.0.4", got["chartBase"])
	assert.Equal(t, "110.0.4+up0.11.4", got["chartVersion"])
}

// A webhook release into charts v1 makes the Frameworks team's commits: the package
// file, the chart's assets, and release.yaml.
func TestWebhookIntoChartsV1CommitsTheFrameworksUpdate(t *testing.T) {
	cfg, rep := appconfig.Load(os.DirFS("../../config"), config.Context{Now: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)})
	require.NoError(t, rep.Err())
	g := chain.Build(cfg)
	e, err := NewEngine(Builtin(), g)
	require.NoError(t, err)
	e.ReadReleaseFilesWith(releaseFiles{
		"https://github.com/rancher/webhook/releases/download/v0.11.4/rancher-webhook-0.11.4.tgz": chartArchive(t, ">= 2.15.0-0 < 2.16.0-0"),
	})
	var route Route
	for _, r := range e.RoutesFrom(g.Project("webhook")) {
		if r.Consumer.Name() == "rancher-charts" {
			route = r
		}
	}
	targets, err := route.TargetsFor("v2.15")
	require.NoError(t, err)
	tree := files{
		"packages/rancher-webhook/package.yaml": "url: https://github.com/rancher/webhook/releases/download/v0.11.3/rancher-webhook-0.11.3.tgz\nversion: 110.0.3\n",
		"release.yaml":                          "rancher-webhook:\n  - 110.0.3+up0.11.3\n",
	}
	var order []string
	var titles []string

	_, err = route.Run(bg, tree, &recorder{order: &order}, targets[0], "v0.11.4", "abc", "/work", func(_ context.Context, u Unit) error {
		if !u.JoinNext {
			titles = append(titles, u.Title)
		}
		return nil
	})

	require.NoError(t, err)
	assert.Equal(t, []string{
		"chore(charts): Update rancher-webhook package.yaml for v0.11.4",
		"chore(charts): Generate rancher-webhook chart assets",
		"chore(charts): Update release.yaml for rancher-webhook 110.0.4+up0.11.4",
	}, titles)
	assert.Equal(t, []string{"run make charts PACKAGE=rancher-webhook"}, order)
	assert.Equal(t, "url: https://github.com/rancher/webhook/releases/download/v0.11.4/rancher-webhook-0.11.4.tgz\nversion: 110.0.4\n", tree["packages/rancher-webhook/package.yaml"])
	assert.Equal(t, "rancher-webhook:\n  - 110.0.4+up0.11.4\n  - 110.0.3+up0.11.3\n", tree["release.yaml"])
}

const (
	promfedPackageDir = "packages/rancher-monitoring/prometheus-federator/"
	promfedPackage    = "url: https://github.com/rancher/prometheus-federator/releases/download/v7.0.5-rc.1/prometheus-federator-7.0.5-rc.1.tgz\n" +
		"version: 110.0.5\n"
	promfedPatch   = "+appVersion: v7.0.5-rc.1\n"
	promfedRelease = "prometheus-federator:\n  - 110.0.5+up7.0.5-rc.1\n"
	promfedChart   = "https://github.com/rancher/prometheus-federator/releases/download/v7.0.5-rc.2/prometheus-federator-7.0.5-rc.2.tgz"
)

// promfedIntoCharts is the route of the real config from PromFed into charts, and
// its target on the v2.15 dev branch.
func promfedIntoCharts(t *testing.T) (Route, Target) {
	t.Helper()
	cfg, rep := appconfig.Load(os.DirFS("../../config"), config.Context{Now: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)})
	require.NoError(t, rep.Err())
	g := chain.Build(cfg)
	e, err := NewEngine(Builtin(), g)
	require.NoError(t, err)
	e.ReadReleaseFilesWith(releaseFiles{promfedChart: chartArchive(t, ">= 2.15.0-0 < 2.16.0-0")})
	for _, r := range e.RoutesFrom(g.Project("prometheus-federator")) {
		if r.Consumer.Name() != "rancher-charts" {
			continue
		}
		targets, err := r.TargetsFor("v2.15")
		require.NoError(t, err)
		require.NotEmpty(t, targets)
		return r, targets[0]
	}
	t.Fatal("no route from prometheus-federator into rancher-charts")
	return Route{}, Target{}
}

// A PromFed release into charts v1 names the package charts keeps its chart in,
// which is not the chart's name.
func TestPromFedIntoChartsV1HasTheNamesOfItsOwnLanding(t *testing.T) {
	route, target := promfedIntoCharts(t)
	tree := files{promfedPackageDir + "package.yaml": promfedPackage}

	got, err := route.Values(bg, tree, target, "v7.0.5-rc.2", "abc")

	require.NoError(t, err)
	assert.Equal(t, "dev-v2.15", target.Branch)
	assert.Equal(t, "prometheus-federator", got["chart"])
	assert.Equal(t, "rancher-monitoring/prometheus-federator", got["chartPackage"])
	assert.Equal(t, "110.0.5", got["chartBase"], "an RC to the next RC of one version keeps its base")
	assert.Equal(t, "110.0.5+up7.0.5-rc.2", got["chartVersion"])
}

// PromFed's push-to-charts makes these commits, in this order: the previous RC
// removed, the package file, the chart's patches, its assets, and release.yaml,
// each in the package charts keeps the chart in, and for the chart alone.
func TestPromFedIntoChartsV1CommitsAsTheTeamsScriptDoes(t *testing.T) {
	route, target := promfedIntoCharts(t)
	tree := files{
		promfedPackageDir + "package.yaml":                             promfedPackage,
		promfedPackageDir + "generated-changes/patch/Chart.yaml.patch": promfedPatch,
		"release.yaml": promfedRelease,
	}
	var order []string
	var commits []Unit

	_, err := route.Run(bg, tree, &recorder{order: &order}, target, "v7.0.5-rc.2", "abc", "/work", func(_ context.Context, u Unit) error {
		if !u.JoinNext {
			commits = append(commits, u)
		}
		return nil
	})

	require.NoError(t, err)
	var titles []string
	for _, u := range commits {
		titles = append(titles, u.Title)
	}
	assert.Equal(t, []string{
		"chore(charts): Remove previous RC prometheus-federator 110.0.5+up7.0.5-rc.1",
		"chore(charts): Update prometheus-federator package.yaml for v7.0.5-rc.2",
		"chore(charts): Refresh prometheus-federator chart patches",
		"chore(charts): Generate prometheus-federator chart assets",
		"chore(charts): Update release.yaml for prometheus-federator 110.0.5+up7.0.5-rc.2",
	}, titles)
	assert.Equal(t, []string{
		"run make remove CHART=prometheus-federator VERSION=110.0.5+up7.0.5-rc.1",
		"run make prepare PACKAGE=rancher-monitoring/prometheus-federator USE_CACHE=true",
		"run make patch PACKAGE=rancher-monitoring/prometheus-federator USE_CACHE=true",
		"run make clean",
		"run make charts PACKAGE=rancher-monitoring/prometheus-federator USE_CACHE=true",
	}, order)
	assert.Equal(t, "url: https://github.com/rancher/prometheus-federator/releases/download/v7.0.5-rc.2/prometheus-federator-7.0.5-rc.2.tgz\nversion: 110.0.5\n", tree[promfedPackageDir+"package.yaml"])
	assert.Equal(t, "+appVersion: v7.0.5-rc.2\n", tree[promfedPackageDir+"generated-changes/patch/Chart.yaml.patch"])
	assert.Equal(t, "prometheus-federator:\n  - 110.0.5+up7.0.5-rc.2\n", tree["release.yaml"], "the previous RC out and the new one in, and no CRD chart listed")
}
