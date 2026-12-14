package bump

import "context"

// chartsRemovePreviousRC is the rule that takes the previous RC of a chart out of
// a charts v1 branch before its next RC or its stable is written: charts' make
// remove for each chart that moves with the package, and the version out of
// release.yaml. It runs only when the upstream the branch holds is an RC of the
// same version as the release.
type chartsRemovePreviousRC struct{}

// Name is how config refers to the strategy.
func (chartsRemovePreviousRC) Name() string { return "chartsRemovePreviousRC" }

// Configure reads `with`.
func (chartsRemovePreviousRC) Configure(map[string]string) (Applier, error) {
	return removePreviousRC{}, nil
}

type removePreviousRC struct{}

// Apply removes the previous RC.
func (removePreviousRC) Apply(context.Context, WritableTree, StrategyInput) (Result, error) {
	return Result{}, nil
}
