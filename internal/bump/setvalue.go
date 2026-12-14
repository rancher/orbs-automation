package bump

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
)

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

// Configure checks `with`: file, format, key and value, each one value, and a
// format gero can write.
func (s setValue) Configure(with map[string][]string) (Applier, error) {
	if err := takesOnly(s.Name(), with, "file", "format", "key", "value"); err != nil {
		return nil, err
	}
	if err := oneEach(s.Name(), with, "file", "format", "key", "value"); err != nil {
		return nil, err
	}
	if _, built := formats[one(with, "format")]; !built {
		return nil, fmt.Errorf("%s: with.format %q is not one gero can write: use %s", s.Name(), one(with, "format"), strings.Join(slices.Sorted(maps.Keys(formats)), ", "))
	}
	return setValueApplier{}, nil
}

type setValueApplier struct{}

// Apply sets the value at the key in the file, changing only that value, and
// reports the change. A value already there changes nothing, and a key the
// format cannot find once (a pattern that matches nowhere or in two places) is an
// error that leaves the file as it was.
func (setValueApplier) Apply(ctx context.Context, dst WritableTree, in StrategyInput) (Result, error) {
	file, key, value := one(in.With, "file"), one(in.With, "key"), one(in.With, "value")
	data, err := dst.ReadFile(ctx, file)
	if err != nil {
		return Result{}, fmt.Errorf("read %s: %w", file, err)
	}
	out, old, err := formats[one(in.With, "format")].set(data, key, value)
	if err != nil {
		return Result{}, fmt.Errorf("set %s in %s: %w", key, file, err)
	}
	if old == value {
		return Result{}, nil
	}
	if err := dst.WriteFile(ctx, file, out); err != nil {
		return Result{}, fmt.Errorf("write %s: %w", file, err)
	}
	return Result{Changed: true, Changes: []Change{change(Place{File: file, Key: key}, old, value)}}, nil
}
