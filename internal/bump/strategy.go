package bump

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/rancher/orbs-automation/internal/platform/yamledit"
)

// StrategyRegistry maps the names strategies claim to their code.
type StrategyRegistry struct {
	strategies map[string]Strategy
}

// NewStrategyRegistry returns an empty registry.
func NewStrategyRegistry() *StrategyRegistry {
	return &StrategyRegistry{strategies: map[string]Strategy{}}
}

// Builtin returns a registry with every strategy gero has, and the ones it names
// and has not built. The list is explicit on purpose, so what exists is visible
// here and not built up by init functions.
func Builtin() *StrategyRegistry {
	r := NewStrategyRegistry()
	r.Register(chartsReleaseEntry{})
	r.Register(chartsRemovePreviousRC{})
	r.Register(chartsTrackingEntry{})
	r.Register(goBump{})
	r.Register(setValue{})
	return r
}

// Register adds a strategy under the name it claims. Two strategies claiming one
// name is a programming error, so it panics.
func (r *StrategyRegistry) Register(s Strategy) {
	name := s.Name()
	if _, dup := r.strategies[name]; dup {
		panic(fmt.Sprintf("bump: two strategies claim the name %q", name))
	}
	r.strategies[name] = s
}

// Get returns the strategy of a name; the error lists what exists.
func (r *StrategyRegistry) Get(name string) (Strategy, error) {
	if s, ok := r.strategies[name]; ok {
		return s, nil
	}
	return nil, fmt.Errorf("strategy %q is not known: use one of %s", name, strings.Join(r.Names(), ", "))
}

// Names lists the strategies, sorted.
func (r *StrategyRegistry) Names() []string {
	names := make([]string, 0, len(r.strategies))
	for n := range r.strategies {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

// notBuilt is an Applier that says its strategy is declared and not built, so a
// run that needs it stops before it writes anything.
type notBuilt interface {
	NotBuilt() error
}

// chartsReleaseEntry is the rule of a charts v1 bump that the holdings and steps of
// its Edit cannot say: it puts the release's chart version, the base and the
// upstream's version joined as charts writes one (110.0.5+up11.0.6-rc.1), first
// in release.yaml for each chart that moves with the package.
type chartsReleaseEntry struct{}

// Name is how config refers to the strategy.
func (chartsReleaseEntry) Name() string { return "chartsReleaseEntry" }

// Configure reads `with`: charts, a chart or a list of them, and chartBase, the
// chart's base version for the release (the name of a compute step, such as
// "<% chartBase %>"), and nothing else.
func (s chartsReleaseEntry) Configure(with map[string][]string) (Applier, error) {
	if err := takesOnly(s.Name(), with, "charts", "chartBase"); err != nil {
		return nil, err
	}
	if err := oneEach(s.Name(), with, "chartBase"); err != nil {
		return nil, err
	}
	if _, err := chartList(s.Name(), with["charts"]); err != nil {
		return nil, err
	}
	return releaseEntry{}, nil
}

type releaseEntry struct{}

// Apply lists the release's chart version first in release.yaml for each chart,
// adding a chart's key when it has none. A version already listed is left as it
// is, so release.yaml lists each version once.
func (releaseEntry) Apply(ctx context.Context, dst WritableTree, in StrategyInput) (Result, error) {
	charts, err := chartList("chartsReleaseEntry", in.With["charts"])
	if err != nil {
		return Result{}, err
	}
	version := one(in.With, "chartBase") + "+up" + strings.TrimPrefix(in.Release.Version, "v")
	data, err := dst.ReadFile(ctx, releaseList)
	if err != nil {
		return Result{}, fmt.Errorf("read %s: %w", releaseList, err)
	}
	var res Result
	for _, chart := range charts {
		out, err := yamledit.ListPrepend(data, chart, version)
		if err != nil {
			return Result{}, fmt.Errorf("%s: %w", releaseList, err)
		}
		if bytes.Equal(out, data) {
			continue // listed already
		}
		data = out
		res.Changes = append(res.Changes, Change{
			Path: releaseList, To: version,
			Description: fmt.Sprintf("Listed `%s` of `%s` in `%s`", version, chart, releaseList),
		})
	}
	if len(res.Changes) == 0 {
		return res, nil
	}
	if err := dst.WriteFile(ctx, releaseList, data); err != nil {
		return Result{}, fmt.Errorf("write %s: %w", releaseList, err)
	}
	res.Changed = true
	return res, nil
}

// chartsTrackingEntry is the rule that tracks a chart release on charts'
// automation-core branch. The design names it, and it is not built: it is
// registered so that a config can name it, and a run that needs it says so.
type chartsTrackingEntry struct{}

// Name is how config refers to the strategy.
func (chartsTrackingEntry) Name() string { return "chartsTrackingEntry" }

// Configure takes any values: what it takes is settled when it is built.
func (s chartsTrackingEntry) Configure(map[string][]string) (Applier, error) {
	return unbuilt{name: s.Name()}, nil
}

// one is a strategy's value that is one string, or empty when it is not given or
// is a list of more than one.
func one(with map[string][]string, key string) string {
	if len(with[key]) != 1 {
		return ""
	}
	return with[key][0]
}

type unbuilt struct{ name string }

func (u unbuilt) NotBuilt() error {
	return fmt.Errorf("%w: %s is named in the config and gero cannot run it yet", ErrNotBuilt, u.name)
}

func (u unbuilt) Apply(context.Context, WritableTree, StrategyInput) (Result, error) {
	return Result{}, u.NotBuilt()
}
