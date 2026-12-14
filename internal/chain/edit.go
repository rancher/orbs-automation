package chain

import (
	"strings"

	"github.com/rancher/orbs-automation/internal/apis/lines"
	"github.com/rancher/orbs-automation/internal/apis/v1alpha2"
)

// Edit is the extra steps of shipping into the holdings it follows.
type Edit struct {
	Doc      *v1alpha2.Edit
	holdings []*Holding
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

// Subject is what the edit's change is called in the consumer, or empty when the
// edit does not say.
func (e *Edit) Subject() string { return e.Doc.Spec.Subject }

// Strategy is the named rule that needs code, or empty.
func (e *Edit) Strategy() string { return e.Doc.Spec.StrategyName() }

// CommitTitle is the title of the commit of the Holdings' write, a template over
// the context, or empty.
func (e *Edit) CommitTitle() string { return e.Doc.Spec.CommitTitle }

// StrategyCommitTitle is the title of the strategy's commit, a template over the
// context, or empty.
func (e *Edit) StrategyCommitTitle() string {
	if e.Doc.Spec.Strategy == nil {
		return ""
	}
	return e.Doc.Spec.Strategy.CommitTitle
}

// With is the strategy's own values, each a list of templates.
func (e *Edit) With() map[string][]string {
	if e.Doc.Spec.Strategy == nil {
		return nil
	}
	return withOf(e.Doc.Spec.Strategy.With)
}

// withOf is a strategy's values as lists of templates.
func withOf(with map[string]v1alpha2.Value) map[string][]string {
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
	Load        string              // the holding a load step reads
	Compute     string              // the ownVersion holding a compute step works out
	Rule        string              // the rule of a compute step
	Inputs      map[string]string   // the rule's own inputs, templates over the context
	As          string              // the name a load or compute step gives its value
	CommitTitle string              // the title of the step's commit, a template over the context, or empty
	JoinNext    bool                // the step makes no commit: what it changed goes into the next one
	From        string              // where the program comes from: consumer, producer or central; "" is consumer
	Since       string
	Until       string
}

// IsStrategy reports whether the step runs a strategy and not a program.
func (s Step) IsStrategy() bool { return s.Strategy != "" }

// IsLoad reports whether the step puts what a holding holds into the context.
func (s Step) IsLoad() bool { return s.Load != "" }

// IsCompute reports whether the step works out an ownVersion holding's value.
func (s Step) IsCompute() bool { return s.Compute != "" }

// String is how the step is named in a plan, a commit and a pull request: its
// command line, or the strategy it runs.
func (s Step) String() string {
	if s.IsStrategy() {
		return "strategy " + s.Strategy
	}
	return strings.Join(s.Run, " ")
}

// FromProducer reports whether the step's program comes from the producer's repo.
func (s Step) FromProducer() bool { return s.From == v1alpha2.FromProducer }

// AppliesTo reports whether the step runs for a line.
func (s Step) AppliesTo(line string) bool {
	return (lines.Range{Since: s.Since, Until: s.Until}).Contains(line)
}

// PreEdit returns every step to run before writing, in order, whatever its lines.
func (e *Edit) PreEdit() []Step { return stepsOf(e.Doc.Spec.PreEdit) }

// PostEdit returns every step to run after writing, in order, whatever its lines.
func (e *Edit) PostEdit() []Step { return stepsOf(e.Doc.Spec.PostEdit) }

// Steps returns the steps to run before and after writing, for a line: those
// whose since and until hold it.
func (e *Edit) Steps(line string) (pre, post []Step) {
	return stepsFor(e.PreEdit(), line), stepsFor(e.PostEdit(), line)
}

func stepsOf(steps []v1alpha2.Step) []Step {
	out := make([]Step, len(steps))
	for i, st := range steps {
		out[i] = Step{Run: st.Run, From: st.From, Since: st.Since, Until: st.Until, CommitTitle: st.CommitTitle, JoinNext: st.JoinNext}
		if st.Strategy != nil {
			out[i].Strategy, out[i].With, out[i].CommitTitle = st.Strategy.Name, withOf(st.Strategy.With), st.Strategy.CommitTitle
		}
		if st.Load != nil {
			out[i].Load, out[i].As = st.Load.Holding, st.Load.As
		}
		if st.Compute != nil {
			out[i].Compute, out[i].Rule, out[i].Inputs, out[i].As = st.Compute.Holding, st.Compute.Rule, st.Compute.Inputs, st.Compute.As
		}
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
