package v1alpha3

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// namesSet is a consumer holding an image of a producer, with the title, the
// holding's at and form, the artifact's name and the Edit's spec given.
func namesSet(title, at, form, artifact, edit string) []string {
	return []string{
		doc("RancherLines", "rancher", "", "  lines:\n    - id: v2.16\n"),
		doc("Project", "p", "", "  repo: {name: acme/a}\n  pullRequests: {title: \""+title+"\"}\n"),
		doc("Project", "q", "", "  repo: {name: acme/b}\n"),
		doc("Stream", "s", "{project: q}", streamSpec),
		doc("Artifact", "a", "{stream: s}", "  kind: file\n  name: \""+artifact+"\"\n"),
		doc("Holding", "h", "{project: p, artifact: a}", "  at: {file: \""+at+"\", key: .a}\n  holds: {kind: release, form: \""+form+"\"}\n"),
		doc("Edit", "e", "{holding: h}", edit),
	}
}

const (
	plainTitle    = "[<% branch %>] <% source %>"
	plainAt       = "f.yaml"
	plainForm     = "<% url %>"
	plainArtifact = "a-<% version %>.tgz"
	plainEdit     = "  postEdit:\n    - {run: x}\n"
)

func TestEachPlaceReadsTheNamesKnownByThen(t *testing.T) {
	rep := validateSet(t, namesSet(
		"[<% branch|trimprefix:release/ %>] <% source %> <% sourceRepo %> <% consumer %> <% consumerRepo %> <% line %> <% version %> <% releaseType %> <% changedFiles %> <% changedFrom %> <% changedTo %>",
		"<% consumer %>/<% consumerRepo %>/<% line %>/<% branch %>.yaml",
		"<% url %>#<% consumerRepo %>",
		"<% source %>-<% version %>.tgz",
		"  env: {NOTE: \"<% version %> for <% consumer %> on <% goToolchain %>\"}\n"+
			"  postEdit:\n    - {run: [echo, \"<% source %>\", \"<% sourceRepo %>\", \"<% consumer %>\", \"<% consumerRepo %>\", \"<% line %>\", \"<% branch %>\", \"<% releaseType %>\", \"<% sourceReleaseURL %>\", \"<% file %>\"]}\n",
	)...)

	assert.Empty(t, rep.Findings)
}

func TestAPlaceRefusesANameNotKnownThereOrGone(t *testing.T) {
	tests := []struct {
		name, title, at, form, artifact, edit, label, path, want string
	}{
		{"project, which is source", "<% project %>", plainAt, plainForm, plainArtifact, plainEdit, `Project "p"`, "spec.pullRequests.title", "project"},
		{"targetBranch, which is branch", "<% targetBranch %>", plainAt, plainForm, plainArtifact, plainEdit, `Project "p"`, "spec.pullRequests.title", "targetBranch"},
		{"file in a title, which is the release's", "<% file %>", plainAt, plainForm, plainArtifact, plainEdit, `Project "p"`, "spec.pullRequests.title", "file"},
		{"from in a title, which is changedFrom", "<% from %>", plainAt, plainForm, plainArtifact, plainEdit, `Project "p"`, "spec.pullRequests.title", "from"},
		{"base, which is gone", plainTitle, plainAt, plainForm, plainArtifact, "  postEdit:\n    - {run: [echo, \"<% base %>\"]}\n", `Edit "e"`, "spec.postEdit[0].run[1]", "base"},
		{"the toolchain in a step", plainTitle, plainAt, plainForm, plainArtifact, "  postEdit:\n    - {run: [echo, \"<% goToolchain %>\"]}\n", `Edit "e"`, "spec.postEdit[0].run[1]", "goToolchain"},
		{"a stage in a step", plainTitle, plainAt, plainForm, plainArtifact, "  postEdit:\n    - {run: [echo, \"<% stage %>\"]}\n", `Edit "e"`, "spec.postEdit[0].run[1]", "stage"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep := validateSet(t, namesSet(tt.title, tt.at, tt.form, tt.artifact, tt.edit)...)

			assert.True(t, hasSetError(rep, tt.label, tt.path, tt.want), "want an error at %s containing %q, got %v", tt.path, tt.want, rep.Findings)
		})
	}
}

func TestADocumentRefusesANameNotKnownThere(t *testing.T) {
	for name, tt := range map[string]struct{ src, path, want string }{
		"a release's name in at":                {holdingDoc("  at: {file: \"<% tag %>.yaml\", key: .a}\n  holds: {kind: release}\n"), "spec.at.file", "tag"},
		"a release's name in a series form":     {holdingDoc("  at: {file: f.yaml, key: .a}\n  holds: {kind: series, form: \"<% tag %>\"}\n"), "spec.holds.form", "tag"},
		"a target's name in a series form":      {holdingDoc("  at: {file: f.yaml, key: .a}\n  holds: {kind: series, form: \"<% line %>-<% major %>\"}\n"), "", ""},
		"the toolchain in a form":               {holdingDoc("  at: {file: f.yaml, key: .a}\n  holds: {kind: release, form: \"<% goToolchain %>\"}\n"), "spec.holds.form", "goToolchain"},
		"a target's name in an artifact's file": {artifactDoc("  kind: file\n  name: \"<% branch %>.tgz\"\n"), "spec.name", "branch"},
	} {
		t.Run(name, func(t *testing.T) {
			_, rep := decodeReport(t, tt.src)

			if tt.path == "" {
				assert.Empty(t, rep.Findings)
				return
			}
			assert.True(t, hasError(rep, tt.path, tt.want), "want an error at %s containing %q, got %v", tt.path, tt.want, rep.Findings)
		})
	}
}

func TestABranchPrefixReadsOnlyTheTargetsNames(t *testing.T) {
	prefixed := func(prefix string) string {
		return "apiVersion: graph.gero/v1alpha3\nkind: Project\nname: p\nspec:\n  repo: {name: acme/a}\n  pullRequests: {branchPrefix: \"" + prefix + "\"}\n"
	}

	_, rep := decodeReport(t, prefixed("bot/<% consumer %>/<% consumerRepo %>/<% line %>/"))
	assert.Empty(t, rep.Findings)
	for _, name := range []string{"source", "version", "changedFiles"} {
		_, rep := decodeReport(t, prefixed("bot/<% "+name+" %>/"))

		assert.True(t, hasError(rep, "spec.pullRequests.branchPrefix", name), "<%% %s %%>: %v", name, rep.Findings)
	}
}
