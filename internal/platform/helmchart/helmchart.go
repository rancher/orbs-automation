// Package helmchart reads what gero needs of a packaged Helm chart: the
// annotations of its Chart.yaml. It does no I/O of its own, so a test feeds it an
// archive it builds.
package helmchart

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"strings"

	"go.yaml.in/yaml/v4"
)

// maxChartFile caps the Chart.yaml read, so a broken archive cannot make it read
// without end.
const maxChartFile = 1 << 20

// Annotations returns the annotations of the chart in a chart archive, a gzipped
// tar with <chart>/Chart.yaml at its top.
func Annotations(archive []byte) (map[string]string, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, fmt.Errorf("not a chart archive: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, errors.New("not a chart archive: no <chart>/Chart.yaml at its top")
		}
		if err != nil {
			return nil, fmt.Errorf("not a chart archive: %w", err)
		}
		dir, file, ok := strings.Cut(hdr.Name, "/")
		if !ok || dir == "" || file != "Chart.yaml" {
			continue // a subchart's Chart.yaml is deeper
		}
		data, err := io.ReadAll(io.LimitReader(tr, maxChartFile))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", hdr.Name, err)
		}
		var chart struct {
			Annotations map[string]string `yaml:"annotations"`
		}
		if err := yaml.Unmarshal(data, &chart); err != nil {
			return nil, fmt.Errorf("read %s: %w", hdr.Name, err)
		}
		return chart.Annotations, nil
	}
}
