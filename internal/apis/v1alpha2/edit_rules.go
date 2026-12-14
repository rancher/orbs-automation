package v1alpha2

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/rancher/orbs-automation/internal/apis/lines"
	"github.com/rancher/orbs-automation/internal/platform/config"
	"github.com/rancher/orbs-automation/internal/platform/templates"
)

// Where the program of a step comes from.
const (
	FromConsumer = "consumer"
	FromProducer = "producer"
	FromCentral  = "central"
)

// StrategyGoBump is the strategy that tidies the go.mod files its holdings write.
const StrategyGoBump = "goBump"

// strategyName is what the name of a strategy looks like: a camelCase word.
var strategyName = regexp.MustCompile(`^[a-z][A-Za-z0-9]*$`)

// SetDefaults does nothing: an Edit has no default.
func (e *Edit) SetDefaults() {}

// Validate checks what an Edit can alone: that it does something, that values
// go with a strategy, and each step's program and range of lines. That the
// strategy is known, and that its values are the ones it declares, is for the
// code that runs it.
func (e *Edit) Validate(_ config.Context, r *config.Report) {
	s := e.Spec
	if len(s.PreEdit) == 0 && len(s.PostEdit) == 0 && s.Strategy == nil {
		r.Errorf("spec", "does nothing: give preEdit, postEdit or strategy")
	}
	if s.Strategy != nil {
		checkStrategy(r, "spec.strategy", *s.Strategy)
	}
	checkSteps(r, "spec.preEdit", s.PreEdit, true)
	checkSteps(r, "spec.postEdit", s.PostEdit, false)
	checkEnv(r, s.Env)
}

// checkStrategy checks that a strategy is named, and named like one. Its values
// are checked by the strategy, when the engine is built.
func checkStrategy(r *config.Report, path string, s StrategyRef) {
	switch {
	case s.Name == "":
		r.Errorf(path+".name", "required: the strategy to run")
	case !strategyName.MatchString(s.Name):
		r.Errorf(path+".name", "%q is not a name: write it like chartsPackageBump", s.Name)
	}
}

// envName is what the name of an environment variable looks like.
var envName = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

// checkEnv checks the env of an Edit: each name is an environment variable of the
// shape programs read and not one of the engine's own, and each value is a template
// over the variables a target gives.
func checkEnv(r *config.Report, env map[string]string) {
	names := make([]string, 0, len(env))
	for name := range env {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		at := "spec.env." + name
		switch {
		case !envName.MatchString(name):
			r.Errorf(at, "%q is not the name of an environment variable: write it like GOTOOLCHAIN", name)
		case strings.HasPrefix(name, "GERO_"):
			r.Errorf(at, "%q is for the engine: names that start with GERO_ are its own", name)
		}
		if err := templates.Validate(env[name], templates.EnvVars); err != nil {
			r.Errorf(at, "%v", err)
		}
	}
}

// checkSteps checks each step: a program, or a strategy in preEdit, and its range
// of lines. pre is whether the steps are the preEdit ones.
func checkSteps(r *config.Report, path string, steps []Step, pre bool) {
	for i, st := range steps {
		at := fmt.Sprintf("%s[%d]", path, i)
		switch {
		case st.Strategy != nil && len(st.Run) > 0:
			r.Errorf(at, "is a program or a strategy, one or the other")
		case st.Strategy != nil:
			checkStrategyStep(r, at, st, pre)
		default:
			checkProgramStep(r, at, st)
		}
		checkRange(r, at, lines.Range{Since: st.Since, Until: st.Until})
	}
}

// checkStrategyStep checks a step that runs a strategy: in preEdit only, named,
// and with no repo to run a program from.
func checkStrategyStep(r *config.Report, at string, st Step, pre bool) {
	if !pre {
		r.Errorf(at+".strategy", "is a step of preEdit only: after the write, the Edit's strategy runs")
	}
	checkStrategy(r, at+".strategy", *st.Strategy)
	if st.From != "" {
		r.Errorf(at+".from", "is where a program comes from, and a strategy is not a program")
	}
}

// checkProgramStep checks a step that runs a program: the program, and where it
// comes from.
func checkProgramStep(r *config.Report, at string, st Step) {
	switch {
	case len(st.Run) == 0:
		r.Errorf(at+".run", "required: the program to run")
	case st.Run[0] == "":
		r.Errorf(at+".run", "the program is empty")
	}
	if st.From != "" {
		oneOf(r, at+".from", st.From, FromConsumer, FromProducer, FromCentral)
	}
}
