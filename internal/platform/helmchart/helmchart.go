// Package helmchart reads what gero needs of a packaged Helm chart: the
// annotations of its Chart.yaml. It does no I/O of its own, so a test feeds it an
// archive it builds.
package helmchart

// Annotations returns the annotations of the chart in a chart archive, a gzipped
// tar with <chart>/Chart.yaml at its top.
func Annotations(archive []byte) (map[string]string, error) {
	return nil, nil
}
