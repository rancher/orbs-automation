package v1alpha3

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
	if len(s.PreEdit) == 0 && len(s.PostEdit) == 0 && s.Action == nil {
		r.Errorf("spec", "does nothing: give preEdit, postEdit or action")
	}
	if s.Action != nil {
		checkAction(r, "spec.action", *s.Action)
	}
	checkSteps(r, "spec.preEdit", s.PreEdit, inPreEdit)
	checkSteps(r, "spec.postEdit", s.PostEdit, inPostEdit)
	checkEnv(r, s.Env)
}

// checkAction checks an Edit's action: a strategy is optional, as the Holdings
// write themselves, but values go with one, and an action that gives nothing is a
// mistake.
func checkAction(r *config.Report, path string, s StrategyRef) {
	switch {
	case s.Name == "" && len(s.With) > 0:
		r.Errorf(path+".name", "required: with gives values to a strategy, so name it")
	case s.Name == "" && s.CommitTitle == "":
		r.Errorf(path, "gives nothing: name a strategy or give a commitTitle, or leave the action out")
	case s.Name == "":
		checkTitle(r, path+".commitTitle", s.CommitTitle)
	default:
		checkStrategy(r, path, s)
	}
}

// checkStrategy checks that a strategy is named, and named like one. Its values
// are checked by the strategy, when the engine is built.
func checkStrategy(r *config.Report, path string, s StrategyRef) {
	switch {
	case s.Name == "":
		r.Errorf(path+".name", "required: the strategy to run")
	case !strategyName.MatchString(s.Name):
		r.Errorf(path+".name", "%q is not a name: write it like chartsReleaseEntry", s.Name)
	}
	if s.CommitTitle != "" {
		checkTitle(r, path+".commitTitle", s.CommitTitle)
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

// Where a sequence of steps is: an Edit's preEdit or postEdit, or a Step's.
type stepPlace int

const (
	inPreEdit stepPlace = iota
	inPostEdit
	inStep
)

// checkSteps checks each step: its one kind, the kinds its place allows, and its
// range of lines.
func checkSteps(r *config.Report, path string, steps []Step, place stepPlace) {
	for i, st := range steps {
		at := fmt.Sprintf("%s[%d]", path, i)
		switch {
		case stepKinds(st) > 1:
			r.Errorf(at, "is one step: run, strategy or uses, one or the other")
		case st.Uses != nil && place == inStep:
			r.Errorf(at+".uses", "is not given: a Step uses no other Step")
		case st.Uses != nil:
			checkUsesStep(r, at, st)
		case st.Strategy != nil:
			checkStrategyStep(r, at, st)
		default:
			checkProgramStep(r, at, st)
		}
		checkStepCommit(r, at, st)
		switch {
		case !st.JoinNext || place == inStep:
		case place == inPostEdit && i == len(steps)-1:
			r.Errorf(at+".joinNext", "has no next commit to join: the last step of postEdit makes its own")
		case place == inPreEdit && !commitsAfter(steps[i+1:]):
			r.Errorf(at+".joinNext", "would join the action's commit, which holds the Holdings' write only: the last step of preEdit that changes files makes its own")
		}
		checkRange(r, at, lines.Range{Since: st.Since, Until: st.Until})
	}
}

// checkUsesStep checks a step that runs a Step: named, and committing only as the
// Step's own steps say.
func checkUsesStep(r *config.Report, at string, st Step) {
	if st.Uses.Name == "" {
		r.Errorf(at+".uses.name", "required: the Step it runs")
	}
	if st.JoinNext {
		r.Errorf(at+".joinNext", "is not given: a used Step's steps commit as they say")
	}
	if st.CommitTitle != "" {
		r.Errorf(at+".commitTitle", "is not given: a used Step's steps title their own commits")
	}
	if st.From != "" {
		r.Errorf(at+".from", "is where a program comes from, and a Step is not a program")
	}
	for key, value := range st.Uses.With {
		if len(value) != 1 {
			r.Errorf(at+".uses.with."+key, "is one value: an input is one template")
		}
	}
}

// commitsAfter says whether any of steps can make a commit.
func commitsAfter(steps []Step) bool { return len(steps) > 0 }

// checkStepCommit checks a step's commitTitle: a template, given only by a program
// step; a strategy step's is its strategy's.
func checkStepCommit(r *config.Report, at string, st Step) {
	if st.JoinNext && (st.CommitTitle != "" || (st.Strategy != nil && st.Strategy.CommitTitle != "")) {
		r.Errorf(at+".commitTitle", "is not given: the step joins the next commit, so it makes none to title")
	}
	if st.CommitTitle == "" {
		return
	}
	switch {
	case st.Strategy != nil:
		r.Errorf(at+".commitTitle", "is the strategy's: write it in strategy.commitTitle")
	default:
		checkTitle(r, at+".commitTitle", st.CommitTitle)
	}
}

// checkTitle checks that a commit's title is a template.
func checkTitle(r *config.Report, at, title string) {
	if _, err := templates.Placeholders(title); err != nil {
		r.Errorf(at, "%v", err)
	}
}

// stepKinds counts the kinds a step is written as.
func stepKinds(st Step) int {
	n := 0
	for _, is := range []bool{len(st.Run) > 0, st.Strategy != nil, st.Uses != nil} {
		if is {
			n++
		}
	}
	return n
}

// checkStrategyStep checks a step that runs a strategy: named, and with no repo
// to run a program from.
func checkStrategyStep(r *config.Report, at string, st Step) {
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
	for i, arg := range st.Run {
		if _, err := templates.Placeholders(arg); err != nil {
			r.Errorf(fmt.Sprintf("%s.run[%d]", at, i), "%v: a literal brace is written twice", err)
		}
	}
	if st.From != "" {
		oneOf(r, at+".from", st.From, FromConsumer, FromProducer, FromCentral)
	}
}
