// Package helmchart reads what gero needs of a packaged Helm chart: an
// annotation of its Chart.yaml. It does no I/O of its own, so a test feeds it an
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

	"github.com/rancher/orbs-automation/internal/platform/yamledit"
)

// maxChartFile caps the Chart.yaml read, so a broken archive cannot make it read
// without end.
const maxChartFile = 1 << 20

// Annotation returns an annotation of the chart in a chart archive, a gzipped tar
// with <chart>/Chart.yaml at its top; ok is false when the chart has no such
// annotation.
func Annotation(archive []byte, name string) (value string, ok bool, err error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return "", false, fmt.Errorf("not a chart archive: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return "", false, errors.New("not a chart archive: no <chart>/Chart.yaml at its top")
		}
		if err != nil {
			return "", false, fmt.Errorf("not a chart archive: %w", err)
		}
		dir, file, ok := strings.Cut(hdr.Name, "/")
		if !ok || dir == "" || file != "Chart.yaml" {
			continue // a subchart's Chart.yaml is deeper
		}
		data, err := io.ReadAll(io.LimitReader(tr, maxChartFile))
		if err != nil {
			return "", false, fmt.Errorf("read %s: %w", hdr.Name, err)
		}
		value, err := yamledit.Get(data, `annotations."`+name+`"`)
		if errors.Is(err, yamledit.ErrKeyNotFound) {
			return "", false, nil
		}
		if err != nil {
			return "", false, fmt.Errorf("read %s: %w", hdr.Name, err)
		}
		return value, true, nil
	}
}
