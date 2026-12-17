package v1alpha3

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTheGroupsAreAtV1alpha3(t *testing.T) {
	assert.Equal(t, "graph.gero/v1alpha3", GraphAPIVersion)
	assert.Equal(t, "mechanics.gero/v1alpha3", MechanicsAPIVersion)
	assert.Equal(t, "config.gero/v1alpha3", ConfigAPIVersion)
}

func TestEachKindIsInItsGroup(t *testing.T) {
	for _, kind := range []string{KindProject, KindStream, KindArtifact, KindHolding, KindRancherLines, KindTeams} {
		assert.Equal(t, "graph.gero/v1alpha3", APIVersionOf(kind), kind)
	}
	assert.Equal(t, "mechanics.gero/v1alpha3", APIVersionOf(KindEdit))
	assert.Equal(t, "config.gero/v1alpha3", APIVersionOf(KindWorkflowsConfig))
}

func TestAFileMayHoldDocumentsOfEveryGroup(t *testing.T) {
	objs := decodeAll(t, `
apiVersion: graph.gero/v1alpha3
kind: Holding
name: h
spec:
  at: {file: go.mod, key: k, format: gomod}
  holds: {kind: release}
---
apiVersion: mechanics.gero/v1alpha3
kind: Edit
name: e
refs: {holding: h}
spec:
  postEdit:
    - {run: make}
`)

	require.Len(t, objs, 2)
	assert.IsType(t, &Holding{}, objs[0])
	assert.IsType(t, &Edit{}, objs[1])
}

func TestAKindOutsideItsGroupIsRefused(t *testing.T) {
	tests := []struct {
		name, src string
		want      []string
	}{
		{"an Edit in the graph's group", "apiVersion: graph.gero/v1alpha3\nkind: Edit\nname: a\n", []string{"kind", "Edit", "graph.gero/v1alpha3"}},
		{"a Project in the mechanics' group", "apiVersion: mechanics.gero/v1alpha3\nkind: Project\nname: a\n", []string{"kind", "Project", "mechanics.gero/v1alpha3"}},
		{"a document of gero/v1alpha2, which the groups replace", "apiVersion: gero/v1alpha2\nkind: Project\nname: a\n", []string{"apiVersion", "gero/v1alpha2", "graph.gero/v1alpha3", "mechanics.gero/v1alpha3"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Decode(strings.NewReader(tt.src), "a.yaml")

			require.Error(t, err)
			for _, w := range tt.want {
				assert.Contains(t, err.Error(), w)
			}
		})
	}
}
