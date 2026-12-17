package v1alpha3

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rancher/orbs-automation/internal/apis/lines"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fixtureDir is the design fixture: the seven projects and two other examples,
// written in this shape (docs/design/fixture).
const fixtureDir = "../../../docs/design/fixture"

func decodeAll(t *testing.T, src string) []Object {
	t.Helper()
	objs, err := Decode(strings.NewReader(src), "test.yaml")
	require.NoError(t, err)
	return objs
}

func decodeOne[T Object](t *testing.T, src string) T {
	t.Helper()
	objs := decodeAll(t, src)
	require.Len(t, objs, 1)
	require.IsType(t, *new(T), objs[0])
	return objs[0].(T)
}

func TestDecodeFixture(t *testing.T) {
	var files []string
	err := filepath.WalkDir(fixtureDir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && filepath.Ext(path) == ".yaml" {
			files = append(files, path)
		}
		return err
	})
	require.NoError(t, err)
	require.NotEmpty(t, files)

	kinds := map[string]int{}
	total := 0
	for _, f := range files {
		raw, err := os.ReadFile(f)
		require.NoError(t, err)
		objs, err := Decode(strings.NewReader(string(raw)), f)
		require.NoError(t, err, f)
		total += len(objs)
		for _, o := range objs {
			kinds[o.GetKind()]++
		}
	}

	assert.Equal(t, 85, total)
	assert.Equal(t, map[string]int{
		KindProject: 19, KindStream: 18, KindArtifact: 20, KindHolding: 21, KindEdit: 4, KindRancherLines: 1, KindStep: 1, KindTeams: 1,
	}, kinds)
}

func TestDecodeEnvelope(t *testing.T) {
	p := decodeOne[*Project](t, `
apiVersion: graph.gero/v1alpha3
kind: Project
name: shell
spec:
  repo: {name: rancher/shell, managedBy: orbs}
`)

	assert.Equal(t, GraphAPIVersion, p.GetAPIVersion())
	assert.Equal(t, KindProject, p.GetKind())
	assert.Equal(t, "shell", p.GetName())
	assert.Empty(t, p.GetRefs())
}

func TestDecodeManagedByIsOneIdOrAList(t *testing.T) {
	for name, tt := range map[string]struct {
		written string
		want    ManagedBy
	}{
		"one id":        {"orbs", ManagedBy{"orbs"}},
		"a list":        {"[infracloud, rst]", ManagedBy{"infracloud", "rst"}},
		"a list of one": {"[orbs]", ManagedBy{"orbs"}},
	} {
		t.Run(name, func(t *testing.T) {
			p := decodeOne[*Project](t, "apiVersion: graph.gero/v1alpha3\nkind: Project\nname: p\nspec:\n  repo: {name: a/b, managedBy: "+tt.written+"}\n")

			assert.Equal(t, tt.want, p.Spec.Repo.ManagedBy)
		})
	}
}

func TestDecodeTeams(t *testing.T) {
	ts := decodeOne[*Teams](t, `
apiVersion: graph.gero/v1alpha3
kind: Teams
name: rancher
spec:
  teams:
    - {id: orbs, github: orbs}
    - {id: scc, github: "@SUSE/scc-team"}
`)

	assert.Equal(t, KindTeams, ts.GetKind())
	assert.Equal(t, []Team{{ID: "orbs", GitHub: "orbs"}, {ID: "scc", GitHub: "@SUSE/scc-team"}}, ts.Spec.Teams)
}

func TestDecodeProject(t *testing.T) {
	p := decodeOne[*Project](t, `
apiVersion: graph.gero/v1alpha3
kind: Project
name: rancher-charts
spec:
  repo: {name: rancher/charts, managedBy: release-team, defaultBranch: dev-v2.16}
  finalDestination: true
  pullRequests:
    title: "[<% branch %>] <% package %> <% chartVersion %> <% action %>"
    branchPrefix: "bot/<% consumer %>-"
    labels: [status/auto-created]
    botLabels: [origin/bot]
    pushTo: fork
  branches:
    layout: perLine
    stages: [dev, stable]
    lines:
      - {line: v2.17}
      - {line: v2.16, branch: ""}
      - {line: v2.15, branch: release/v2.15}
      - {line: v2.14, branch: {dev: dev-v2.14, stable: release-v2.14}}
`)

	assert.Equal(t, Repo{Name: "rancher/charts", ManagedBy: ManagedBy{"release-team"}, DefaultBranch: "dev-v2.16"}, p.Spec.Repo)
	assert.True(t, p.Spec.FinalDestination)
	assert.Equal(t, PullRequests{
		Title: "[<% branch %>] <% package %> <% chartVersion %> <% action %>", BranchPrefix: "bot/<% consumer %>-",
		Labels: []string{"status/auto-created"}, BotLabels: []string{"origin/bot"}, PushTo: "fork",
	}, p.Spec.PullRequests)
	require.Len(t, p.Spec.Branches, 1, "a mapping is one block")
	assert.Equal(t, "perLine", p.Spec.Branches[0].Layout)
	assert.Equal(t, []string{"dev", "stable"}, p.Spec.Branches[0].Stages)

	branchLines := p.Spec.Branches[0].Lines
	require.Len(t, branchLines, 4)
	assert.Nil(t, branchLines[0].Branch, "omitted: the default branch")
	require.NotNil(t, branchLines[1].Branch, "an empty string is written, so it is not omitted")
	assert.Equal(t, Branch{}, *branchLines[1].Branch, "no branch yet")
	assert.Equal(t, &Branch{Name: "release/v2.15"}, branchLines[2].Branch)
	assert.Equal(t, &Branch{Stages: map[string]string{"dev": "dev-v2.14", "stable": "release-v2.14"}}, branchLines[3].Branch)
}

func TestDecodeExternalRepo(t *testing.T) {
	p := decodeOne[*Project](t, `
apiVersion: graph.gero/v1alpha3
kind: Project
name: example-sdk
spec:
  repo: {name: third-party/example-sdk, external: true}
`)

	assert.Equal(t, Repo{Name: "third-party/example-sdk", External: true, DefaultBranch: "main"}, p.Spec.Repo)
}

func TestDecodeRepoIsNotExternalByDefault(t *testing.T) {
	p := decodeOne[*Project](t, `
apiVersion: graph.gero/v1alpha3
kind: Project
name: shell
spec:
  repo: {name: rancher/shell, managedBy: orbs}
`)

	assert.False(t, p.Spec.Repo.External)
}

func TestDecodeStream(t *testing.T) {
	s := decodeOne[*Stream](t, `
apiVersion: graph.gero/v1alpha3
kind: Stream
name: shell
refs: {project: shell}
spec:
  scheme: semver
  tagPattern: "v*"
  tagExclude: ["*-hotfix*"]
  stages:
    - {name: dev, prerelease: true}
    - {name: stable}
  lines:
    - {line: v2.16, series: "0.9.x"}
    - {line: v2.15, series: "0.8.x"}
  universal: false
  requiresPrerelease: true
  allowRetag: true
`)

	assert.Equal(t, Refs{"project": {"shell"}}, s.GetRefs())
	assert.Equal(t, StreamSpec{
		Scheme: "semver", TagPattern: "v*", TagExclude: []string{"*-hotfix*"},
		Stages:             []Stage{{Name: "dev", Prerelease: true}, {Name: "stable"}},
		Lines:              []StreamLine{{Line: "v2.16", Series: "0.9.x"}, {Line: "v2.15", Series: "0.8.x"}},
		RequiresPrerelease: true, AllowRetag: true,
	}, s.Spec)
}

func TestDecodeArtifact(t *testing.T) {
	a := decodeOne[*Artifact](t, `
apiVersion: graph.gero/v1alpha3
kind: Artifact
name: rancher-server-image
refs: {stream: rancher}
spec:
  kind: image
  name: rancher/rancher-server
  lines: {since: v2.16}
  registries: [dockerhub, prime-staging]
`)

	assert.Equal(t, ArtifactSpec{
		Kind: "image", Name: "rancher/rancher-server", Lines: lines.Range{Since: "v2.16"},
		Registries: []string{"dockerhub", "prime-staging"},
	}, a.Spec)
}

func TestDecodeHolding(t *testing.T) {
	h := decodeOne[*Holding](t, `
apiVersion: graph.gero/v1alpha3
kind: Holding
name: assets-pins-charts
refs: {project: rancher-assets, from: rancher-charts}
spec:
  at:
    file: lock.yaml
    format: yaml
    key: '.chart-versions."<% line|trimprefix:v %>".upstream-refs.<% stage|replace:stable=prod %>.charts.commit'
  holds: {kind: commit, stages: [dev, stable], lines: {until: v2.15}, accept: all}
`)

	assert.Equal(t, Refs{"project": {"rancher-assets"}, "from": {"rancher-charts"}}, h.GetRefs())
	assert.Equal(t, Locations{{
		File: "lock.yaml", Format: "yaml",
		Key: `.chart-versions."<% line|trimprefix:v %>".upstream-refs.<% stage|replace:stable=prod %>.charts.commit`,
	}}, h.Spec.At)
	assert.Equal(t, Holds{
		Kind: "commit", Stages: []string{"dev", "stable"}, Lines: lines.Range{Until: "v2.15"}, Accept: "all",
	}, h.Spec.Holds)
}

func TestDecodeHoldingWithLocations(t *testing.T) {
	h := decodeOne[*Holding](t, `
apiVersion: graph.gero/v1alpha3
kind: Holding
name: rancher-holds-lasso
refs: {project: rancher, artifact: lasso-v0-2-module}
spec:
  at:
    - {file: go.mod, key: github.com/rancher/lasso, format: gomod}
    - {file: pkg/plan/go.mod, key: github.com/rancher/lasso, format: gomod, lines: {since: v2.15}}
  holds: {kind: release, form: "<% bareTag %>", accept: all}
`)

	assert.Equal(t, Locations{
		{File: "go.mod", Key: "github.com/rancher/lasso", Format: "gomod"},
		{File: "pkg/plan/go.mod", Key: "github.com/rancher/lasso", Format: "gomod", Lines: lines.Range{Since: "v2.15"}},
	}, h.Spec.At)
}

func TestDecodeEdit(t *testing.T) {
	e := decodeOne[*Edit](t, `
apiVersion: mechanics.gero/v1alpha3
kind: Edit
name: rancher-build-yaml-steps
refs: {holding: [rancher-holds-shell, rancher-holds-assets]}
spec:
  preEdit:
    - {run: scripts/prepare}
  postEdit:
    - {run: scripts/generate-buildconfig, since: v2.16}
    - {run: [go, generate, ./pkg/...], until: v2.15, from: consumer}
  action: {name: chartsReleaseEntry, with: {package: rancher-backup}}
`)

	assert.Equal(t, Refs{"holding": {"rancher-holds-shell", "rancher-holds-assets"}}, e.GetRefs())
	assert.Equal(t, EditSpec{
		PreEdit: []Step{{Run: Command{"scripts/prepare"}}},
		PostEdit: []Step{
			{Run: Command{"scripts/generate-buildconfig"}, Since: "v2.16"},
			{Run: Command{"go", "generate", "./pkg/..."}, Until: "v2.15", From: "consumer"},
		},
		Action: &StrategyRef{Name: "chartsReleaseEntry", With: map[string]Value{"package": {"rancher-backup"}}},
	}, e.Spec)
}

func TestAStrategyValueIsAStringOrAListOfThem(t *testing.T) {
	e := decodeOne[*Edit](t, `
apiVersion: mechanics.gero/v1alpha3
kind: Edit
name: e
refs: {holding: [h]}
spec:
  action: {name: s, with: {package: rancher-backup, charts: [rancher-backup, rancher-backup-crd]}}
`)

	assert.Equal(t, map[string]Value{
		"package": {"rancher-backup"},
		"charts":  {"rancher-backup", "rancher-backup-crd"},
	}, e.Spec.Action.With)
}

func TestAStrategyValueIsNoMappingAndNoListOfThem(t *testing.T) {
	for name, with := range map[string]string{
		"a mapping":             "{charts: {a: b}}",
		"a list with a mapping": "{charts: [a, {b: c}]}",
	} {
		t.Run(name, func(t *testing.T) {
			_, rep := decodeReport(t, "apiVersion: mechanics.gero/v1alpha3\nkind: Edit\nname: e\nrefs: {holding: [h]}\nspec:\n  action: {name: s, with: "+with+"}\n")

			require.Error(t, rep.Err())
			assert.Contains(t, rep.Err().Error(), "string or a list of strings")
		})
	}
}

func TestDecodeRancherLines(t *testing.T) {
	l := decodeOne[*RancherLines](t, `
apiVersion: graph.gero/v1alpha3
kind: RancherLines
name: rancher
spec:
  lines:
    - id: v2.17
      kubernetes: {min: "1.36", max: "1.38"}
    - id: v2.15
      phase: eom
      dates: {ga: 2026-08-27, eom: 2027-02-27, eol: 2028-02-27}
      kubernetes: {min: "1.34", max: "1.36"}
`)

	require.Len(t, l.Spec.Lines, 2)
	assert.Equal(t, lines.Line{ID: "v2.17", Kubernetes: lines.KubernetesRange{Min: "1.36", Max: "1.38"}}, l.Spec.Lines[0])
	got := l.Spec.Lines[1]
	assert.Equal(t, "v2.15", got.ID)
	assert.Equal(t, "eom", got.Phase)
	assert.Equal(t, time.Date(2026, 8, 27, 0, 0, 0, 0, time.UTC), got.Dates.GA)
	assert.Equal(t, time.Date(2027, 2, 27, 0, 0, 0, 0, time.UTC), got.Dates.EOM)
	assert.Equal(t, time.Date(2028, 2, 27, 0, 0, 0, 0, time.UTC), got.Dates.EOL)
	assert.Equal(t, lines.KubernetesRange{Min: "1.34", Max: "1.36"}, got.Kubernetes)
}

func TestDecodeSeveralDocuments(t *testing.T) {
	objs := decodeAll(t, `
apiVersion: graph.gero/v1alpha3
kind: Project
name: a
spec: {repo: {name: acme/a}}
---
apiVersion: graph.gero/v1alpha3
kind: Stream
name: a
refs: {project: a}
spec: {universal: true}
---
apiVersion: graph.gero/v1alpha3
kind: Artifact
name: a-image
refs: {stream: a}
spec: {kind: image, name: acme/a}
`)

	require.Len(t, objs, 3)
	assert.Equal(t, []string{KindProject, KindStream, KindArtifact}, []string{objs[0].GetKind(), objs[1].GetKind(), objs[2].GetKind()})
	assert.Equal(t, []string{"a", "a", "a-image"}, []string{objs[0].GetName(), objs[1].GetName(), objs[2].GetName()})
}

func TestDecodeEmptyInput(t *testing.T) {
	objs, err := Decode(strings.NewReader(""), "empty.yaml")

	require.NoError(t, err)
	assert.Empty(t, objs)
}

func TestDecodeErrors(t *testing.T) {
	tests := []struct {
		name, src string
		want      []string
	}{
		{"an apiVersion of the old shape", "apiVersion: gero/v1alpha1\nkind: Project\nname: a\n", []string{"apiVersion", "gero/v1alpha1", "graph.gero/v1alpha3"}},
		{"no apiVersion", "kind: Project\nname: a\n", []string{"apiVersion"}},
		{"an Edit's subject, which is its landing's chart", "apiVersion: mechanics.gero/v1alpha3\nkind: Edit\nname: a\nrefs: {holding: h}\nspec:\n  subject: x\n  postEdit:\n    - {run: x}\n", []string{"subject"}},
		{"a load step, which the read side does", "apiVersion: mechanics.gero/v1alpha3\nkind: Edit\nname: a\nrefs: {holding: h}\nspec:\n  preEdit:\n    - {load: {holding: h, as: x}}\n", []string{"load"}},
		{"a compute step, which the read side does", "apiVersion: mechanics.gero/v1alpha3\nkind: Edit\nname: a\nrefs: {holding: h}\nspec:\n  preEdit:\n    - {compute: {holding: h, rule: followUpstream, as: x}}\n", []string{"compute"}},
		{"an unknown kind", "apiVersion: graph.gero/v1alpha3\nkind: Widget\nname: a\n", []string{"kind", "Widget"}},
		{"no kind", "apiVersion: graph.gero/v1alpha3\nname: a\n", []string{"kind"}},
		{"no name", "apiVersion: graph.gero/v1alpha3\nkind: Project\n", []string{"name is required"}},
		{"an unknown top level field", "apiVersion: graph.gero/v1alpha3\nkind: Project\nname: a\nmetadata: {}\n", []string{"metadata"}},
		{"the owned field, which is worked out from managedBy", "apiVersion: graph.gero/v1alpha3\nkind: Project\nname: a\nspec:\n  repo: {name: a/b, owned: true}\n", []string{"owned"}},
		{"an unknown spec field", "apiVersion: graph.gero/v1alpha3\nkind: Stream\nname: a\nspec:\n  bogus: 1\n", []string{"bogus"}},
		{"an unknown field in a location", "apiVersion: graph.gero/v1alpha3\nkind: Holding\nname: a\nspec:\n  at: {file: f, key: k, bogus: 1}\n", []string{"bogus"}},
		{"an unknown field in a location of a list", "apiVersion: graph.gero/v1alpha3\nkind: Holding\nname: a\nspec:\n  at:\n    - {file: f, key: k}\n    - {file: g, key: k, bogus: 1}\n", []string{"bogus"}},
		{"the write's title on the Edit, which is the action's", "apiVersion: mechanics.gero/v1alpha3\nkind: Edit\nname: a\nrefs: {holding: h}\nspec:\n  commitTitle: t\n  postEdit:\n    - {run: x}\n", []string{"commitTitle"}},
		{"at that is a word", "apiVersion: graph.gero/v1alpha3\nkind: Holding\nname: a\nspec:\n  at: go.mod\n", []string{"at"}},
		{"a ref that is not a name or a list", "apiVersion: graph.gero/v1alpha3\nkind: Stream\nname: a\nrefs:\n  project: {x: y}\n", []string{"project", "name"}},
		{"a branch that is a list", "apiVersion: graph.gero/v1alpha3\nkind: Project\nname: a\nspec:\n  branches:\n    lines:\n      - {line: v2.16, branch: [a, b]}\n", []string{"branch"}},
	}
	require.NotEmpty(t, tests)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Decode(strings.NewReader(tt.src), "shell.yaml")

			require.Error(t, err)
			assert.Contains(t, err.Error(), "shell.yaml: document 1")
			for _, w := range tt.want {
				assert.Contains(t, err.Error(), w)
			}
		})
	}
}

func TestDecodeReportsEveryBadDocument(t *testing.T) {
	objs, err := Decode(strings.NewReader(`
apiVersion: graph.gero/v1alpha3
kind: Widget
name: first
---
apiVersion: graph.gero/v1alpha3
kind: Project
name: good
spec: {repo: {name: acme/good}}
---
apiVersion: graph.gero/v1alpha3
kind: Project
`), "mixed.yaml")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "mixed.yaml: document 1")
	assert.Contains(t, err.Error(), "mixed.yaml: document 3")
	require.Len(t, objs, 1, "the good document is still returned")
	assert.Equal(t, "good", objs[0].GetName())
}
