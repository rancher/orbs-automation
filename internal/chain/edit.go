package chain

import (
	"strings"

	"github.com/rancher/orbs-automation/internal/apis/lines"
	"github.com/rancher/orbs-automation/internal/apis/v1alpha3"
)

// Edit is the extra steps of shipping into the holdings it follows.
type Edit struct {
	Doc      *v1alpha3.Edit
	holdings []*Holding
	steps    map[string]*v1alpha3.CompositeStep // the Steps of the config, by name, which the Edit may use
}

// Name is the name of the document.
func (e *Edit) Name() string { return e.Doc.Name }

// Holdings returns the holdings the edit follows.
func (e *Edit) Holdings() []*Holding { return e.holdings }

// Holding returns the holding of the edit with the name, or nil. A load or compute
// step names one of them.
func (e *Edit) Holding(name string) *Holding {
	for _, h := range e.holdings {
		if h.Name() == name {
			return h
		}
	}
	return nil
}

// Env is the environment the edit's steps and strategy run in: names to templates
// that are rendered for each target.
func (e *Edit) Env() map[string]string { return e.Doc.Spec.Env }

// Strategy is the named rule that needs code, or empty.
func (e *Edit) Strategy() string { return e.Doc.Spec.StrategyName() }

// ActionCommitTitle is the title of the action's commit, the Holdings' write and
// its strategy, a template over the context, or empty.
func (e *Edit) ActionCommitTitle() string {
	if e.Doc.Spec.Action == nil {
		return ""
	}
	return e.Doc.Spec.Action.CommitTitle
}

// With is the strategy's own values, each a list of templates.
func (e *Edit) With() map[string][]string {
	if e.Doc.Spec.Action == nil {
		return nil
	}
	return withOf(e.Doc.Spec.Action.With)
}

// withOf is a strategy's values as lists of templates.
func withOf(with map[string]v1alpha3.Value) map[string][]string {
	if with == nil {
		return nil
	}
	out := make(map[string][]string, len(with))
	for key, value := range with {
		out[key] = []string(value)
	}
	return out
}

// Step is a program, or a strategy, run around the write of an edit, optionally
// only for a range of lines.
type Step struct {
	Run         []string            // the program or script path, then its arguments
	Strategy    string              // a strategy run at this point instead of a program
	With        map[string][]string // the strategy's own values, each a list of templates
	CommitTitle string              // the title of the step's commit, a template over the context, or empty
	// Given are the inputs of the Step this step is of, each a template over the
	// Edit's context, which the step's own templates read; empty for a step the
	// Edit writes itself.
	Given    map[string]string
	JoinNext bool   // the step makes no commit: what it changed goes into the next one
	From     string // where the program comes from: consumer, producer or central; "" is consumer
	Since    string
	Until    string
}

// IsStrategy reports whether the step runs a strategy and not a program.
func (s Step) IsStrategy() bool { return s.Strategy != "" }

// String is how the step is named in a plan, a commit and a pull request: its
// command line, or the strategy it runs.
func (s Step) String() string {
	if s.IsStrategy() {
		return "strategy " + s.Strategy
	}
	return strings.Join(s.Run, " ")
}

// FromProducer reports whether the step's program comes from the producer's repo.
func (s Step) FromProducer() bool { return s.From == v1alpha3.FromProducer }

// AppliesTo reports whether the step runs for a line.
func (s Step) AppliesTo(line string) bool {
	return (lines.Range{Since: s.Since, Until: s.Until}).Contains(line)
}

// PreEdit returns every step to run before writing, in order, whatever its lines.
func (e *Edit) PreEdit() []Step { return e.stepsOf(e.Doc.Spec.PreEdit) }

// PostEdit returns every step to run after writing, in order, whatever its lines.
func (e *Edit) PostEdit() []Step { return e.stepsOf(e.Doc.Spec.PostEdit) }

// Steps returns the steps to run before and after writing, for a line: those
// whose since and until hold it.
func (e *Edit) Steps(line string) (pre, post []Step) {
	return stepsFor(e.PreEdit(), line), stepsFor(e.PostEdit(), line)
}

// stepsOf is the steps of a sequence, each Step it uses in its place: the Step's
// steps, each given the uses' values, and in the uses' range of lines when the step
// has none of its own.
func (e *Edit) stepsOf(steps []v1alpha3.Step) []Step {
	var out []Step
	for _, st := range steps {
		if st.Uses == nil {
			out = append(out, stepOf(st))
			continue
		}
		given := map[string]string{}
		for key, value := range st.Uses.With {
			if len(value) > 0 {
				given[key] = value[0]
			}
		}
		if used := e.steps[st.Uses.Name]; used != nil {
			for _, inner := range used.Spec.Steps {
				s := stepOf(inner)
				s.Given = given
				if s.Since == "" && s.Until == "" {
					s.Since, s.Until = st.Since, st.Until
				}
				out = append(out, s)
			}
		}
	}
	return out
}

// stepOf is one step of a sequence, as the API writes it.
func stepOf(st v1alpha3.Step) Step {
	out := Step{Run: st.Run, From: st.From, Since: st.Since, Until: st.Until, CommitTitle: st.CommitTitle, JoinNext: st.JoinNext}
	if st.Strategy != nil {
		out.Strategy, out.With, out.CommitTitle = st.Strategy.Name, withOf(st.Strategy.With), st.Strategy.CommitTitle
	}
	return out
}

func stepsFor(steps []Step, line string) []Step {
	var out []Step
	for _, st := range steps {
		if st.AppliesTo(line) {
			out = append(out, st)
		}
	}
	return out
}
