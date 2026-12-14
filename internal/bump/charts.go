package bump

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/platform/semver"
	"github.com/rancher/orbs-automation/internal/platform/yamledit"
)

// releaseList is the file of a charts v1 branch that lists, for each chart, the
// versions of it the branch adds.
const releaseList = "release.yaml"

// chartsRemovePreviousRC is the rule that takes the previous RC of a chart out of
// a charts v1 branch before its next RC or its stable is written: charts' make
// remove for each chart that moves with the package, and the version out of
// release.yaml. It runs only when the upstream the branch holds is an RC of the
// same version as the release, as the team's push to charts does.
//
// `with`: charts, the charts to remove the RC of, separated by commas; base and
// upstream, the chart's base version and the upstream's version the branch holds
// before the edit (the names of load steps, such as "{oldBase}").
type chartsRemovePreviousRC struct{}

// Name is how config refers to the strategy.
func (chartsRemovePreviousRC) Name() string { return "chartsRemovePreviousRC" }

// Configure checks `with`: charts, base and upstream, and nothing else.
func (s chartsRemovePreviousRC) Configure(with map[string][]string) (Applier, error) {
	if err := takesOnly(s.Name(), with, "charts", "base", "upstream"); err != nil {
		return nil, err
	}
	if _, err := chartList(s.Name(), with["charts"]); err != nil {
		return nil, err
	}
	return removePreviousRC{}, nil
}

type removePreviousRC struct{}

// Apply removes the previous RC, the base and upstream held before the edit
// joined as charts writes a version (110.0.5+up11.0.6-rc.1), of each chart.
// charts' make remove of a version it does not have fails, and the team's tooling
// goes on when it does, so a failure here is not an error either: the version is
// taken out of release.yaml all the same.
func (removePreviousRC) Apply(ctx context.Context, dst WritableTree, in StrategyInput) (Result, error) {
	charts, err := chartList("chartsRemovePreviousRC", in.With["charts"])
	if err != nil {
		return Result{}, err
	}
	upstream, base := one(in.With, "upstream"), one(in.With, "base")
	held, ok := semver.Parse(upstream)
	if !ok {
		return Result{}, fmt.Errorf("the upstream held, %q, is not a version", upstream)
	}
	release, ok := semver.Parse(in.Release.Version)
	if !ok {
		return Result{}, fmt.Errorf("the release %q is not a version", in.Release.Version)
	}
	if !held.IsPrerelease() || held.Major != release.Major || held.Minor != release.Minor || held.Patch != release.Patch {
		return Result{}, nil // no RC of this version to take out
	}
	if in.Runner == nil {
		return Result{}, errors.New("chartsRemovePreviousRC has no way to run make remove")
	}
	previous := base + "+up" + strings.TrimPrefix(upstream, "v")
	var res Result
	for _, chart := range charts {
		run := []string{"make", "remove", "CHART=" + chart, "VERSION=" + previous}
		_ = in.Runner.Run(ctx, chain.Step{Run: run}, StepEnv{Dir: in.Dir}) // a version charts does not have is not an error
		res.Changes = append(res.Changes, Change{Description: fmt.Sprintf("Ran `%s`", strings.Join(run, " "))})
	}
	data, err := dst.ReadFile(ctx, releaseList)
	if err != nil {
		return Result{}, fmt.Errorf("read %s: %w", releaseList, err)
	}
	for _, chart := range charts {
		out, removed, err := yamledit.ListRemove(data, chart, previous)
		if err != nil {
			return Result{}, fmt.Errorf("%s: %w", releaseList, err)
		}
		if removed {
			data = out
			res.Changes = append(res.Changes, Change{
				Path: releaseList, From: previous,
				Description: fmt.Sprintf("Removed `%s` of `%s` from `%s`", previous, chart, releaseList),
			})
		}
	}
	if err := dst.WriteFile(ctx, releaseList, data); err != nil {
		return Result{}, fmt.Errorf("write %s: %w", releaseList, err)
	}
	res.Changed = true
	return res, nil
}

// takesOnly checks that a strategy's `with` has each of the names and no other.
func takesOnly(strategy string, with map[string][]string, names ...string) error {
	var errs []error
	for _, name := range names {
		if _, ok := with[name]; !ok {
			errs = append(errs, fmt.Errorf("%s needs with.%s", strategy, name))
		}
	}
	for key := range with {
		if !slices.Contains(names, key) {
			errs = append(errs, fmt.Errorf("%s takes no with.%s: it takes %s", strategy, key, strings.Join(names, ", ")))
		}
	}
	return errors.Join(errs...)
}

// chartList reads the charts of a strategy's `with`, separated by commas.
func chartList(strategy string, value []string) ([]string, error) {
	text := strings.Join(value, ",")
	var charts []string
	for _, chart := range strings.Split(text, ",") {
		chart = strings.TrimSpace(chart)
		if chart == "" {
			return nil, fmt.Errorf("%s: with.charts %q has an empty chart: write the charts separated by commas", strategy, text)
		}
		charts = append(charts, chart)
	}
	return charts, nil
}
