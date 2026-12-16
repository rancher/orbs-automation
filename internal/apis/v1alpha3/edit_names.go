package v1alpha3

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/rancher/orbs-automation/internal/platform/config"
	"github.com/rancher/orbs-automation/internal/platform/templates"
)

// SubjectName is the name of what a change is called in an Edit's context: the
// Edit's subject, or the producer's config name.
const SubjectName = "subject"

// LandingNames are the names a landing gives the templates of its target: its
// Edits' and its holder's pull request title. They are the graph's, worked out on
// the read side before the plan.
var LandingNames = []string{"chart", "chartBase", "chartVersion", "heldChartBase", "heldUpstream"}

// editNames checks the values an Edit's steps name and the holdings they read and
// work out: a load or compute step names a holding the Edit refs; a compute step's
// holding is an ownVersion, worked out once; every ownVersion the Edit refs is
// worked out; and every name a step input or a strategy value uses is a variable
// of the release or the name of an earlier preEdit step, made once.
func (s *set) editNames() {
	for _, o := range s.objs {
		e, ok := o.(*Edit)
		if !ok {
			continue
		}
		r := s.at(o)
		refs := RefList(e, "holding")
		made := map[string]bool{}
		if s.followsLanding(refs) {
			for _, name := range LandingNames {
				made[name] = true
			}
		}
		computed := map[string]bool{}
		for i, st := range e.Spec.PreEdit {
			at := fmt.Sprintf("spec.preEdit[%d]", i)
			switch {
			case st.Load != nil:
				s.stepHolding(r, at+".load.holding", st.Load.Holding, refs)
				nameOnce(r, at+".load.as", st.Load.As, made)
			case st.Compute != nil:
				c := st.Compute
				if h := s.stepHolding(r, at+".compute.holding", c.Holding, refs); h != nil {
					switch {
					case h.Spec.Holds.Kind != HoldsOwnVersion:
						r.Errorf(at+".compute.holding", "Holding %q is a %s: a compute step works out an ownVersion", c.Holding, h.Spec.Holds.Kind)
					case computed[c.Holding]:
						r.Errorf(at+".compute.holding", "Holding %q is worked out twice: one compute step works out an ownVersion", c.Holding)
					}
					computed[c.Holding] = true
				}
				usesMade(r, at+".compute.", c.Inputs, made)
				nameOnce(r, at+".compute.as", c.As, made)
			case st.Strategy != nil:
				usesMade(r, at+".strategy.with.", withTemplates(st.Strategy.With), made)
				usesMade(r, at+".strategy.", map[string]string{"commitTitle": st.Strategy.CommitTitle}, made)
			default:
				usesMade(r, at+".run", runTemplates(st.Run), made)
				usesMade(r, at+".", map[string]string{"commitTitle": st.CommitTitle}, made)
			}
		}
		if e.Spec.Action != nil {
			usesMade(r, "spec.action.with.", withTemplates(e.Spec.Action.With), made)
			usesMade(r, "spec.action.", map[string]string{"commitTitle": e.Spec.Action.CommitTitle}, made)
		}
		for i, st := range e.Spec.PostEdit {
			at := fmt.Sprintf("spec.postEdit[%d]", i)
			if st.Strategy != nil {
				usesMade(r, at+".strategy.with.", withTemplates(st.Strategy.With), made)
				usesMade(r, at+".strategy.", map[string]string{"commitTitle": st.Strategy.CommitTitle}, made)
				continue
			}
			usesMade(r, at+".run", runTemplates(st.Run), made)
			usesMade(r, at+".", map[string]string{"commitTitle": st.CommitTitle}, made)
		}
		for _, name := range refs {
			if h, _ := s.index[KindHolding][name].(*Holding); h != nil && h.Spec.Holds.Kind == HoldsOwnVersion && !computed[name] {
				r.Errorf("refs.holding", "Holding %q is an ownVersion that no compute step of the Edit works out, so nothing could write it", name)
			}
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
// landing the project holds gives, or one a load or compute step of an Edit of the
// project's holdings makes.
func (s *set) titleNames() {
	made := map[string]map[string]bool{} // a project's name to the names its landings give and its Edits make
	for _, o := range s.objs {
		h, ok := o.(*Holding)
		if !ok || h.Spec.Landing == nil {
			continue
		}
		holder := Ref(h, "project")
		if made[holder] == nil {
			made[holder] = map[string]bool{}
		}
		for _, name := range LandingNames {
			made[holder][name] = true
		}
	}
	for _, o := range s.objs {
		e, ok := o.(*Edit)
		if !ok {
			continue
		}
		for _, name := range RefList(e, "holding") {
			h, _ := s.index[KindHolding][name].(*Holding)
			if h == nil {
				continue
			}
			holder := Ref(h, "project")
			if made[holder] == nil {
				made[holder] = map[string]bool{}
			}
			for _, st := range e.Spec.PreEdit {
				switch {
				case st.Load != nil && st.Load.As != "":
					made[holder][st.Load.As] = true
				case st.Compute != nil && st.Compute.As != "":
					made[holder][st.Compute.As] = true
				}
			}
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
			if !slices.Contains(prVars, name) && !made[p.Name][name] {
				r.Errorf("spec.pullRequests.title", "uses {%s}, which is no variable of a pull request (%s) and no name a landing of the project's or an Edit of its holdings makes", name, strings.Join(prVars, ", "))
			}
		}
		s.add(r)
	}
}

// stepHolding returns the holding a step names, reporting one the Edit does not
// ref. It is nil when the holding is not one of the Edit's.
func (s *set) stepHolding(r *config.Report, at, name string, refs []string) *Holding {
	if name == "" {
		return nil
	}
	if !slices.Contains(refs, name) {
		r.Errorf(at, "Holding %q is not one the Edit refs: a step reads and works out the Edit's own holdings", name)
		return nil
	}
	h, _ := s.index[KindHolding][name].(*Holding)
	return h
}

// nameOnce records the name a step gives its value, reporting one made before or
// one that is a variable of the release.
func nameOnce(r *config.Report, at, name string, made map[string]bool) {
	switch {
	case name == "":
		return
	case slices.Contains(formVars, name):
		r.Errorf(at, "%q is a variable of the release: give the value another name", name)
	case name == SubjectName:
		r.Errorf(at, "%q is what the change is called, the Edit's subject: give the value another name", name)
	case made[name]:
		r.Errorf(at, "%q is made twice: each value of the Edit has one name", name)
	}
	made[name] = true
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

// usesMade reports each template that uses a name which is neither a variable of
// the release nor made by an earlier step.
func usesMade(r *config.Report, at string, values map[string]string, made map[string]bool) {
	for _, key := range slices.Sorted(maps.Keys(values)) {
		names, err := templates.Placeholders(values[key])
		if err != nil {
			continue // a malformed template is reported where the document is checked alone
		}
		for _, name := range names {
			if !slices.Contains(formVars, name) && name != SubjectName && !made[name] {
				r.Errorf(at+key, "uses {%s}, which no step before it makes and is no variable of the release", name)
			}
		}
	}
}
