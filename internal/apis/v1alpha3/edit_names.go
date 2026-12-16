package v1alpha3

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/rancher/orbs-automation/internal/platform/config"
	"github.com/rancher/orbs-automation/internal/platform/templates"
)

// LandingNames are the names a landing gives the templates of its target: its
// Edits' and its holder's pull request title. They are the graph's, worked out on
// the read side before the plan.
var LandingNames = []string{"chart", "chartBase", "chartVersion", "heldChartBase", "heldUpstream"}

// editNames checks the names an Edit's templates use: each is a variable of the
// release, or a name the landing it follows gives.
func (s *set) editNames() {
	for _, o := range s.objs {
		e, ok := o.(*Edit)
		if !ok {
			continue
		}
		r := s.at(o)
		given := map[string]bool{}
		if s.followsLanding(RefList(e, "holding")) {
			for _, name := range LandingNames {
				given[name] = true
			}
		}
		for phase, steps := range map[string][]Step{"spec.preEdit": e.Spec.PreEdit, "spec.postEdit": e.Spec.PostEdit} {
			for i, st := range steps {
				at := fmt.Sprintf("%s[%d]", phase, i)
				if st.Strategy != nil {
					usesGiven(r, at+".strategy.with.", withTemplates(st.Strategy.With), given)
					usesGiven(r, at+".strategy.", map[string]string{"commitTitle": st.Strategy.CommitTitle}, given)
					continue
				}
				usesGiven(r, at+".run", runTemplates(st.Run), given)
				usesGiven(r, at+".", map[string]string{"commitTitle": st.CommitTitle}, given)
			}
		}
		if e.Spec.Action != nil {
			usesGiven(r, "spec.action.with.", withTemplates(e.Spec.Action.With), given)
			usesGiven(r, "spec.action.", map[string]string{"commitTitle": e.Spec.Action.CommitTitle}, given)
		}
		s.add(r)
	}
}

// followsLanding reports whether one of the holdings named is a landing.
func (s *set) followsLanding(holdings []string) bool {
	for _, name := range holdings {
		if h, _ := s.index[KindHolding][name].(*Holding); h != nil && h.Spec.Landing != nil {
			return true
		}
	}
	return false
}

// titleNames checks the names a project's pull request title uses: each is a
// variable every pull request has, or one a strategy gives, or a name that a
// landing the project holds gives.
func (s *set) titleNames() {
	lands := map[string]bool{} // the projects that hold a landing
	for _, o := range s.objs {
		if h, ok := o.(*Holding); ok && h.Spec.Landing != nil {
			lands[Ref(h, "project")] = true
		}
	}
	for _, o := range s.objs {
		p, ok := o.(*Project)
		if !ok || p.Spec.PullRequests.Title == "" {
			continue
		}
		names, err := templates.Placeholders(p.Spec.PullRequests.Title)
		if err != nil {
			continue // reported where the document is checked alone
		}
		r := s.at(o)
		for _, name := range names {
			if !slices.Contains(prVars, name) && !(lands[p.Name] && slices.Contains(LandingNames, name)) {
				r.Errorf("spec.pullRequests.title", "uses {%s}, which is no variable of a pull request (%s) and no name a landing of the project's gives", name, strings.Join(prVars, ", "))
			}
		}
		s.add(r)
	}
}

// withTemplates is each template of a strategy's values by where it is: the key
// for a value of one string, and the key with the index for each item of a list.
func withTemplates(with map[string]Value) map[string]string {
	out := map[string]string{}
	for key, value := range with {
		if len(value) == 1 {
			out[key] = value[0]
			continue
		}
		for i, item := range value {
			out[fmt.Sprintf("%s[%d]", key, i)] = item
		}
	}
	return out
}

// runTemplates is each argument of a step's program by its index, as [i].
func runTemplates(run Command) map[string]string {
	out := map[string]string{}
	for i, arg := range run {
		out[fmt.Sprintf("[%d]", i)] = arg
	}
	return out
}

// usesGiven reports each template that uses a name which is neither a variable of
// the release nor one a landing gives.
func usesGiven(r *config.Report, at string, values map[string]string, given map[string]bool) {
	for _, key := range slices.Sorted(maps.Keys(values)) {
		names, err := templates.Placeholders(values[key])
		if err != nil {
			continue // a malformed template is reported where the document is checked alone
		}
		for _, name := range names {
			if !slices.Contains(formVars, name) && !given[name] {
				r.Errorf(at+key, "uses {%s}, which is no variable of the release and no name a landing the Edit follows gives", name)
			}
		}
	}
}
