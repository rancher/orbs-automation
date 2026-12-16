package v1alpha3

import (
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/rancher/orbs-automation/internal/platform/config"
	"github.com/rancher/orbs-automation/internal/platform/templates"
)

// KindStep is a composite step: steps several Edits share, written once.
const KindStep = "Step"

// CompositeStep is a document of kind Step: a sequence of steps several Edits
// share, which an Edit runs at one point with uses. Its Go name is not Step, which
// is one step of a sequence.
type CompositeStep struct {
	TypeMeta   `yaml:",inline"`
	ObjectMeta `yaml:",inline"`
	Spec       CompositeStepSpec `yaml:"spec"`
}

// CompositeStepSpec is the fields of a Step.
type CompositeStepSpec struct {
	// Inputs are the names an Edit gives the Step with uses' with, each required.
	Inputs []string `yaml:"inputs"`
	// Steps are run in order, as if written where the Step is used.
	Steps []Step `yaml:"steps"`
}

// UsesRef names a Step an Edit runs at one point, and gives its inputs.
type UsesRef struct {
	Name string           `yaml:"name"`
	With map[string]Value `yaml:"with"` // a value for each of the Step's inputs
}

// inputName is what the name of a Step's input looks like.
var inputName = regexp.MustCompile(`^[a-z][A-Za-z0-9]*$`)

// contextNames are every name a Step's input may not be: the names the context of
// an Edit has already.
var contextNames = templates.Join(templates.ReleaseNames, templates.TargetNames, []string{templates.ToolchainName},
	templates.LocationNames, templates.ArtifactNames, templates.SeriesNames, templates.LandingNames)

// Validate checks what a Step can alone: steps, of the kinds a Step may have, and
// inputs named once, apart from the names of the context.
func (s *CompositeStep) Validate(_ config.Context, r *config.Report) {
	if len(s.Spec.Steps) == 0 {
		r.Errorf("spec.steps", "has at least one step")
	}
	seen := map[string]bool{}
	for i, name := range s.Spec.Inputs {
		at := fmt.Sprintf("spec.inputs[%d]", i)
		switch {
		case !inputName.MatchString(name):
			r.Errorf(at, "%q is not a name: write it like patchFile", name)
		case seen[name]:
			r.Errorf(at, "%q is listed twice", name)
		case slices.Contains(contextNames, name):
			r.Errorf(at, "%q is a name the context has already: give the input another", name)
		}
		seen[name] = true
	}
	checkSteps(r, "spec.steps", s.Spec.Steps, inStep)
}

// usedSteps checks each uses of an Edit: a Step that exists, given a value for each
// of its inputs and none other, each a template over the Edit's context; the names
// the Step's steps read, each the Edit's context's or an input; and a Step whose
// last step joins the next commit, used where a commit follows.
func (s *set) usedSteps() {
	for _, o := range s.objs {
		e, ok := o.(*Edit)
		if !ok {
			continue
		}
		r := s.at(o)
		given := slices.Clone(templates.EditVars)
		if s.followsLanding(RefList(e, "holding")) {
			given = append(given, LandingNames...)
		}
		for _, phase := range []struct {
			path  string
			steps []Step
		}{{"spec.preEdit", e.Spec.PreEdit}, {"spec.postEdit", e.Spec.PostEdit}} {
			for i, st := range phase.steps {
				if st.Uses == nil || st.Uses.Name == "" {
					continue
				}
				at := fmt.Sprintf("%s[%d].uses", phase.path, i)
				step, _ := s.index[KindStep][st.Uses.Name].(*CompositeStep)
				if step == nil {
					r.Errorf(at+".name", "no Step named %q", st.Uses.Name)
					continue
				}
				s.checkWith(r, at, step, st.Uses.With, given)
				readable := append(slices.Clone(given), step.Spec.Inputs...)
				for _, name := range stepNames(step.Spec.Steps) {
					if !slices.Contains(readable, name) {
						r.Errorf(at, "Step %q uses {%s}, which is no variable of the release, no name a landing the Edit follows gives and no input of the Step", step.Name, name)
					}
				}
				last := step.Spec.Steps[len(step.Spec.Steps)-1]
				if last.JoinNext && i == len(phase.steps)-1 {
					r.Errorf(at, "Step %q's last step joins the next commit, and nothing follows it here to join", step.Name)
				}
			}
		}
		s.add(r)
	}
}

// checkWith checks the values a uses gives a Step: one for each input and none
// other, each a template over the names given.
func (s *set) checkWith(r *config.Report, at string, step *CompositeStep, with map[string]Value, given []string) {
	for _, input := range step.Spec.Inputs {
		if _, ok := with[input]; !ok {
			r.Errorf(at+".with", "gives no value for the input %q of Step %q", input, step.Name)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(with)) {
		if !slices.Contains(step.Spec.Inputs, key) {
			r.Errorf(at+".with."+key, "is no input of Step %q", step.Name)
			continue
		}
		for _, value := range with[key] {
			names, err := templates.Placeholders(value)
			if err != nil {
				continue // reported where the document is checked alone
			}
			for _, name := range names {
				if !slices.Contains(given, name) {
					r.Errorf(at+".with."+key, "uses {%s}, which is no variable of the release and no name a landing the Edit follows gives", name)
				}
			}
		}
	}
}

// stepNames are the names the templates of steps read, each once, in order.
func stepNames(steps []Step) []string {
	var out []string
	add := func(text string) {
		names, err := templates.Placeholders(text)
		if err != nil {
			return
		}
		for _, n := range names {
			if !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	for _, st := range steps {
		for _, arg := range st.Run {
			add(arg)
		}
		add(st.CommitTitle)
		if st.Strategy != nil {
			add(st.Strategy.CommitTitle)
			for _, value := range st.Strategy.With {
				for _, item := range value {
					add(item)
				}
			}
		}
	}
	return out
}
