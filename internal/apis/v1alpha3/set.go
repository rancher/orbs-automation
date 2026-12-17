package v1alpha3

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/rancher/orbs-automation/internal/apis/lines"

	"github.com/rancher/orbs-automation/internal/platform/config"
	"github.com/rancher/orbs-automation/internal/platform/graph"
	"github.com/rancher/orbs-automation/internal/platform/semver"
	"github.com/rancher/orbs-automation/internal/platform/templates"
)

// refKey is one key of a kind's refs: which kind it points at, whether it must be
// given, and whether it takes a list of names or one.
type refKey struct {
	target   string
	required bool
	list     bool
}

// refKeys are the refs each kind has. A kind that is not here has none.
var refKeys = map[string]map[string]refKey{
	KindStream: {"project": {target: KindProject, required: true}},
	KindArtifact: {
		"stream": {target: KindStream, required: true},
		"pins":   {target: KindArtifact, list: true},
	},
	KindHolding: {
		"project":  {target: KindProject, required: true},
		"artifact": {target: KindArtifact},
		"from":     {target: KindProject},
		"stream":   {target: KindStream},
	},
	KindEdit: {"holding": {target: KindHolding, required: true, list: true}},
}

// set is the documents of a set, indexed for the checks across them.
type set struct {
	origin func(Object) string
	ctx    config.Context
	objs   []Object
	index  map[string]map[string]Object // kind to name to the first document of it
	names  map[string]map[string]bool   // kind to the names it has
	rep    *config.Report
}

// at returns a report that names the document on its findings, and adds them to
// the set's own once reported.
func (s *set) at(o Object) *config.Report {
	source := ""
	if s.origin != nil {
		source = s.origin(o)
	}
	r := config.NewReport(source, 0, fmt.Sprintf("%s %q", o.GetKind(), o.GetName()))
	return &r
}

// add appends the findings of a report made by at.
func (s *set) add(r *config.Report) { s.rep.Findings = append(s.rep.Findings, r.Findings...) }

// ValidateSet checks what no one document can alone: the rules across a set of
// decoded and valid documents. See docs/design/CONFIG_SCHEMA.md, "Rules across
// documents".
func ValidateSet(objs []Object, ctx config.Context, r *config.Report) {
	ValidateSetFrom(objs, nil, ctx, r)
}

// ValidateSetFrom is ValidateSet for a caller that knows which source, such as a
// file, each document came from: origin names it, and a finding carries it. origin
// may be nil.
func ValidateSetFrom(objs []Object, origin func(Object) string, ctx config.Context, r *config.Report) {
	s := &set{origin: origin, ctx: ctx, objs: objs, names: map[string]map[string]bool{}, rep: r}
	s.index = map[string]map[string]Object{}
	for _, o := range objs {
		if s.index[o.GetKind()] == nil {
			s.index[o.GetKind()] = map[string]Object{}
		}
		if _, dup := s.index[o.GetKind()][o.GetName()]; !dup {
			s.index[o.GetKind()][o.GetName()] = o
		}
	}
	s.uniqueNames()
	s.refs()
	s.projects()
	s.rancherLines()
	s.knownLines()
	s.teams()
	s.knownTeams()
	s.artifacts()
	s.pins()
	s.pinOverlaps()
	s.streams()
	s.streamStages()
	s.holdingRefs()
	s.holdingParts()
	s.landings()
	s.holdingStages()
	s.editSteps()
	s.goBumpHoldings()
	s.editNames()
	s.usedSteps()
	s.titleNames()
	s.circular()
	s.omittedBranches()
	s.streamsDifferFromDestination()
	s.streamsOverlap()
	s.branchPrefixes()
	s.acknowledgements()
}

// uniqueNames reports each document whose name an earlier document of its kind
// already has.
func (s *set) uniqueNames() {
	for _, o := range s.objs {
		kind := o.GetKind()
		if s.names[kind] == nil {
			s.names[kind] = map[string]bool{}
		}
		if s.names[kind][o.GetName()] {
			r := s.at(o)
			r.Errorf("name", "%s %q is defined twice", kind, o.GetName())
			s.add(r)
		}
		s.names[kind][o.GetName()] = true
	}
}

// refs checks each document's refs: each key is one its kind has, each required
// key is given, a key that takes one name has one, and every name is a document
// of the kind the key points at.
func (s *set) refs() {
	for _, o := range s.objs {
		r := s.at(o)
		keys := refKeys[o.GetKind()]
		given := o.GetRefs()
		for _, key := range sortedRefKeys(given) {
			if _, ok := keys[key]; !ok {
				r.Errorf("refs."+key, "not a ref of a %s", o.GetKind())
			}
		}
		for _, key := range sortedRefKeys(keys) {
			s.checkRef(r, key, keys[key], given[key])
		}
		s.add(r)
	}
}

// checkRef checks the names given for one key of a kind's refs.
func (s *set) checkRef(r *config.Report, key string, k refKey, names []string) {
	path := "refs." + key
	if len(names) == 0 || (len(names) == 1 && names[0] == "") {
		if k.required {
			r.Errorf(path, "required: the name of a %s", k.target)
		}
		return
	}
	if !k.list && len(names) > 1 {
		r.Errorf(path, "takes one name, got %d", len(names))
		return
	}
	for i, name := range names {
		at := path
		if k.list {
			at = fmt.Sprintf("%s[%d]", path, i)
		}
		if k.target == KindArtifact {
			s.checkArtifactRef(r, at, name, key != "artifact")
			continue
		}
		if !s.names[k.target][name] {
			r.Errorf(at, "no %s named %q", k.target, name)
		}
	}
}

// checkArtifactRef checks a ref to an Artifact: one that exists, and of an
// Artifact with parts, one of its parts, as artifact/part. A Holding may also hold
// the whole, whose locations each name a part (holdingParts); onePart says the ref
// may not.
func (s *set) checkArtifactRef(r *config.Report, at, ref string, onePart bool) {
	name, part := SplitArtifactRef(ref)
	a, _ := s.index[KindArtifact][name].(*Artifact)
	switch {
	case !s.names[KindArtifact][name]:
		r.Errorf(at, "no %s named %q", KindArtifact, name)
	case a == nil:
	case part == "" && len(a.Spec.Parts) > 0 && onePart:
		r.Errorf(at, "Artifact %q has parts: name one of its parts, such as %s/%s", name, name, a.Spec.Parts[0].Name)
	case part != "" && len(a.Spec.Parts) == 0:
		r.Errorf(at, "Artifact %q has no parts: name it alone", name)
	case part != "":
		if _, ok := a.Part(part); !ok {
			r.Errorf(at, "Artifact %q has no part %q", name, part)
		}
	}
}

// sortedRefKeys returns the keys of a map in order, so findings come in one.
func sortedRefKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// projects reports a Project whose repo an earlier Project already has, a
// Project that is a final destination when an earlier one already is, and an
// alias that is the name of a Project or the alias of an earlier one.
func (s *set) projects() {
	repos := map[string]string{}   // repo name to the Project that has it
	aliased := map[string]string{} // alias to the Project that has it
	names := map[string]bool{}
	for _, o := range s.objs {
		if p, ok := o.(*Project); ok {
			names[p.Name] = true
		}
	}
	final := ""
	for _, o := range s.objs {
		p, ok := o.(*Project)
		if !ok {
			continue
		}
		r := s.at(o)
		key := strings.ToLower(p.Spec.Repo.Name)
		if first, dup := repos[key]; dup {
			r.Errorf("spec.repo.name", "%q is already the repo of Project %q", p.Spec.Repo.Name, first)
		} else {
			repos[key] = p.Name
		}
		for i, alias := range p.Spec.Aliases {
			at := fmt.Sprintf("spec.aliases[%d]", i)
			if names[alias] && alias != p.Name {
				r.Errorf(at, "%q is already the name of Project %q", alias, alias)
			} else if first, dup := aliased[alias]; dup && first != p.Name {
				r.Errorf(at, "%q is already an alias of Project %q", alias, first)
			} else {
				aliased[alias] = p.Name
			}
		}
		if p.Spec.FinalDestination {
			if final != "" {
				r.Errorf("spec.finalDestination", "only one Project is the final destination, and it is already Project %q", final)
			} else {
				final = p.Name
			}
		}
		s.add(r)
	}
}

// knownLines reports each line a document names that RancherLines does not list.
func (s *set) knownLines() {
	known := map[string]bool{}
	for _, o := range s.objs {
		if l, ok := o.(*RancherLines); ok {
			for _, ln := range l.Spec.Lines {
				known[ln.ID] = true
			}
		}
	}
	for _, o := range s.objs {
		r := s.at(o)
		check := func(path, id string) {
			if id != "" && !known[id] {
				r.Errorf(path, "%s is not in RancherLines", id)
			}
		}
		checkSpan := func(path string, rng lines.Range) {
			check(path+".since", rng.Since)
			check(path+".until", rng.Until)
		}
		switch o := o.(type) {
		case *Project:
			for bi, block := range o.Spec.Branches {
				for i, bl := range block.Lines {
					check(fmt.Sprintf("%s.lines[%d].line", o.blockPath(bi), i), bl.Line)
				}
			}
		case *Stream:
			for i, sl := range o.Spec.Lines {
				check(fmt.Sprintf("spec.lines[%d].line", i), sl.Line)
			}
		case *Artifact:
			checkSpan("spec.lines", o.Spec.Lines)
		case *Holding:
			checkSpan("spec.holds.lines", o.Spec.Holds.Lines)
		case *Edit:
			for _, steps := range []struct {
				path  string
				steps []Step
			}{{"spec.preEdit", o.Spec.PreEdit}, {"spec.postEdit", o.Spec.PostEdit}} {
				for i, st := range steps.steps {
					checkSpan(fmt.Sprintf("%s[%d]", steps.path, i), lines.Range{Since: st.Since, Until: st.Until})
				}
			}
		}
		s.add(r)
	}
}

// holdingRefs reports a Holding whose refs do not match what it holds: a release
// refs an artifact, a commit or a branch refs the project it is taken from, and a
// series refs the stream whose series it holds, which must have one for a line.
// holdingParts checks the parts a Holding's locations name: of a whole Artifact with
// parts, each location names one of its parts and every part is held somewhere; of
// anything else, no location names one.
func (s *set) holdingParts() {
	for _, o := range s.objs {
		h, ok := o.(*Holding)
		if !ok || Ref(h, "artifact") == "" {
			continue
		}
		a, _ := s.target(h, "artifact").(*Artifact)
		if a == nil {
			continue
		}
		_, part := SplitArtifactRef(Ref(h, "artifact"))
		whole := part == "" && len(a.Spec.Parts) > 0
		r := s.at(o)
		n := len(h.Spec.At)
		held := map[string]bool{}
		for i, at := range h.Spec.At {
			path := atPath(i, n) + ".part"
			switch {
			case !whole && at.Part != "":
				r.Errorf(path, "is only for a Holding of a whole Artifact with parts")
			case !whole:
			case at.Part == "":
				r.Errorf(path, "required: the part of Artifact %q held here, one of %s", a.Name, strings.Join(a.Things(), ", "))
			default:
				if _, ok := a.Part(at.Part); !ok {
					r.Errorf(path, "Artifact %q has no part %q", a.Name, at.Part)
				}
				held[at.Part] = true
			}
		}
		if whole {
			for _, p := range a.Things() {
				if !held[p] {
					r.Errorf("spec.at", "holds no location of the part %q of Artifact %q", p, a.Name)
				}
			}
		}
		s.add(r)
	}
}

// landings reports a landing that is not of a helmChart, or whose holder's block
// of a line the holding is for gives no intake of one.
func (s *set) landings() {
	for _, o := range s.objs {
		h, ok := o.(*Holding)
		if !ok || h.Spec.Landing == nil {
			continue
		}
		r := s.at(o)
		if a, _ := s.target(h, "artifact").(*Artifact); a != nil && a.Spec.Kind != ArtifactHelmChart {
			r.Errorf("spec.landing", "is only for a %s, and Artifact %q is %s", ArtifactHelmChart, a.Name, a.Spec.Kind)
		}
		if p := s.holder(h); p != nil {
			for _, ln := range p.Spec.Branches.Lines() {
				if !h.Spec.Holds.Lines.Contains(ln.Line) {
					continue
				}
				if b := p.Spec.Branches.BlockOf(ln.Line); b == nil || b.Intake == nil || b.Intake.HelmChart == nil {
					r.Errorf("spec.landing", "Project %q gives no intake.helmChart for line %s, where its base would be kept", p.Name, ln.Line)
					break
				}
			}
		}
		s.add(r)
	}
}

func (s *set) holdingRefs() {
	for _, o := range s.objs {
		h, ok := o.(*Holding)
		if !ok {
			continue
		}
		kind := h.Spec.Holds.Kind
		want := "from"
		switch kind {
		case HoldsRelease:
			want = "artifact"
		case HoldsSeries:
			want = "stream"
		}
		r := s.at(o)
		for _, ref := range []string{"artifact", "from", "stream"} {
			switch {
			case ref == want && len(refNames(h, ref)) == 0:
				r.Errorf("refs."+ref, "required for a holding of a %s", kind)
			case ref != want && len(refNames(h, ref)) > 0:
				r.Errorf("refs."+ref, "not for a holding of a %s: it refs %s", kind, want)
			}
		}
		if holder, prod := s.holder(h), s.producer(h); holder != nil && holder == prod {
			r.Errorf("refs."+want, "Project %q holds something of its own project", holder.Name)
		}
		if kind == HoldsSeries {
			s.seriesHolding(r, h)
		}
		s.add(r)
	}
}

// seriesHolding reports a series holding of a stream that has no series to hold,
// or whose form asks, for a line it is for, for a part that line's series does not have.
func (s *set) seriesHolding(r *config.Report, h *Holding) {
	st, _ := s.target(h, "stream").(*Stream)
	if st == nil {
		return
	}
	if st.Spec.Universal || len(st.Spec.Lines) == 0 {
		r.Errorf("refs.stream", "Stream %q has no series for a line, so a series holding has nothing to hold", st.Name)
		return
	}
	uses, _ := templates.Placeholders(h.Spec.Holds.Form)
	if !slices.Contains(uses, "minor") {
		return
	}
	for _, l := range st.Spec.Lines {
		if !h.Spec.Holds.Lines.Contains(l.Line) {
			continue // the holding is not for this line
		}
		if parsed, ok := semver.ParseSeries(l.Series); !ok || !hasMinor(parsed) {
			r.Errorf("spec.holds.form", "uses <%% minor %%>, and the series %q of Stream %q for %s has none", l.Series, st.Name, l.Line)
		}
	}
}

// hasMinor reports whether a series has a minor ("9.1.x" does, "9.x" does not).
func hasMinor(s semver.Series) bool {
	_, ok := s.Minor()
	return ok
}

// holder returns the Project a Holding is in, or nil.
func (s *set) holder(h *Holding) *Project {
	p, _ := s.target(h, "project").(*Project)
	return p
}

// target returns the document a ref of a document leads to, or nil when it gives
// no name or the name is not a document of the kind the key points at.
func (s *set) target(o Object, key string) Object {
	k := refKeyOf(o, key)
	name := Ref(o, key)
	if k.target == KindArtifact {
		name, _ = SplitArtifactRef(name)
	}
	return s.index[k.target][name]
}

// producer returns the Project a Holding holds something of: the one its
// artifact's stream is of, the one a stream is of, or the one it is taken from. It
// is nil when the refs do not lead to one.
func (s *set) producer(h *Holding) *Project {
	var st *Stream
	switch {
	case Ref(h, "from") != "":
		p, _ := s.target(h, "from").(*Project)
		return p
	case Ref(h, "stream") != "":
		st, _ = s.target(h, "stream").(*Stream)
	default:
		a, _ := s.target(h, "artifact").(*Artifact)
		if a == nil {
			return nil
		}
		st, _ = s.target(a, "stream").(*Stream)
	}
	if st == nil {
		return nil
	}
	p, _ := s.target(st, "project").(*Project)
	return p
}

// circular warns, once for each ring of projects that hold something of one
// another, of two or of more, on the last Holding of the ring in the order read.
// A ring is found as the shortest way round from the first project of each set of
// projects that all reach one another.
func (s *set) circular() {
	g := graph.New[string, *Holding]()
	order := map[*Holding]int{}
	for _, o := range s.objs {
		h, ok := o.(*Holding)
		if !ok || Ref(h, "project") == "" {
			continue
		}
		holder := Ref(h, "project")
		prod := s.producer(h)
		if prod == nil || prod.Name == holder {
			continue
		}
		order[h] = len(order)
		g.AddEdge(holder, prod.Name, h)
	}
	for _, ring := range g.Cycles() {
		var closing *Holding
		var path []string
		for i, name := range ring {
			next := ring[(i+1)%len(ring)]
			path = append(path, fmt.Sprintf("Project %q holds something of Project %q", name, next))
			for _, e := range g.Out(name) {
				if e.To == next {
					if closing == nil || order[e.Payload] > order[closing] {
						closing = e.Payload
					}
					break
				}
			}
		}
		r := s.at(closing)
		r.Warnf(RuleCircularHolding, "refs", "%s: the dependency is circular", strings.Join(path, ", which "))
		s.add(r)
	}
}

// branchPrefixes warns of a project's branchPrefix that uses a variable the key
// gero appends to it says already. It is a rule across the set, and not of the
// project alone, so a document can acknowledge it.
func (s *set) branchPrefixes() {
	for _, o := range s.objs {
		p, ok := o.(*Project)
		if !ok {
			continue
		}
		r := s.at(o)
		for _, v := range templates.PrefixRepeats(p.Spec.PullRequests.BranchPrefix) {
			r.Warnf(RuleBranchPrefixRedundantVar, "spec.pullRequests.branchPrefix", "uses <%% %s %%>, which the key gero appends to the prefix says already: remove it", v)
		}
		s.add(r)
	}
}

// omittedBranches warns of a line a Project gives no branch once the line is past
// development: an omitted branch means the default branch, which is for the line
// in development.
func (s *set) omittedBranches() {
	byID := map[string]lines.Line{}
	for _, o := range s.objs {
		if l, ok := o.(*RancherLines); ok {
			for _, ln := range l.Spec.Lines {
				byID[ln.ID] = ln
			}
		}
	}
	for _, o := range s.objs {
		p, ok := o.(*Project)
		if !ok {
			continue
		}
		r := s.at(o)
		for bi, block := range p.Spec.Branches {
			if block.Layout == LayoutStageBranches {
				continue // its lines are on the block's branches
			}
			for i, bl := range block.Lines {
				ln, known := byID[bl.Line]
				if bl.Branch != nil || !known {
					continue
				}
				if phase := ln.PhaseAt(s.ctx.Now); phase != lines.PhaseDevelopment {
					r.WarnLinef(RuleDefaultBranchPastDevelopment, bl.Line, fmt.Sprintf("%s.lines[%d].branch", p.blockPath(bi), i), "omitted, which means the default branch, for the line in development; %s is in %s: give it a branch, or \"\" for none yet", bl.Line, phase)
				}
			}
		}
		s.add(r)
	}
}

// rancherLines reports a RancherLines document after the first: there is one set
// of lines.
func (s *set) rancherLines() {
	first := ""
	for _, o := range s.objs {
		if _, ok := o.(*RancherLines); !ok {
			continue
		}
		if first == "" {
			first = o.GetName()
			continue
		}
		r := s.at(o)
		r.Errorf("spec", "only one RancherLines document is allowed, and %q is the first", first)
		s.add(r)
	}
}

// teams reports a Teams document after the first: there is one set of teams.
func (s *set) teams() {
	first := ""
	for _, o := range s.objs {
		if _, ok := o.(*Teams); !ok {
			continue
		}
		if first == "" {
			first = o.GetName()
			continue
		}
		r := s.at(o)
		r.Errorf("spec", "only one Teams document is allowed, and %q is the first", first)
		s.add(r)
	}
}

// knownTeams reports each team a Project's managedBy names that Teams does not
// list. shared is not a team and is not listed.
func (s *set) knownTeams() {
	known := map[string]bool{ManagedByShared: true}
	for _, o := range s.objs {
		if ts, ok := o.(*Teams); ok {
			for _, t := range ts.Spec.Teams {
				known[t.ID] = true
			}
		}
	}
	for _, o := range s.objs {
		p, ok := o.(*Project)
		if !ok {
			continue
		}
		r := s.at(o)
		for i, id := range p.Spec.Repo.ManagedBy {
			if !known[id] {
				r.Errorf(fmt.Sprintf("spec.repo.managedBy[%d]", i), "%s is not in Teams", id)
			}
		}
		s.add(r)
	}
}

// artifacts reports an Artifact of a kind and name that an earlier Artifact of
// the same Project has. A Go module and a file are the exception: the same module,
// or the same file of a release (the k3s binary), is an Artifact of each minor's
// Stream, so for them the name is unique within a Stream.
func (s *set) artifacts() {
	type key struct{ scope, kind, name string }
	seen := map[key]string{}
	for _, o := range s.objs {
		a, ok := o.(*Artifact)
		if !ok || Ref(a, "stream") == "" {
			continue
		}
		st, _ := s.target(a, "stream").(*Stream)
		if st == nil || Ref(st, "project") == "" {
			continue
		}
		scope, scopeKind := Ref(st, "project"), "Project"
		if a.Spec.Kind == ArtifactGoMod || a.Spec.Kind == ArtifactFile || a.Spec.Kind == ArtifactHelmChart {
			scope, scopeKind = st.Name, "Stream"
		}
		for _, thing := range a.Things() {
			k := key{scopeKind + " " + scope, a.Spec.Kind, thing}
			if first, dup := seen[k]; dup {
				r := s.at(o)
				r.Errorf("spec.name", "%q is already an artifact of %s %q, in Artifact %q", thing, scopeKind, scope, first)
				s.add(r)
				continue
			}
			seen[k] = a.Name
		}
	}
}

// streams reports a calver stream whose Project does not keep every release on
// one branch: the tag carries the line, so there is no branch for it to follow.
func (s *set) streams() {
	for _, o := range s.objs {
		st, ok := o.(*Stream)
		if !ok || st.Spec.Scheme != SchemeCalverLineStage || Ref(st, "project") == "" {
			continue
		}
		p, _ := s.target(st, "project").(*Project)
		if p == nil || p.Spec.Branches.Single() {
			continue
		}
		r := s.at(o)
		r.Errorf("spec.scheme", "%s needs Project %q to have layout single, where every release is on the default branch, and it has %s", SchemeCalverLineStage, p.Name, strings.Join(p.Spec.Branches.Layouts(), ", "))
		s.add(r)
	}
}

// streamsOverlap warns of two streams of one Project whose tag patterns could both
// match a tag, on the later stream: a tag then is a release of the first of them, and
// which that is depends on the order the documents are read.
func (s *set) streamsOverlap() {
	earlier := map[string][]*Stream{} // the streams read so far, by Project
	for _, o := range s.objs {
		st, ok := o.(*Stream)
		if !ok || Ref(st, "project") == "" {
			continue
		}
		project := Ref(st, "project")
		for _, before := range earlier[project] {
			if patternsMayOverlap(before.Spec.TagPattern, st.Spec.TagPattern) {
				r := s.at(o)
				r.Warnf(RuleStreamsOverlap, "spec.tagPattern", "%q can match a tag that Stream %q of Project %q matches with %q, and a tag that both match is a release of the one read first", st.Spec.TagPattern, before.Name, project, before.Spec.TagPattern)
				s.add(r)
				break
			}
		}
		earlier[project] = append(earlier[project], st)
	}
}

// patternsMayOverlap is whether a tag could match both patterns. It compares what each
// writes before its first wildcard, and says yes when one is the start of the other,
// so it may warn of two patterns a tag exclusion keeps apart, and never misses a pair
// that start the same. The default pattern is filled in before a set is checked, so an
// empty one is a document not yet defaulted, which says nothing.
func patternsMayOverlap(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	pa, pb := literalStart(a), literalStart(b)
	return strings.HasPrefix(pa, pb) || strings.HasPrefix(pb, pa)
}

// literalStart is the part of a tag pattern before its first wildcard.
func literalStart(pattern string) string {
	if i := strings.IndexAny(pattern, `*?[\`); i >= 0 {
		return pattern[:i]
	}
	return pattern
}

// stagesOf is the names of the stages the streams of a Project have.
func (s *set) stagesOf(p *Project) map[string]bool {
	stages := map[string]bool{}
	for _, o := range s.objs {
		st, ok := o.(*Stream)
		if !ok || Ref(st, "project") == "" || Ref(st, "project") != p.Name {
			continue
		}
		for _, stage := range st.EffectiveStages(p.Spec.Branches.Stages()) {
			stages[stage.Name] = true
		}
	}
	return stages
}

// holdingStages checks the stages a Holding names: its stage is a stage of the
// holder's branch layout, and its stages are stages the producer's streams have.
func (s *set) holdingStages() {
	for _, o := range s.objs {
		h, ok := o.(*Holding)
		if !ok {
			continue
		}
		r := s.at(o)
		holds := h.Spec.Holds
		if holder := s.holder(h); holder != nil && holds.Stage != "" {
			stages := holder.Spec.Branches.Stages()
			switch {
			case len(stages) == 0:
				r.Errorf("spec.holds.stage", "%q needs Project %q to name stages in branches.stages, and it names none", holds.Stage, holder.Name)
			case !slices.Contains(stages, holds.Stage):
				r.Errorf("spec.holds.stage", "%q is not a stage of branches.stages of Project %q (%s)", holds.Stage, holder.Name, quoteAll(stages))
			default:
				if without := linesWithoutStage(holder, holds.Lines, holds.Stage); len(without) > 0 {
					r.Errorf("spec.holds.stage", "%q is not a stage of the branches of Project %q for %s", holds.Stage, holder.Name, strings.Join(without, ", "))
				}
			}
		}
		if prod := s.producer(h); prod != nil && len(holds.Stages) > 0 {
			have := s.stagesOf(prod)
			for i, stage := range holds.Stages {
				if stage != "" && !have[stage] {
					r.Errorf(fmt.Sprintf("spec.holds.stages[%d]", i), "%q is not a stage of Project %q", stage, prod.Name)
				}
			}
		}
		s.add(r)
	}
}

// editSteps checks that a step run from the producer has a producer a team
// manages, for each Holding the Edit follows: gero runs nothing out of a repo no
// team owns. Whether the active team is that team is known only when a command
// runs, which skips the step for a producer the team does not own.
func (s *set) editSteps() {
	for _, o := range s.objs {
		e, ok := o.(*Edit)
		if !ok {
			continue
		}
		r := s.at(o)
		for _, group := range []struct {
			path  string
			steps []Step
		}{{"spec.preEdit", e.Spec.PreEdit}, {"spec.postEdit", e.Spec.PostEdit}} {
			for i, st := range group.steps {
				if st.From != FromProducer {
					continue
				}
				for _, name := range RefList(e, "holding") {
					h, _ := s.index[KindHolding][name].(*Holding)
					if h == nil {
						continue
					}
					if prod := s.producer(h); prod != nil && !hasTeam(prod.Spec.Repo) {
						r.Errorf(fmt.Sprintf("%s[%d].from", group.path, i), "no team manages Project %q, so nothing is run from it (Holding %q)", prod.Name, name)
					}
				}
			}
		}
		s.add(r)
	}
}

// hasTeam reports whether a team manages the repo: it names one that is not
// shared, which no team owns, and is not outside the organization. A shared
// managedBy is always alone, so it is the first.
func hasTeam(repo Repo) bool {
	return len(repo.ManagedBy) > 0 && repo.ManagedBy[0] != ManagedByShared && !repo.External
}

// acknowledgements checks what each document says is expected, and marks the
// warnings it matches as acknowledged. An acknowledgement that matches no warning
// is a warning itself. It runs last, so every other warning exists.
func (s *set) acknowledgements() {
	for _, o := range s.objs {
		acks := o.GetAcknowledge()
		if len(acks) == 0 {
			continue
		}
		r := s.at(o)
		label := fmt.Sprintf("%s %q", o.GetKind(), o.GetName())
		for i, a := range acks {
			path := fmt.Sprintf("acknowledge[%d]", i)
			if !validAcknowledgement(r, path, a) {
				continue
			}
			if slices.Contains(observed, a.Rule) {
				continue // raised by reading a repo, which validation does not do: it cannot say none matched
			}
			if !s.acknowledge(label, a) {
				r.Warnf(RuleAcknowledgementUnused, path, "acknowledges %s, which this document does not raise%s", a.Rule, forLines(a.Lines))
			}
		}
		s.add(r)
	}
}

// acknowledge marks the warnings of a document that an acknowledgement matches:
// the same rule and, when it is limited to lines, a warning about one of them. It
// reports whether it matched any.
func (s *set) acknowledge(label string, a Acknowledgement) bool {
	matched := false
	for i := range s.rep.Findings {
		f := &s.rep.Findings[i]
		if f.Severity != config.Warning || f.Acknowledged || f.Label != label || !covers(a, f.Rule, f.Line) {
			continue
		}
		f.Acknowledged, f.Reason = true, a.Reason
		matched = true
	}
	return matched
}

// Acknowledges says whether acks acknowledge a warning of a rule, about a line when
// it has one, and the reason when they do. An acknowledgement with no lines
// covers every warning of the rule; one with lines covers only a warning about a
// line in them.
func Acknowledges(acks []Acknowledgement, rule, line string) (reason string, ok bool) {
	for _, a := range acks {
		if covers(a, rule, line) {
			return a.Reason, true
		}
	}
	return "", false
}

// covers says whether an acknowledgement covers a warning of a rule about a line:
// the same rule and, when it is limited to lines, a warning about one of them.
func covers(a Acknowledgement, rule, line string) bool {
	if a.Rule != rule {
		return false
	}
	return a.Lines == (lines.Range{}) || (line != "" && a.Lines.Contains(line))
}

// validAcknowledgement reports an error at path for each thing wrong with an
// acknowledgement, and whether it had none.
func validAcknowledgement(r *config.Report, path string, a Acknowledgement) bool {
	before := len(r.Findings)
	switch {
	case a.Rule == "":
		r.Errorf(path+".rule", "is required")
	case !slices.Contains(acknowledgeable, a.Rule):
		r.Errorf(path+".rule", "%q is not a rule a document can acknowledge: use %s", a.Rule, orList(acknowledgeable))
	}
	if strings.TrimSpace(a.Reason) == "" {
		r.Errorf(path+".reason", "is required: say why the warning is expected")
	}
	checkRange(r, path+".lines", a.Lines)
	return len(r.Findings) == before
}

// forLines writes " for lines from v2.15 to v2.16", or nothing for every line.
func forLines(r lines.Range) string {
	switch {
	case r.Since != "" && r.Until != "":
		return " for lines " + r.Since + " to " + r.Until
	case r.Since != "":
		return " for lines from " + r.Since
	case r.Until != "":
		return " for lines up to " + r.Until
	}
	return ""
}

// streamsDifferFromDestination warns, on a holding of a project with a branch for
// each line, of a line for which the final destination holds another stream of
// the same artifact: the same kind and name, in another Stream. A line is
// compared when the holder lists it and its holding covers it, and the
// destination lists it and a holding of the same artifact covers it. The
// destination is not compared with itself, and without one nothing is compared.
func (s *set) streamsDifferFromDestination() {
	dest := s.finalDestination()
	if dest == nil {
		return
	}
	type identity struct{ kind, name string } // an artifact, by its kind and name
	type held struct {
		o       Object
		holding *Holding
		id      identity
		stream  string
	}
	destHeld := map[identity][]held{} // what the destination holds of each artifact
	var holders []held
	for _, o := range s.objs {
		h, ok := o.(*Holding)
		if !ok || h.Spec.Holds.Kind != HoldsRelease || Ref(h, "artifact") == "" {
			continue
		}
		a, _ := s.target(h, "artifact").(*Artifact)
		if a == nil || Ref(a, "stream") == "" {
			continue
		}
		thing := a.Spec.Name
		if _, part := SplitArtifactRef(Ref(h, "artifact")); part != "" {
			thing = part
		}
		x := held{o, h, identity{a.Spec.Kind, thing}, Ref(a, "stream")}
		if s.holder(h) == dest {
			destHeld[x.id] = append(destHeld[x.id], x)
		} else {
			holders = append(holders, x)
		}
	}
	for _, x := range holders {
		holder := s.holder(x.holding)
		if holder == nil || holder.Spec.Branches.Single() {
			continue
		}
		r := s.at(x.o)
		for _, ln := range holder.Spec.Branches.Lines() {
			if !x.holding.Spec.Holds.Lines.Contains(ln.Line) || !listsLine(dest, ln.Line) {
				continue
			}
			for _, d := range destHeld[x.id] {
				if !d.holding.Spec.Holds.Lines.Contains(ln.Line) || d.stream == x.stream {
					continue
				}
				r.WarnLinef(RuleStreamDiffersFromDestination, ln.Line, "refs.artifact",
					"holds Stream %q for %s, where Project %q, the final destination, holds Stream %q", x.stream, ln.Line, dest.Name, d.stream)
				break
			}
		}
		s.add(r)
	}
}

// linesWithoutStage is the lines of the holder within the range whose block does
// not have the stage.
func linesWithoutStage(holder *Project, within lines.Range, stage string) []string {
	var out []string
	for _, block := range holder.Spec.Branches {
		if slices.Contains(block.Stages, stage) {
			continue
		}
		for _, bl := range block.Lines {
			if within.Contains(bl.Line) {
				out = append(out, bl.Line)
			}
		}
	}
	return out
}

// streamStages reports a chartVersion stream that takes its stages from the
// blocks of its lines when those blocks have different stages: it lists its own.
func (s *set) streamStages() {
	for _, o := range s.objs {
		st, ok := o.(*Stream)
		if !ok || st.Spec.Scheme != SchemeChartVersion || len(st.Spec.Stages) > 0 || Ref(st, "project") == "" {
			continue
		}
		p, _ := s.target(st, "project").(*Project)
		if p == nil {
			continue
		}
		var first []string
		seen := false
		for _, sl := range st.Spec.Lines {
			block := p.Spec.Branches.BlockOf(sl.Line)
			if block == nil {
				continue
			}
			if !seen {
				first, seen = block.Stages, true
				continue
			}
			if !slices.Equal(first, block.Stages) {
				r := s.at(o)
				r.Errorf("spec.stages", "is required: the lines fall in blocks of Project %q with different stages (%s and %s)", p.Name, quoteAll(first), quoteAll(block.Stages))
				s.add(r)
				break
			}
		}
	}
}

// finalDestination returns the Project that is the final destination, or nil.
func (s *set) finalDestination() *Project {
	for _, o := range s.objs {
		if p, ok := o.(*Project); ok && p.Spec.FinalDestination {
			return p
		}
	}
	return nil
}

// listsLine reports whether a project has a branch entry for a line.
func listsLine(p *Project, line string) bool {
	for _, bl := range p.Spec.Branches.Lines() {
		if bl.Line == line {
			return true
		}
	}
	return false
}

// pins checks what each pin points at: an Artifact that is a Go module, and not the
// one that pins it, and pins that do not circle back to the Artifact they start from.
func (s *set) pins() {
	pinned := map[string][]string{} // an Artifact to the Go modules it pins
	for _, o := range s.objs {
		a, ok := o.(*Artifact)
		if !ok {
			continue
		}
		r := s.at(o)
		for i, name := range RefList(a, "pins") {
			target, _ := s.index[KindArtifact][name].(*Artifact)
			switch {
			case target == nil:
				continue // refs says so
			case name == a.Name:
				r.Errorf(fmt.Sprintf("refs.pins[%d]", i), "an Artifact cannot pin itself")
			case target.Spec.Kind != ArtifactGoMod:
				r.Errorf(fmt.Sprintf("refs.pins[%d]", i), "Artifact %q is %s, and only a %s Artifact is pinned", name, target.Spec.Kind, ArtifactGoMod)
			default:
				pinned[a.Name] = append(pinned[a.Name], name)
			}
		}
		s.add(r)
	}
	pins := graph.New[string, struct{}]()
	for _, o := range s.objs {
		if a, ok := o.(*Artifact); ok {
			pins.AddNode(a.Name)
			for _, name := range pinned[a.Name] {
				pins.AddEdge(a.Name, name, struct{}{})
			}
		}
	}
	for _, o := range s.objs {
		a, ok := o.(*Artifact)
		if !ok || !slices.Contains(pins.Reachable(a.Name), a.Name) {
			continue
		}
		r := s.at(o)
		r.Errorf("refs.pins", "the pins of %q have a cycle: its pins pin it back", a.Name)
		s.add(r)
	}
}

// pinOverlaps reports a place written for lines that a pin writes it for. A pin
// makes a virtual Holding of the pinned module for each Holding of the pinning
// Artifact, at its files, with the module's own path as the key and for the lines of
// the Holding, so an explicit Holding at one of those places for lines that overlap
// has two writers; so does a second pin. The pin owns the place, and the Holding is
// to be removed or narrowed to the lines no pin covers.
func (s *set) pinOverlaps() {
	type place struct {
		holder, file, key string
		lines             lines.Range
	}
	type virtual struct {
		place
		from   *Holding
		pinner string
		pinned string
	}
	var virt []virtual
	for _, o := range s.objs {
		h, ok := o.(*Holding)
		if !ok || h.Spec.Holds.Kind != HoldsRelease || Ref(h, "artifact") == "" || Ref(h, "project") == "" {
			continue
		}
		a, _ := s.target(h, "artifact").(*Artifact)
		if a == nil {
			continue
		}
		for _, name := range RefList(a, "pins") {
			b, _ := s.index[KindArtifact][name].(*Artifact)
			if b == nil || b.Spec.Kind != ArtifactGoMod || b == a {
				continue
			}
			for _, at := range h.Spec.At {
				virt = append(virt, virtual{place{Ref(h, "project"), at.File, b.Spec.Name, at.Lines.Intersect(h.Spec.Holds.Lines)}, h, a.Name, b.Name})
			}
		}
	}
	if len(virt) == 0 {
		return
	}
	for i, v := range virt {
		for _, w := range virt[:i] {
			if w.holder != v.holder || w.file != v.file || w.key != v.key || w.from == v.from || !w.lines.Overlaps(v.lines) {
				continue
			}
			r := s.at(v.from)
			r.Errorf("refs.artifact", "the pin of Artifact %q on %q makes a virtual Holding at %s, %s for lines that overlap the one Holding %q makes (the pin of %q): the pin owns a place once",
				v.pinner, v.pinned, v.file, v.key, w.from.Name, w.pinner)
			s.add(r)
			break
		}
	}
	for _, o := range s.objs {
		g, ok := o.(*Holding)
		if !ok || Ref(g, "project") == "" {
			continue
		}
		r := s.at(o)
		for i, at := range g.Spec.At {
			mine := place{Ref(g, "project"), at.File, at.Key, at.Lines.Intersect(g.Spec.Holds.Lines)}
			for _, v := range virt {
				if v.from == g || v.holder != mine.holder || v.file != mine.file || v.key != mine.key || !v.lines.Overlaps(mine.lines) {
					continue
				}
				r.Errorf(atPath(i, len(g.Spec.At)), "is the same place (%s, %s) as the virtual Holding of Artifact %q that the pin of Artifact %q makes for Holding %q, for lines that overlap: narrow the lines to the ones no pin covers, or remove it",
					at.File, at.Key, v.pinned, v.pinner, v.from.Name)
				break
			}
		}
		s.add(r)
	}
}

// goBumpHoldings reports an Edit with the strategy goBump, which tidies go.mod
// files, none of whose holdings has a location in the gomod format.
func (s *set) goBumpHoldings() {
	for _, o := range s.objs {
		e, ok := o.(*Edit)
		if !ok || e.Spec.StrategyName() != StrategyGoBump {
			continue
		}
		found, refd := false, 0
		for _, name := range RefList(e, "holding") {
			h, _ := s.index[KindHolding][name].(*Holding)
			if h == nil {
				continue
			}
			refd++
			for _, at := range h.Spec.At {
				found = found || at.Format == FormatGoMod
			}
		}
		if refd > 0 && !found {
			r := s.at(o)
			r.Errorf("refs.holding", "%s tidies go.mod files, and none of these holdings is in the gomod format", StrategyGoBump)
			s.add(r)
		}
	}
}
