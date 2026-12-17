package bump

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// chartPatch is the patch charts keeps of a chart's Chart.yaml, with the app
// version as a line of its context.
const chartPatch = `--- charts-original/Chart.yaml
+++ charts/Chart.yaml
@@ -22,7 +22,7 @@
 appVersion: v11.0.5
 description: Provides ability to back up and restore the Rancher application running
-icon: https://charts.rancher.io/assets/logos/backup-restore.svg
+icon: file://assets/logos/rancher-backup.svg
`

func setValueWith(file, format, key, value string) map[string][]string {
	return map[string][]string{"file": {file}, "format": {format}, "key": {key}, "value": {value}}
}

func applySetValue(t *testing.T, tree files, with map[string][]string) (Result, error) {
	t.Helper()
	a, err := setValue{}.Configure(setValueWith("<% f %>", "regex", "<% k %>", "<% v %>"))
	require.NoError(t, err)
	return a.Apply(bg, tree, StrategyInput{With: with})
}

func TestSetValueSetsAValueByAPatternAndLeavesTheRest(t *testing.T) {
	tree := files{"patch": chartPatch}

	res, err := applySetValue(t, tree, setValueWith("patch", "regex", `appVersion: (v\S+)`, "v11.0.6"))

	require.NoError(t, err)
	want := `--- charts-original/Chart.yaml
+++ charts/Chart.yaml
@@ -22,7 +22,7 @@
 appVersion: v11.0.6
 description: Provides ability to back up and restore the Rancher application running
-icon: https://charts.rancher.io/assets/logos/backup-restore.svg
+icon: file://assets/logos/rancher-backup.svg
`
	assert.Equal(t, want, tree["patch"])
	assert.True(t, res.Changed)
	require.Len(t, res.Changes, 1)
	assert.Equal(t, Change{Path: "patch", From: "v11.0.5", To: "v11.0.6",
		Description: "Updated `appVersion: (v\\S+)` in `patch` from `v11.0.5` to `v11.0.6`"}, res.Changes[0])
}

func TestSetValueSetsAValueInYAML(t *testing.T) {
	tree := files{"package.yaml": "url: x # the chart\nversion: 110.0.4\n"}

	res, err := applySetValue(t, tree, setValueWith("package.yaml", "yaml", "version", "110.0.5"))

	require.NoError(t, err)
	assert.Equal(t, "url: x # the chart\nversion: 110.0.5\n", tree["package.yaml"])
	assert.True(t, res.Changed)
}

func TestSetValueOfAValueAlreadyThereChangesNothing(t *testing.T) {
	tree := files{"patch": chartPatch}

	res, err := applySetValue(t, tree, setValueWith("patch", "regex", `appVersion: (v\S+)`, "v11.0.5"))

	require.NoError(t, err)
	assert.Equal(t, chartPatch, tree["patch"])
	assert.False(t, res.Changed)
	assert.Empty(t, res.Changes)
}

func TestSetValueRefusesAPatternThatIsNotInOnePlace(t *testing.T) {
	for name, src := range map[string]string{
		"no match":   "description: x\n",
		"two places": " appVersion: v1.0.0\n+appVersion: v1.0.1\n",
	} {
		t.Run(name, func(t *testing.T) {
			tree := files{"patch": src}

			_, err := applySetValue(t, tree, setValueWith("patch", "regex", `appVersion: (v\S+)`, "v2.0.0"))

			require.Error(t, err)
			assert.Contains(t, err.Error(), "patch")
			assert.Equal(t, src, tree["patch"], "the file is left as it was")
		})
	}
}

func TestSetValueTakesItsValues(t *testing.T) {
	tests := []struct {
		name string
		with map[string][]string
		want string
	}{
		{"no file", map[string][]string{"format": {"yaml"}, "key": {"k"}, "value": {"v"}}, "file"},
		{"no value", map[string][]string{"file": {"f"}, "format": {"yaml"}, "key": {"k"}}, "value"},
		{"a format gero cannot write", setValueWith("f", "toml", "k", "v"), "toml"},
		{"a value it does not take", map[string][]string{"file": {"f"}, "format": {"yaml"}, "key": {"k"}, "value": {"v"}, "colour": {"red"}}, "colour"},
		{"a file that is a list", map[string][]string{"file": {"a", "b"}, "format": {"yaml"}, "key": {"k"}, "value": {"v"}}, "file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := setValue{}.Configure(tt.with)

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}
