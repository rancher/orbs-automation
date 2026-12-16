package bump

// ChartBase works out the base of the chart version a landing makes,
// MAJOR.MINOR.PATCH: its major is the floor, and its minor and patch are the
// pattern's, from the base the branch holds now, the upstream it holds now, and the
// version of the release that lands.
func ChartBase(pattern string, floor int, heldBase, heldUpstream, version string) (string, error) {
	return "", nil
}

// FloorLine is the Rancher line a chart's range starts at: the minimum of its
// catalog.cattle.io/rancher-version annotation, such as v2.15 for
// ">= 2.15.0-0 < 2.17.0-0".
func FloorLine(rancherVersion string) (string, error) {
	return "", nil
}
