package v1alpha3

import (
	"testing"

	"github.com/rancher/orbs-automation/internal/platform/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func artifactDoc(spec string) string {
	return "apiVersion: graph.gero/v1alpha3\nkind: Artifact\nname: a\nrefs: {stream: s}\nspec:\n" + spec
}

func loadArtifact(t *testing.T, spec string) (*Artifact, config.Report) {
	t.Helper()
	objs, rep := decodeReport(t, artifactDoc(spec))
	if len(objs) == 0 {
		return nil, rep
	}
	require.Len(t, objs, 1)
	return objs[0].(*Artifact), rep
}

func TestAValidArtifactHasNoFindings(t *testing.T) {
	for name, spec := range map[string]string{
		"an image":                       "  kind: image\n  name: rancher/shell\n",
		"an image with registries":       "  kind: image\n  name: rancher/rancher-server\n  registries: [dockerhub, prime-staging, prime-production]\n  lines: {since: v2.16}\n",
		"a file named by the version":    "  kind: file\n  name: \"rancher-backup-<% version %>.tgz\"\n",
		"a file named by the tag":        "  kind: file\n  name: \"libfoo-<% tag %>.zip\"\n",
		"a file with a modifier":         "  kind: file\n  name: \"x-<% tag|trimprefix:v %>.tgz\"\n",
		"a Go module":                    "  kind: gomod\n  name: github.com/rancher/wrangler/v3\n",
		"a Helm chart":                   "  kind: helmChart\n  name: rancher-backup\n",
		"a Helm chart with its file":     "  kind: helmChart\n  name: rancher-backup\n  file: \"rancher-backup-v<% version %>.tgz\"\n",
		"partnered Helm charts":          "  kind: helmChart\n  parts:\n    - {name: rancher-backup}\n    - {name: rancher-backup-crd, file: \"crd-<% version %>.tgz\"}\n",
		"partnered images":               "  kind: image\n  parts:\n    - {name: rancher/rancher}\n    - {name: rancher/rancher-server, registries: [dockerhub]}\n",
		"a Go module in a subdirectory":  "  kind: gomod\n  name: github.com/rancher/ob-charts-tool/helmtools\n",
		"a range of lines":               "  kind: image\n  name: a/b\n  lines: {since: v2.14, until: v2.16}\n",
		"a range with the same two ends": "  kind: image\n  name: a/b\n  lines: {since: v2.15, until: v2.15}\n",
	} {
		t.Run(name, func(t *testing.T) {
			a, rep := loadArtifact(t, spec)

			assert.Empty(t, rep.Findings)
			assert.NotNil(t, a)
		})
	}
}

func TestArtifactRules(t *testing.T) {
	tests := []struct {
		name, spec, path, want string
	}{
		{"no kind", "  name: a/b\n", "spec.kind", "image, file, helmChart or gomod"},
		{"a kind that is neither", "  kind: chart\n  name: a/b\n", "spec.kind", "image, file, helmChart or gomod"},
		{"a chart name with a variable", "  kind: helmChart\n  name: \"rancher-backup-<% version %>\"\n", "spec.name", "chart's name"},
		{"a chart name that is not lowercase", "  kind: helmChart\n  name: Rancher-Backup\n", "spec.name", "chart's name"},
		{"a chart's file with an unknown variable", "  kind: helmChart\n  name: a\n  file: \"a-<% nope %>.tgz\"\n", "spec.file", "unknown placeholder <% nope %>"},
		{"a file on what is not a Helm chart", "  kind: file\n  name: x\n  file: y\n", "spec.file", "helmChart"},
		{"registries on a Helm chart", "  kind: helmChart\n  name: a\n  registries: [dockerhub]\n", "spec.registries", "image"},
		{"parts and a name", "  kind: helmChart\n  name: a\n  parts: [{name: b}, {name: c}]\n", "spec.name", "parts"},
		{"parts and a file", "  kind: helmChart\n  file: a.tgz\n  parts: [{name: b}, {name: c}]\n", "spec.file", "parts"},
		{"one part", "  kind: helmChart\n  parts: [{name: b}]\n", "spec.parts", "at least two"},
		{"a part with no name", "  kind: helmChart\n  parts: [{name: b}, {file: c.tgz}]\n", "spec.parts[1].name", "required"},
		{"a part listed twice", "  kind: helmChart\n  parts: [{name: b}, {name: b}]\n", "spec.parts[1].name", "twice"},
		{"a part whose name is not a chart's", "  kind: helmChart\n  parts: [{name: B}, {name: c}]\n", "spec.parts[0].name", "chart's name"},
		{"a file on a part of images", "  kind: image\n  parts: [{name: a/b, file: x}, {name: a/c}]\n", "spec.parts[0].file", "helmChart"},
		{"registries on a part of charts", "  kind: helmChart\n  parts: [{name: b, registries: [dockerhub]}, {name: c}]\n", "spec.parts[0].registries", "image"},
		{"no name", "  kind: image\n", "spec.name", "required"},
		{"an image name with a variable", "  kind: image\n  name: \"rancher/<% tag %>\"\n", "spec.name", "variables"},
		{"a file name with an unknown variable", "  kind: file\n  name: \"x-<% nope %>.tgz\"\n", "spec.name", "unknown placeholder <% nope %>"},
		{"a file name that is malformed", "  kind: file\n  name: \"x-<% tag.tgz\"\n", "spec.name", "unclosed"},
		{"a Go module with no name", "  kind: gomod\n", "spec.name", "required"},
		{"a Go module with a variable", "  kind: gomod\n  name: \"github.com/rancher/<% tag %>\"\n", "spec.name", "module path"},
		{"a Go module with a space", "  kind: gomod\n  name: \"github.com/rancher/a b\"\n", "spec.name", "module path"},
		{"registries on a Go module", "  kind: gomod\n  name: github.com/rancher/lasso\n  registries: [dockerhub]\n", "spec.registries", "image"},
		{"registries on a file", "  kind: file\n  name: x\n  registries: [dockerhub]\n", "spec.registries", "image"},
		{"a registry that does not exist", "  kind: image\n  name: a/b\n  registries: [quay]\n", "spec.registries[0]", "dockerhub, prime-staging or prime-production"},
		{"a registry listed twice", "  kind: image\n  name: a/b\n  registries: [dockerhub, dockerhub]\n", "spec.registries[1]", "twice"},
		{"a since that is not a line", "  kind: image\n  name: a/b\n  lines: {since: 2.16}\n", "spec.lines.since", "v2.16"},
		{"an until that is not a line", "  kind: image\n  name: a/b\n  lines: {until: latest}\n", "spec.lines.until", "v2.16"},
		{"a since after the until", "  kind: image\n  name: a/b\n  lines: {since: v2.16, until: v2.14}\n", "spec.lines", "after"},
	}
	require.NotEmpty(t, tests)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, rep := loadArtifact(t, tt.spec)

			assert.Nil(t, a, "an artifact that breaks a rule is dropped")
			assert.True(t, hasError(rep, tt.path, tt.want), "want an error at %s containing %q, got %v", tt.path, tt.want, rep.Findings)
		})
	}
}

func TestAnImageNameHasNoSpaces(t *testing.T) {
	a, rep := loadArtifact(t, "  kind: image\n  name: \"acme/a b\"\n")

	assert.Nil(t, a)
	assert.True(t, hasError(rep, "spec.name", "space"), "%v", rep.Findings)
}

func pinningDoc(kind, refs, spec string) string {
	return "apiVersion: graph.gero/v1alpha3\nkind: Artifact\nname: a\nrefs: " + refs + "\nspec:\n  kind: " + kind + "\n  name: github.com/rancher/wrangler/v3\n" + spec
}

func loadPinning(t *testing.T, kind, refs, spec string) (*Artifact, config.Report) {
	t.Helper()
	objs, rep := decodeReport(t, pinningDoc(kind, refs, spec))
	if len(objs) == 0 {
		return nil, rep
	}
	require.Len(t, objs, 1)
	return objs[0].(*Artifact), rep
}

func TestAnArtifactThatPinsReadsGoModUnlessItNamesAFile(t *testing.T) {
	a, rep := loadPinning(t, "gomod", "{stream: s, pins: lasso}", "")
	require.Empty(t, rep.Findings)
	assert.Equal(t, "go.mod", a.Spec.Pins.File, "the default is filled")

	a, rep = loadPinning(t, "gomod", "{stream: s, pins: [lasso, other]}", "  pins: {file: sub/go.mod}\n")
	require.Empty(t, rep.Findings)
	assert.Equal(t, "sub/go.mod", a.Spec.Pins.File)
	assert.Equal(t, []string{"lasso", "other"}, a.Refs["pins"])

	a, rep = loadPinning(t, "gomod", "{stream: s}", "")
	require.Empty(t, rep.Findings)
	assert.Empty(t, a.Spec.Pins.File, "an Artifact that pins nothing reads no file")
}

func TestArtifactPinRules(t *testing.T) {
	tests := []struct {
		name, kind, refs, spec, path, want string
	}{
		{"an image that pins", "image", "{stream: s, pins: lasso}", "", "refs.pins", "gomod"},
		{"a file that pins", "file", "{stream: s, pins: lasso}", "", "refs.pins", "gomod"},
		{"a file named and nothing pinned", "gomod", "{stream: s}", "  pins: {file: go.mod}\n", "spec.pins", "nothing is pinned"},
		{"an absolute file", "gomod", "{stream: s, pins: lasso}", "  pins: {file: /etc/go.mod}\n", "spec.pins.file", "relative"},
		{"a file that leaves the repo", "gomod", "{stream: s, pins: lasso}", "  pins: {file: ../go.mod}\n", "spec.pins.file", "inside the repo"},
		{"a file with a variable", "gomod", "{stream: s, pins: lasso}", "  pins: {file: \"<% tag %>/go.mod\"}\n", "spec.pins.file", "variables"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, rep := loadPinning(t, tt.kind, tt.refs, tt.spec)

			assert.Nil(t, a)
			assert.True(t, hasError(rep, tt.path, tt.want), "want an error at %s containing %q, got %v", tt.path, tt.want, rep.Findings)
		})
	}
}

func TestAHelmChartsFileIsHelmsPackageNameUnlessWritten(t *testing.T) {
	a, rep := loadArtifact(t, "  kind: helmChart\n  name: rancher-backup\n")
	require.Empty(t, rep.Findings)
	assert.Equal(t, "rancher-backup-<% version %>.tgz", a.Spec.File)

	a, rep = loadArtifact(t, "  kind: helmChart\n  name: rancher-backup\n  file: \"rancher-backup-<% tag %>.tgz\"\n")
	require.Empty(t, rep.Findings)
	assert.Equal(t, "rancher-backup-<% tag %>.tgz", a.Spec.File)
}

func TestAPartOfHelmChartsIsItsPackageUnlessWritten(t *testing.T) {
	a, rep := loadArtifact(t, "  kind: helmChart\n  parts:\n    - {name: rancher-backup}\n    - {name: rancher-backup-crd, file: \"crd-<% tag %>.tgz\"}\n")
	require.Empty(t, rep.Findings)
	assert.Equal(t, "rancher-backup-<% version %>.tgz", a.Spec.Parts[0].File)
	assert.Equal(t, "crd-<% tag %>.tgz", a.Spec.Parts[1].File)
	assert.Empty(t, a.Spec.File, "the Artifact has no file of its own")
}

func TestSplitArtifactRef(t *testing.T) {
	artifact, part := SplitArtifactRef("bro-charts/rancher-backup-crd")
	assert.Equal(t, "bro-charts", artifact)
	assert.Equal(t, "rancher-backup-crd", part)

	artifact, part = SplitArtifactRef("webhook-chart")
	assert.Equal(t, "webhook-chart", artifact)
	assert.Empty(t, part)
}
