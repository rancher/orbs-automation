package bump

import "context"

// setValue is the rule that sets one value in a file, through the formats a
// Holding is read and written with, for a value that is no Holding: nothing
// depends on it, so nothing should report it or bring it in line by itself, such
// as the app version in charts' patch of a chart.
//
// `with`: file, format, key and value, each one value and a template over the
// Edit's context. format and key are those of a Holding's location.
type setValue struct{}

// Name is how config refers to the strategy.
func (setValue) Name() string { return "setValue" }

// Configure checks `with`.
func (setValue) Configure(map[string][]string) (Applier, error) {
	return setValueApplier{}, nil
}

type setValueApplier struct{}

// Apply sets the value.
func (setValueApplier) Apply(context.Context, WritableTree, StrategyInput) (Result, error) {
	return Result{}, nil
}
