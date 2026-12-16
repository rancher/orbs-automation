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

func TestAnnotationsAreTheChartsOwn(t *testing.T) {
	data := archive(t, map[string]string{
		"rancher-backup/values.yaml":           "a: 1\n",
		"rancher-backup/charts/sub/Chart.yaml": "name: sub\nannotations:\n  catalog.cattle.io/rancher-version: \">= 2.1.0-0\"\n",
		"rancher-backup/Chart.yaml":            "apiVersion: v2\nname: rancher-backup\nannotations:\n  catalog.cattle.io/rancher-version: \">= 2.15.0-0 < 2.16.0-0\"\n  catalog.cattle.io/hidden: \"true\"\n",
	})

	got, err := Annotations(data)

	require.NoError(t, err)
	assert.Equal(t, map[string]string{
		"catalog.cattle.io/rancher-version": ">= 2.15.0-0 < 2.16.0-0",
		"catalog.cattle.io/hidden":          "true",
	}, got, "the top chart's, not a subchart's")
}

func TestAnnotationsOfAChartWithNone(t *testing.T) {
	got, err := Annotations(archive(t, map[string]string{"rancher-backup/Chart.yaml": "name: rancher-backup\n"}))

	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestAnnotationsRefuseWhatIsNotAChart(t *testing.T) {
	for name, data := range map[string][]byte{
		"not gzip":       []byte("plain text"),
		"no Chart.yaml":  archive(t, map[string]string{"rancher-backup/values.yaml": "a: 1\n"}),
		"a broken Chart": archive(t, map[string]string{"rancher-backup/Chart.yaml": "annotations: [\n"}),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Annotations(data)

			assert.Error(t, err)
		})
	}
}
