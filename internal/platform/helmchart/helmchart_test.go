package helmchart

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// archive builds a chart archive of the files given, by path.
func archive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, name := range []string{"rancher-backup/values.yaml", "rancher-backup/charts/sub/Chart.yaml", "rancher-backup/Chart.yaml"} {
		body, ok := files[name]
		if !ok {
			continue
		}
		require.NoError(t, tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body))}))
		_, err := tw.Write([]byte(body))
		require.NoError(t, err)
	}
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())
	return buf.Bytes()
}

func TestAnAnnotationIsTheTopChartsOwn(t *testing.T) {
	data := archive(t, map[string]string{
		"rancher-backup/values.yaml":           "a: 1\n",
		"rancher-backup/charts/sub/Chart.yaml": "name: sub\nannotations:\n  catalog.cattle.io/rancher-version: \">= 2.1.0-0\"\n",
		"rancher-backup/Chart.yaml":            "apiVersion: v2\nname: rancher-backup\nannotations:\n  catalog.cattle.io/rancher-version: \">= 2.15.0-0 < 2.16.0-0\"\n  catalog.cattle.io/hidden: \"true\"\n",
	})

	got, ok, err := Annotation(data, "catalog.cattle.io/rancher-version")

	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, ">= 2.15.0-0 < 2.16.0-0", got, "the top chart's, not a subchart's")
}

func TestAnAnnotationAChartDoesNotHave(t *testing.T) {
	_, ok, err := Annotation(archive(t, map[string]string{"rancher-backup/Chart.yaml": "name: rancher-backup\n"}), "catalog.cattle.io/rancher-version")

	require.NoError(t, err)
	assert.False(t, ok)
}

func TestAnAnnotationOfWhatIsNotAChartIsRefused(t *testing.T) {
	for name, data := range map[string][]byte{
		"not gzip":       []byte("plain text"),
		"no Chart.yaml":  archive(t, map[string]string{"rancher-backup/values.yaml": "a: 1\n"}),
		"a broken Chart": archive(t, map[string]string{"rancher-backup/Chart.yaml": "annotations: [\n"}),
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := Annotation(data, "catalog.cattle.io/rancher-version")

			assert.Error(t, err)
		})
	}
}
