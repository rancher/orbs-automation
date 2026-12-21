package bump

import (
	"context"
	"errors"
	"fmt"

	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/platform/helmchart"
	"github.com/rancher/orbs-automation/internal/platform/templates"
)

// rancherVersionAnnotation is the annotation of a chart that states the Rancher
// range it serves; its minimum is the chart's floor.
const rancherVersionAnnotation = "catalog.cattle.io/rancher-version"

// landing is what the landing of a target makes: the names of its chart version,
// and where its base is written.
type landing struct {
	holding *chain.Holding
	values  map[string]string
	base    Place
}

// The names a landing gives a target's templates.
const (
	nameChart         = "chart"
	nameChartBase     = "chartBase"
	nameChartVersion  = "chartVersion"
	nameHeldChartBase = "heldChartBase"
	nameHeldUpstream  = "heldUpstream"
)

// landingOf works out the landing of a target's holdings, read before anything is
// written: the chart's name (its first part's), its base by the landing's pattern
// over the release's floor and what the branch holds now, and the chart version.
// It is nil when no holding of the target is a landing.
func (r Route) landingOf(ctx context.Context, tree Tree, t Target, holdings []*chain.Holding, tag, commit string) (*landing, error) {
	var h *chain.Holding
	for _, x := range holdings {
		switch {
		case x.Landing() == "":
		case h != nil:
			return nil, fmt.Errorf("Holdings %q and %q are both landings of one change: give one", h.Name(), x.Name())
		default:
			h = x
		}
	}
	if h == nil {
		return nil, nil
	}
	fail := func(err error) (*landing, error) {
		return nil, fmt.Errorf("the landing of Holding %q: %w", h.Name(), err)
	}
	rel, err := t.releaseOf(r.Producer, r.pull, h, tag, commit)
	if err != nil {
		return fail(err)
	}
	chart := h.Artifact().Ref()
	base, err := r.intakePlace(t, chart, h.ChartPackage())
	if err != nil {
		return fail(err)
	}
	heldBase, err := readPlace(ctx, tree, base)
	if err != nil {
		return fail(err)
	}
	_, text, err := ReadValue(ctx, tree, h, t.Line, t.Branch)
	if err != nil {
		return fail(err)
	}
	heldUpstream, err := LoadedValue(h, text)
	if err != nil {
		return fail(err)
	}
	floor, err := r.floorOf(ctx, rel)
	if err != nil {
		return fail(err)
	}
	chartBase, err := ChartBase(h.Landing(), floor, heldBase, heldUpstream, rel.Version)
	if err != nil {
		return fail(err)
	}
	return &landing{holding: h, base: base, values: map[string]string{
		nameChart: chart, templates.ChartPackageName: h.ChartPackage(), nameChartBase: chartBase, nameChartVersion: chartBase + "+up" + rel.Version,
		nameHeldChartBase: heldBase, nameHeldUpstream: heldUpstream,
	}}, nil
}

// intakePlace is where the consumer keeps the base of a chart on a target's
// branch: its block's intake of a helmChart, rendered with the chart's name and
// its package.
func (r Route) intakePlace(t Target, chart, pkg string) (Place, error) {
	file, key, format, ok := r.Consumer.HelmChartIntake(t.Line)
	if !ok {
		return Place{}, fmt.Errorf("Project %q gives no intake.helmChart for line %s", r.Consumer.Name(), t.Line)
	}
	vars := targetVars(r.Consumer, t.Line, t.Branch)
	vars[nameChart], vars[templates.ChartPackageName] = chart, pkg
	f, err := templates.Render(file, vars)
	if err != nil {
		return Place{}, fmt.Errorf("intake file %q: %w", file, err)
	}
	k, err := templates.Render(key, vars)
	if err != nil {
		return Place{}, fmt.Errorf("intake key %q: %w", key, err)
	}
	if _, built := formats[format]; !built {
		return Place{}, fmt.Errorf("%w: the intake is in %s, which gero cannot read or write yet", ErrFormatNotBuilt, format)
	}
	return Place{File: f, Key: k, Format: format}, nil
}

// readPlace reads the value at a place in tree.
func readPlace(ctx context.Context, tree Tree, p Place) (string, error) {
	data, err := tree.ReadFile(ctx, p.File)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", p.File, err)
	}
	value, err := formats[p.Format].get(data, p.Key)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", p.File, err)
	}
	return value, nil
}

// floorOf is the chart major of a release's floor: the minimum of the Rancher range
// its chart states, read from the release's chart archive, through the consumer's
// floor of that line.
func (r Route) floorOf(ctx context.Context, rel Release) (int, error) {
	if r.engine == nil || r.engine.files == nil {
		return 0, errors.New("the chart's floor is read from the release's chart, and nothing here reads a release's files")
	}
	data, err := r.engine.files.ReadReleaseFile(ctx, rel.URL)
	if err != nil {
		return 0, fmt.Errorf("read the chart's floor: %w", err)
	}
	rng, ok, err := helmchart.Annotation(data, rancherVersionAnnotation)
	if err != nil {
		return 0, fmt.Errorf("read the chart's floor from %s: %w", rel.File, err)
	}
	if !ok {
		return 0, fmt.Errorf("the chart %s states no %s, so it has no floor", rel.File, rancherVersionAnnotation)
	}
	line, err := FloorLine(rng)
	if err != nil {
		return 0, fmt.Errorf("the chart %s: %w", rel.File, err)
	}
	floor := r.Consumer.FloorOf(line)
	if floor == 0 {
		return 0, fmt.Errorf("Project %q has no floor for %s, where the chart's range %q starts", r.Consumer.Name(), line, rng)
	}
	return floor, nil
}
