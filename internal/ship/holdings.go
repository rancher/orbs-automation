package ship

import (
	"context"
	"fmt"
	"strings"

	"github.com/rancher/orbs-automation/internal/bump"
	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/tagscheme"
	"github.com/rancher/orbs-automation/internal/wanted"
)

// ConsumerHoldings is what one consumer of a project holds of its releases, branch
// by branch: the read half of a bump, with nothing written and nothing proposed.
// It is what gero repo status shows of who has picked a release up.
type ConsumerHoldings struct {
	Consumer string `json:"consumer"` // the repository, owner/name
	Name     string `json:"name"`     // its config name
	// Stream is the stream of the producer whose releases this is: a consumer that
	// holds artifacts of several streams has an entry for each.
	Stream string `json:"stream,omitempty"`
	// Error is why this consumer could not be traced at all: its branches could not
	// be read, or no branch or release could be worked out. The other consumers are
	// traced all the same.
	Error   string    `json:"error,omitempty"`
	Targets []Holding `json:"targets,omitempty"`
}

// Holding is one consumer branch that releases of the project go to, and what each
// holding written there holds.
//
// TODO(release-state): two things gero repo status cannot say yet, both in
// docs/specs/REPO_STATUS.md under Not built yet.
//
//  1. How many releases the branch is behind. Verdict says only newer, same or
//     older. Count the producer's tags in the line's series that are newer than the
//     version held (the version is in Current, which the holding reads as the
//     value, so it needs the engine to hand back the version it found, as
//     Check.Relation already compares them), using the tags resolveRoute has read
//     (resolution.tags) and semver.InSeries. The per-series index to build once a
//     second caller needs it belongs in internal/tagscheme (see the TODO on
//     git.LatestReleases).
//  2. The open PR that bumps the branch, so "behind" can say a bump is proposed.
//     gero ship finds it with pulls.Service (OpenForBase and OpenForHead) and the
//     marker (proposal.ParseMarker, proposal.DecidePublish); reuse those, as a tier of
//     its own behind a flag, since it costs a request for each branch and needs
//     the token a private repository needs.
type Holding struct {
	// Line is the Rancher line of the consumer's branch, "" when it is in none.
	Line   string `json:"line,omitempty"`
	Branch string `json:"branch"`
	Head   string `json:"head,omitempty"` // the commit at the head of the branch on the host
	// Error is why the branch could not be read: it is not on the host.
	Error string `json:"error,omitempty"`
	// Held is what each holding of the branch holds, in the order the config reads
	// them.
	Held []HeldValue `json:"held,omitempty"`
}

// HeldValue is what one holding holds in a branch.
type HeldValue struct {
	Name string `json:"name"` // the holding
	File string `json:"file,omitempty"`
	// Current is what the branch holds now, as the holding reads it.
	Current string `json:"current,omitempty"`
	// Stage is the stage of the release the branch holds, for a producer whose tags
	// carry one (dev or stable), and empty otherwise.
	Stage string `json:"stage,omitempty"`
	// Stable is how that stands against the latest stable release that goes to the
	// branch, and Newest against the newest release of any kind, which is the same
	// release when no prerelease is newer.
	Stable *Verdict `json:"stable,omitempty"`
	Newest *Verdict `json:"newest,omitempty"`
	// Error is why the holding could not be read: its file is not in the branch, or
	// it holds no value at its place.
	Error string `json:"error,omitempty"`
	// Locations is each place the holding is read, for a holding with more than one.
	Locations []HeldLocation `json:"locations,omitempty"`
	// Differ says the locations hold different values, which the rule
	// locations-differ names. DifferReason is why the holding's document says that
	// is expected, when it acknowledges it.
	Differ       bool   `json:"differ,omitempty"`
	DifferReason string `json:"differReason,omitempty"`
	// Pin is set for the virtual holding a pin makes: it is read against what the holding
	// that pins it requires, and not against the latest release of its own stream.
	Pin *Pin `json:"pin,omitempty"`
}

// Pin is how a virtual holding stands against the release the pinning holding requires
// of it (lasso, for wrangler's go.mod): a floor, so what is held is right when it is at
// least that.
type Pin struct {
	Pinner string `json:"pinner"` // the holding that pins it
	// Held is the floor the release the pinning holding holds now puts on it: whether the
	// branch is consistent as it stands. Wanted is the floor of the release the pinning
	// holding would be brought to, which is what repo sync writes.
	Held   *PinFloor `json:"held,omitempty"`
	Wanted *PinFloor `json:"wanted,omitempty"`
}

// PinFloor is one floor a pin puts on a virtual holding, and how the holding stands against it.
type PinFloor struct {
	RequiredBy string   `json:"requiredBy"` // the pinning release whose file says so, such as acme/wr v1.7.4
	Verdict    *Verdict `json:"verdict,omitempty"`
	// Error is why no floor could be worked out: the pinner holds no release of its stream,
	// or the release requires a version no release has.
	Error string `json:"error,omitempty"`
}

// HeldLocation is what one location of a holding holds in a branch.
type HeldLocation struct {
	File    string `json:"file"`
	Current string `json:"current"`
}

// Verdict is how what a branch holds stands against one release.
type Verdict struct {
	Tag      string        `json:"tag"`  // the release
	Want     string        `json:"want"` // what the branch would hold for it
	UpToDate bool          `json:"upToDate"`
	Relation bump.Relation `json:"relation"` // the release against what is held: newer means the branch is behind
}

// Holdings traces every consumer of producer: for each route out of it, the
// consumer's branches that its releases go to and what each holding holds, against
// the latest stable release and the newest of any kind. It uses the pieces a run
// of ship does, so the branches and the release of each are the ones ship would
// pick, and a consumer's file is read once for each branch. A consumer that cannot
// be traced has its Error set and does not stop the others. A producer that ships
// nowhere has none.
func Holdings(ctx context.Context, ws Reader, producer *chain.Project) ([]ConsumerHoldings, error) {
	engine, engineErr := ws.Bump()
	if engine == nil {
		return nil, engineErr
	}
	routes := engine.RoutesFrom(producer)
	if len(routes) == 0 {
		return nil, engineErr // a holding or an edit that is not usable says why there is none
	}
	out := make([]ConsumerHoldings, len(routes))
	for i, route := range routes {
		out[i] = holdRoute(ctx, ws, route)
	}
	return out, nil
}

// holdRoute traces one route: what the consumer holds on each branch the
// producer's releases go to.
func holdRoute(ctx context.Context, ws Reader, route bump.Route) ConsumerHoldings {
	out := ConsumerHoldings{Consumer: route.Consumer.Slug(), Name: route.Consumer.Name(), Stream: route.Stream.Name()}
	res, err := resolveRoute(ctx, ws, route)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	stable, err := res.specs(Input{})
	if err != nil {
		out.Error = err.Error()
		return out
	}
	newestBy := map[string]Release{}
	var order []spec // the branches shown: the newest release of any kind reaches every one a stable does
	if newest, err := res.specs(Input{Prerelease: true}); err == nil {
		for _, sp := range newest.specs {
			newestBy[sp.branch()] = sp.release
		}
		order = newest.specs
	}
	stableBy := map[string]spec{}
	for _, sp := range stable.specs {
		stableBy[sp.branch()] = sp
	}
	for _, sp := range order {
		if _, ok := stableBy[sp.branch()]; !ok {
			stableBy[sp.branch()] = spec{target: sp.target} // a line with only a prerelease: nothing stable to compare with
		}
	}
	if len(order) == 0 {
		order = stable.specs
	}
	for _, sp := range order {
		out.Targets = append(out.Targets, res.holding(ctx, ws, stableBy[sp.branch()], newestBy[sp.branch()]))
	}
	return out
}

// holding reads one consumer branch once and says how what it holds stands against
// the release that goes to it and the newest one (zero when there is none). The spec's
// release is zero for a line that has only a prerelease: it has no stable one.
func (r resolution) holding(ctx context.Context, ws Reader, sp spec, newest Release) Holding {
	h := Holding{Branch: sp.branch(), Line: sp.target.Line}
	target, tree, err := r.head(ws, sp.branch())
	if err != nil {
		h.Error = err.Error()
		return h
	}
	h.Head = target.Commit
	tree = &memoTree{Tree: tree}
	for _, held := range sp.target.Holdings {
		h.Held = append(h.Held, r.heldValue(ctx, tree, sp, held, newest))
	}
	return h
}

// heldValue reads one holding of a branch and says how it stands against the
// release that goes to the branch and the newest.
func (r resolution) heldValue(ctx context.Context, tree bump.Tree, sp spec, held *chain.Holding, newest Release) HeldValue {
	v := HeldValue{Name: held.Name()}
	one := bump.Target{Branch: sp.branch(), Line: sp.target.Line, Holdings: []*chain.Holding{held}}
	read := sp.release // what the branch is read against: the newest when no stable release exists
	if read.Tag == "" {
		read = newest
	}
	chk, err := r.route.Check(ctx, tree, one, read.Tag, read.Commit)
	if err != nil {
		v.Error = fmt.Sprintf("read %s of %s: %v", sp.branch(), r.route.Consumer.Slug(), err)
		return v
	}
	c := chk[0]
	if c.Absent {
		v.Error = "no file of the pinning holding requires the module, so it holds nothing"
		return v
	}
	v.File, v.Current = c.Locations[0].Place.File, c.Current
	if len(c.Locations) > 1 {
		for _, loc := range c.Locations {
			v.Locations = append(v.Locations, HeldLocation{File: loc.Place.File, Current: loc.Current})
		}
		if v.Differ = c.Differ(); v.Differ {
			v.DifferReason, _ = held.Acknowledgement(chain.RuleLocationsDiffer, sp.target.Line)
		}
	}
	if held.Virtual() {
		// the virtual holding a pin makes is a floor of what the pinning holding requires, and
		// the latest release of its own stream says nothing of it
		v.Pin = r.pinOf(ctx, tree, sp, held)
		return v
	}
	v.Stage = r.scheme.Stage(heldTag(c.Current))
	if sp.release.Tag != "" {
		v.Stable = verdict(r.scheme, sp.release, c.Check)
	}
	switch {
	case newest.Tag == "":
	case sp.release.Tag == "":
		v.Newest = verdict(r.scheme, newest, c.Check)
	case newest.Tag == sp.release.Tag:
		same := *v.Stable
		v.Newest = &same
	default:
		if chkNewest, err := r.route.Check(ctx, tree, one, newest.Tag, newest.Commit); err == nil {
			v.Newest = verdict(r.scheme, newest, chkNewest[0].Check)
		}
	}
	return v
}

// pinOf reads the virtual holding v of a branch against the two floors its pinning holding
// puts on it: what the release the branch holds of the pinner requires, and what the release
// the pinner is brought to requires.
func (r resolution) pinOf(ctx context.Context, tree bump.Tree, sp spec, v *chain.Holding) *Pin {
	pinner := v.PinnedBy()
	line, branch := sp.target.Line, sp.branch()
	pin := &Pin{Pinner: pinner.Name()}
	pin.Wanted = r.floorOf(ctx, tree, sp, v, r.wanted.For(ctx, v, line))
	if cur, err := bump.CheckHolding(ctx, tree, pinner, line, branch, bump.Release{}); err == nil && !cur.Absent {
		pin.Held = r.floorOf(ctx, tree, sp, v, r.wanted.Required(ctx, v, cur.Current, line, branch))
	}
	return pin
}

// floorOf is how a virtual holding of a branch stands against the release a pin requires of it.
func (r resolution) floorOf(ctx context.Context, tree bump.Tree, sp spec, v *chain.Holding, w wanted.Want) *PinFloor {
	floor := &PinFloor{RequiredBy: w.RequiredBy}
	if w.Err != nil {
		floor.Error = w.Err.Error()
		return floor
	}
	chk, err := bump.CheckHolding(ctx, tree, v, sp.target.Line, sp.branch(), w.Release)
	if err != nil {
		floor.Error = err.Error()
		return floor
	}
	floor.Verdict = verdict(r.scheme, Release{Tag: w.Release.Tag}, chk)
	return floor
}

// verdict is the check's answer for a release. When the holding could not order
// the value it read against the release, as it cannot for a tag that is no
// version, the producer's tag scheme does: the tag inside the value against the
// release's own.
func verdict(scheme tagscheme.Scheme, rel Release, chk bump.Check) *Verdict {
	v := &Verdict{Tag: rel.Tag, Want: chk.Want, UpToDate: chk.UpToDate, Relation: chk.Relation}
	held := heldTag(chk.Current)
	if v.Relation == bump.RelationUnknown && scheme.Valid(held) && scheme.Valid(rel.Tag) {
		switch c := scheme.Compare(rel.Tag, held); {
		case c > 0:
			v.Relation = bump.RelationNewer
		case c < 0:
			v.Relation = bump.RelationOlder
		default:
			v.Relation = bump.RelationSame
		}
	}
	return v
}

// heldTag is the tag in a value a holding read: what follows the last colon of an
// image reference such as rancher/rancher-assets:v2.16-20261030T1111Z-dev, or the
// whole value when it has none.
func heldTag(value string) string {
	if i := strings.LastIndex(value, ":"); i >= 0 {
		return value[i+1:]
	}
	return value
}

// memoTree reads each file of a tree once, so a branch can be compared with
// several releases for the price of one request.
type memoTree struct {
	bump.Tree
	files map[string]memoFile
}

type memoFile struct {
	data []byte
	err  error
}

func (m *memoTree) ReadFile(ctx context.Context, path string) ([]byte, error) {
	if f, ok := m.files[path]; ok {
		return f.data, f.err
	}
	data, err := m.Tree.ReadFile(ctx, path)
	if m.files == nil {
		m.files = map[string]memoFile{}
	}
	m.files[path] = memoFile{data, err}
	return data, err
}

// SourceHoldings is what a project takes from one project that ships to it: the
// same read as ConsumerHoldings, seen from the consumer's end.
type SourceHoldings struct {
	Producer string `json:"producer"` // the repository, owner/name
	Name     string `json:"name"`     // its config name
	// Stream is the stream of the source whose releases this is, as for
	// ConsumerHoldings.
	Stream string `json:"stream,omitempty"`
	// Error is why the source could not be traced, as for ConsumerHoldings.
	Error   string    `json:"error,omitempty"`
	Targets []Holding `json:"targets,omitempty"`
}

// Sources traces what the consumer takes: for each project that ships to it, the
// consumer's own branches that its releases go to, and what each holding holds
// against the source's latest stable release and its newest. Only this consumer is
// read, and not the others the source also ships to. A source that cannot be traced
// has its Error set and does not stop the others. A project nothing ships to has
// none.
func Sources(ctx context.Context, ws Reader, consumer *chain.Project) ([]SourceHoldings, error) {
	engine, engineErr := ws.Bump()
	if engine == nil {
		return nil, engineErr
	}
	routes := engine.RoutesInto(consumer)
	if len(routes) == 0 {
		return nil, engineErr
	}
	out := make([]SourceHoldings, len(routes))
	for i, route := range routes {
		held := holdRoute(ctx, ws, route)
		out[i] = SourceHoldings{Producer: route.Producer.Slug(), Name: route.Producer.Name(), Stream: held.Stream, Error: held.Error, Targets: held.Targets}
	}
	return out, nil
}
