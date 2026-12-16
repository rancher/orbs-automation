package chain_test

import (
	"testing"

	"github.com/rancher/orbs-automation/internal/apis/v1alpha3"
	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/chain/chaintest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func stream(name, proj, spec string) string {
	return chaintest.Doc("Stream", name, "{project: "+proj+"}", spec)
}

func TestAProjectKnowsItsStreams(t *testing.T) {
	g := chaintest.Load(t,
		project("a", "  repo: {name: acme/a}\n"),
		project("b", "  repo: {name: acme/b}\n"),
		stream("a-one", "a", "  universal: true\n"),
		stream("b-one", "b", "  universal: true\n"),
		stream("a-two", "a", "  universal: true\n  tagPattern: \"pkg/v*\"\n"),
	)

	streams := g.Project("a").Streams()
	require.Len(t, streams, 2)
	assert.Equal(t, "a-one", streams[0].Name())
	assert.Equal(t, "a-two", streams[1].Name())
	assert.Equal(t, "a", streams[0].Project().Name())
	assert.Equal(t, "semver", streams[0].Scheme())
	assert.Equal(t, "v*", streams[0].TagPattern())
	assert.Equal(t, "pkg/v*", streams[1].TagPattern())
	require.Len(t, g.Project("b").Streams(), 1)
}

func TestAStreamKnowsWhichTagsAreItsReleases(t *testing.T) {
	g := chaintest.Load(t,
		project("a", "  repo: {name: acme/a}\n"),
		stream("s", "a", "  universal: true\n  tagPattern: \"v*\"\n  tagExclude: [\"*-hotfix*\"]\n"),
	)
	s := g.Project("a").Streams()[0]

	assert.True(t, s.TagMatches("v1.2.3"))
	assert.True(t, s.TagMatches("v1.2.3-rc.1"))
	assert.False(t, s.TagMatches("v1.2.3-hotfix1"))
	assert.False(t, s.TagMatches("pkg/v1.2.3"))
}

func TestTheSeriesAStreamServesForALine(t *testing.T) {
	g := chaintest.Load(t,
		chaintest.Lines("v2.16", "v2.15", "v2.14"),
		project("a", "  repo: {name: acme/a}\n"),
		stream("s", "a", "  lines:\n    - {line: v2.16, series: \"0.10.x\"}\n    - {line: v2.15, series: \"0.9.x\"}\n"),
		stream("u", "a", "  universal: true\n"),
	)
	s, u := g.Project("a").Streams()[0], g.Project("a").Streams()[1]

	series, ok := s.Series("v2.15")
	assert.True(t, ok)
	assert.Equal(t, "0.9.x", series)
	series, ok = s.Series("2.16")
	assert.True(t, ok)
	assert.Equal(t, "0.10.x", series)
	_, ok = s.Series("v2.14")
	assert.False(t, ok)
	_, ok = u.Series("v2.16")
	assert.False(t, ok)

	assert.True(t, s.Serves("v2.16"))
	assert.True(t, s.Serves("V2.15"))
	assert.False(t, s.Serves("v2.14"))
	assert.True(t, u.Serves("v2.14"))
	assert.True(t, u.Serves("v9.99"))
}

func TestTheStagesOfAStream(t *testing.T) {
	g := chaintest.Load(t,
		chaintest.Lines("v2.16"),
		project("assets", "  repo: {name: acme/assets}\n"),
		project("charts", "  repo: {name: acme/charts}\n  branches:\n    layout: perLine\n    stages: [dev, stable]\n    lines: [{line: v2.16, branch: {dev: d, stable: s}}]\n"),
		stream("calver", "assets", "  scheme: calverLineStage\n  lines: [{line: v2.16}]\n"),
		stream("chart", "charts", "  scheme: chartVersion\n  lines: [{line: v2.16, floor: 111}]\n"),
		stream("semver", "assets", "  universal: true\n"),
		stream("written", "assets", "  universal: true\n  stages: [{name: nightly, prerelease: true}]\n"),
	)
	byName := func(project, name string) *chain.Stream {
		for _, s := range g.Project(project).Streams() {
			if s.Name() == name {
				return s
			}
		}
		t.Fatalf("no stream %s", name)
		return nil
	}

	assert.Equal(t, []v1alpha3.Stage{{Name: "dev", Prerelease: true}, {Name: "stable"}}, byName("assets", "calver").Stages())
	assert.Equal(t, []v1alpha3.Stage{{Name: "dev", Prerelease: true}, {Name: "stable"}}, byName("charts", "chart").Stages())
	assert.Empty(t, byName("assets", "semver").Stages())
	assert.Equal(t, []v1alpha3.Stage{{Name: "nightly", Prerelease: true}}, byName("assets", "written").Stages())
}

func TestTheLineOfATag(t *testing.T) {
	g := chaintest.Load(t,
		chaintest.Lines("v2.16", "v2.15"),
		project("a", "  repo: {name: acme/a}\n"),
		project("charts", "  repo: {name: acme/charts}\n"),
		project("assets", "  repo: {name: acme/assets}\n"),
		stream("shell", "a", "  tagPattern: \"v*\"\n  lines:\n    - {line: v2.16, series: \"0.10.x\"}\n    - {line: v2.15, series: \"0.9.x\"}\n"),
		stream("chart", "charts", "  scheme: chartVersion\n  tagPattern: \"*\"\n  lines: [{line: v2.16, floor: 111}]\n"),
		stream("calver", "assets", "  scheme: calverLineStage\n  lines: [{line: v2.16}]\n"),
	)
	shell := g.Project("a").Streams()[0]

	for tag, want := range map[string]string{"v0.10.3": "v2.16", "0.10.0": "v2.16", "v0.9.1-rc.1": "v2.15"} {
		line, ok := shell.LineOf(tag)
		assert.True(t, ok, tag)
		assert.Equal(t, want, line, tag)
	}
	for _, tag := range []string{"v1.0.0", "v0.11.0", "nonsense", ""} {
		_, ok := shell.LineOf(tag)
		assert.False(t, ok, tag)
	}
	line, ok := g.Project("charts").Streams()[0].LineOf("111.0.2+up1.2.3")
	assert.True(t, ok)
	assert.Equal(t, "v2.16", line)
	_, ok = g.Project("assets").Streams()[0].LineOf("v2.16-20261030T1111Z")
	assert.False(t, ok, "a calver tag carries its line, which the tag scheme reads")
}

func TestAProjectFindsTheStreamAndLineOfATag(t *testing.T) {
	g := chaintest.Load(t,
		chaintest.Lines("v2.16"),
		project("mono", "  repo: {name: acme/mono}\n"),
		stream("pkg-a", "mono", "  universal: true\n  tagPattern: \"pkg-a/v*\"\n"),
		stream("pkg-b", "mono", "  tagPattern: \"v*\"\n  lines: [{line: v2.16, series: \"3.x\"}]\n"),
	)
	mono := g.Project("mono")

	require.NotNil(t, mono.StreamOf("pkg-a/v1.2.3"))
	assert.Equal(t, "pkg-a", mono.StreamOf("pkg-a/v1.2.3").Name())
	assert.Equal(t, "pkg-b", mono.StreamOf("v3.1.0").Name())
	assert.Nil(t, mono.StreamOf("other/v1.0.0"))

	line, ok := mono.LineOf("v3.1.0")
	assert.True(t, ok)
	assert.Equal(t, "v2.16", line)
	_, ok = mono.LineOf("pkg-a/v1.2.3")
	assert.False(t, ok, "a universal stream has no line of its own")
	_, ok = mono.LineOf("other/v1.0.0")
	assert.False(t, ok)
}

func TestTheLinesAStreamLists(t *testing.T) {
	g := chaintest.Load(t,
		chaintest.Lines("v2.16", "v2.15"),
		project("a", "  repo: {name: acme/a}\n"),
		stream("s", "a", "  lines:\n    - {line: v2.16, series: \"0.10.x\"}\n    - {line: v2.15, series: \"0.9.x\"}\n"),
		stream("u", "a", "  universal: true\n"),
	)

	assert.Equal(t, []string{"v2.16", "v2.15"}, g.Project("a").Streams()[0].Lines())
	assert.Empty(t, g.Project("a").Streams()[1].Lines())
}

func TestAStreamSaysWhetherItIsUniversalAndRequiresAPrerelease(t *testing.T) {
	g := chaintest.Load(t,
		chaintest.Lines("v2.16"),
		project("a", "  repo: {name: acme/a}\n"),
		stream("u", "a", "  universal: true\n  requiresPrerelease: true\n"),
		stream("l", "a", "  lines: [{line: v2.16, series: \"1.x\"}]\n"),
	)
	u, l := g.Project("a").Streams()[0], g.Project("a").Streams()[1]

	assert.True(t, u.Universal())
	assert.True(t, u.RequiresPrerelease())
	assert.False(t, l.Universal())
	assert.False(t, l.RequiresPrerelease())
}

func TestTagPrefixIsThePatternUpToItsLastSlashWhenTheTagStartsWithIt(t *testing.T) {
	tests := []struct {
		name, pattern, tag, want string
	}{
		{"no slash", "v*", "v1.2.3", ""},
		{"a prefix", "helmtools/v*", "helmtools/v0.1.2", "helmtools/"},
		{"a deeper prefix", "a/b/v*", "a/b/v1.0.0", "a/b/"},
		{"a tag that does not start with it", "pkg/v*", "other/v1.0.0", ""},
		{"no pattern", "", "v1.0.0", ""},
		{"a pattern with a minor and no slash", "v3.8.*", "v3.8.0", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, chain.TagPrefix(tt.pattern, tt.tag))
		})
	}
}

func TestTheVersionOfARelease(t *testing.T) {
	g := chaintest.Load(t,
		chaintest.Lines("v2.16"),
		project("mono", "  repo: {name: acme/mono}\n"),
		project("bare", "  repo: {name: acme/bare}\n"),
		stream("pkg-a", "mono", "  universal: true\n  tagPattern: \"pkg-a/v*\"\n"),
		stream("pkg-b", "mono", "  tagPattern: \"v*\"\n  lines: [{line: v2.16, series: \"3.x\"}]\n"),
	)
	mono, bare := g.Project("mono"), g.Project("bare")

	assert.Equal(t, "1.2.3", mono.Streams()[0].Version("pkg-a/v1.2.3"), "without the prefix of the stream and the v")
	assert.Equal(t, "3.1.0", mono.Streams()[1].Version("v3.1.0"))
	assert.Equal(t, "1.2.3", mono.ReleaseVersion("pkg-a/v1.2.3"), "through the stream the tag is a release of")
	assert.Equal(t, "3.1.0", mono.ReleaseVersion("v3.1.0"))
	assert.Equal(t, "1.0.0", bare.ReleaseVersion("v1.0.0"), "a project with no stream loses only the v")
	assert.Equal(t, "other/v1.0.0", mono.ReleaseVersion("other/v1.0.0"), "a tag no stream matches keeps its prefix")
}

func TestAStreamKnowsAValueAHoldingReadIsOneOfItsReleases(t *testing.T) {
	g := chaintest.Load(t,
		chaintest.Lines("v2.16"),
		project("mono", "  repo: {name: acme/mono}\n"),
		stream("pkg-a", "mono", "  universal: true\n  tagPattern: \"pkg-a/v*\"\n"),
		stream("pkg-b", "mono", "  tagPattern: \"v*\"\n  lines: [{line: v2.16, series: \"3.x\"}]\n"),
	)
	a, b := g.Project("mono").Streams()[0], g.Project("mono").Streams()[1]

	assert.True(t, a.HasRelease("pkg-a/v1.2.3"), "a tag of the stream")
	assert.True(t, a.HasRelease("v1.2.3"), "a Go module requires it without the prefix")
	assert.False(t, a.HasRelease("other/v1.0.0"))
	assert.False(t, a.HasRelease("1.2.3"), "the v is part of the tag")
	assert.True(t, b.HasRelease("v3.1.0"))
	assert.False(t, b.HasRelease("3.1.0"), "a stream with no prefix has no bare form")
}

func TestAProjectKnowsItsOnlyStream(t *testing.T) {
	g := chaintest.Load(t,
		project("one", "  repo: {name: acme/one}\n"),
		project("bare", "  repo: {name: acme/bare}\n"),
		project("mono", "  repo: {name: acme/mono}\n"),
		stream("only", "one", "  universal: true\n"),
		stream("pkg-a", "mono", "  universal: true\n  tagPattern: \"pkg-a/v*\"\n"),
		stream("pkg-b", "mono", "  universal: true\n  tagPattern: \"pkg-b/v*\"\n"),
	)

	got, err := g.Project("one").OnlyStream()
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "only", got.Name())

	_, err = g.Project("bare").OnlyStream()
	require.ErrorIs(t, err, chain.ErrNoStream)
	assert.ErrorContains(t, err, "acme/bare has no stream")

	_, err = g.Project("mono").OnlyStream()
	require.ErrorIs(t, err, chain.ErrSeveralStreams)
	assert.ErrorContains(t, err, "acme/mono has 2 streams")
}

func TestAChartVersionIsOfTheLineOfItsFloor(t *testing.T) {
	g := chaintest.Load(t,
		chaintest.Lines("v2.16", "v2.15"),
		project("a", "  repo: {name: acme/a}\n"),
		project("charts", "  repo: {name: acme/charts}\n"),
		stream("shell", "a", "  lines:\n    - {line: v2.16, series: \"0.10.x\"}\n"),
		stream("chart", "charts", "  scheme: chartVersion\n  tagPattern: \"*\"\n  lines: [{line: v2.16, floor: 111}, {line: v2.15, floor: 110}]\n"),
	)
	chart := g.Project("charts").Streams()[0]

	floor, ok := chart.Floor("v2.16")
	assert.True(t, ok)
	assert.Equal(t, 111, floor)
	floor, ok = chart.Floor("2.15")
	assert.True(t, ok, "a line written without its v")
	assert.Equal(t, 110, floor)
	_, ok = chart.Floor("v2.14")
	assert.False(t, ok, "a line the stream does not list")
	_, ok = g.Project("a").Streams()[0].Floor("v2.16")
	assert.False(t, ok, "a semver stream has no floors")

	for version, want := range map[string]string{"111.0.2+up1.2.3": "v2.16", "110.4.0+up1.0.0-rc.1": "v2.15"} {
		line, ok := chart.LineOf(version)
		assert.True(t, ok, version)
		assert.Equal(t, want, line, version)
	}
	for _, version := range []string{"109.0.0+up1.0.0", "112.0.0+up1.0.0", "nonsense", ""} {
		_, ok := chart.LineOf(version)
		assert.False(t, ok, version)
	}
}

func TestAChartsReleaseTargetsGiveTheFloorOfEachLine(t *testing.T) {
	g := chaintest.Load(t,
		chaintest.Lines("v2.16", "v2.15"),
		project("charts", "  repo: {name: acme/charts}\n  branches:\n    layout: perLine\n    lines: [{line: v2.16, branch: dev-v2.16}, {line: v2.15, branch: dev-v2.15}]\n"),
		stream("chart", "charts", "  scheme: chartVersion\n  lines: [{line: v2.16, floor: 111}, {line: v2.15, floor: 110}]\n"),
	)

	floors := map[string]int{}
	for _, t := range g.Project("charts").ReleaseTargets() {
		floors[t.Line] = t.Floor
	}
	assert.Equal(t, map[string]int{"v2.16": 111, "v2.15": 110}, floors)
}
