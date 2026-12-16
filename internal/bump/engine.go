package bump

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/platform/gomodedit"
	"github.com/rancher/orbs-automation/internal/platform/templates"
)

// ErrNotBuilt is returned by a run that needs a strategy gero names and does not
// have yet.
var ErrNotBuilt = errors.New("strategy declared and not built")

// ErrNoBranches is returned when no consumer branch can be worked out for a
// release: the consumer has none to follow it to.
var ErrNoBranches = errors.New("no consumer branch for the release")

// StrategyInput is what a strategy may use to make its change: where the release
// goes, and which one it is.
type StrategyInput struct {
	Edit     string
	Producer *chain.Project
	Consumer *chain.Project
	Release  Release
	Line     string
	Branch   string
	// Dir is the directory the tree is, for a strategy that runs a program in it.
	Dir string
	// Runner runs a program in a directory, as a step does, so a strategy runs
	// programs the way the steps of an edit do and no other way.
	Runner StepRunner
	// Changes is what the holdings of the edit wrote for this target, before the
	// strategy runs.
	Changes []Change
	// With is the strategy's own values for this target, each rendered over the
	// Edit's context. A value written as a string is a list of one.
	With map[string][]string
}

// Applier is a strategy configured for one edit: the extra change a named rule
// makes after the holdings are written.
type Applier interface {
	Apply(ctx context.Context, dst WritableTree, in StrategyInput) (Result, error)
}

// Strategy is code that claims a name, which an edit's `strategy` says. It is
// defined here and nowhere else.
type Strategy interface {
	Name() string
	// Configure checks the edit's `with` values and returns the Applier they
	// configure. It is where a typo in `with` is found, when the config loads.
	Configure(with map[string][]string) (Applier, error)
}

// Engine knows the routes of the config and each edit's strategy, configured.
// Building it is where the mistakes that depend on a strategy or a format are
// found, which is also what gero doctor needs.
type Engine struct {
	graph        *chain.Graph
	appliers     map[*chain.Edit]Applier             // the strategy of an edit's action
	stepAppliers map[*chain.Edit]map[stepKey]Applier // the strategy steps of an edit, by phase and index
	broken       map[*chain.Edit]bool                // an edit with a strategy that could not be configured
	unusable     map[*chain.Holding]bool             // a holding that cannot be written, or whose edit cannot be built
	files        ReleaseFiles                        // reads a release's files, such as a chart archive; nil when none is given
}

// ReadReleaseFilesWith gives the engine what reads a release's files: a landing
// reads its chart's floor from the chart archive.
func (e *Engine) ReadReleaseFilesWith(files ReleaseFiles) { e.files = files }

// NewEngine builds the engine for a config: it configures the strategy of each
// edit from the registry and checks that every release holding is in a format
// gero can write. It reports every problem it finds, each naming the edit or the
// holding, as one joined error. The engine is returned either way, holding the
// routes that are fine.
func NewEngine(strategies *StrategyRegistry, g *chain.Graph) (*Engine, error) {
	e := &Engine{
		graph: g, appliers: map[*chain.Edit]Applier{}, stepAppliers: map[*chain.Edit]map[stepKey]Applier{},
		broken: map[*chain.Edit]bool{}, unusable: map[*chain.Holding]bool{},
	}
	var errs []error
	seen := map[*chain.Edit]bool{}
	for _, h := range g.Holdings() {
		if h.Kind() != chain.HoldsRelease && h.Kind() != chain.HoldsSeries {
			continue
		}
		for _, at := range h.Locations() {
			if _, built := formats[at.Format]; !built {
				errs = append(errs, fmt.Errorf("%w: Holding %q is in %s, which gero cannot read or write yet", ErrFormatNotBuilt, h.Name(), at.Format))
				e.unusable[h] = true
				break
			}
		}
		for _, ed := range h.Edits() {
			if !seen[ed] {
				seen[ed] = true
				if err := e.configure(strategies, ed); err != nil {
					errs = append(errs, err)
					e.broken[ed] = true
				}
			}
			if e.broken[ed] {
				e.unusable[h] = true
			}
		}
	}
	for _, v := range g.Virtual() {
		if e.unusable[v.PinnedBy()] {
			e.unusable[v] = true // it is written with the Holding it comes from, and with its edits
		}
	}
	return e, errors.Join(errs...)
}

// stepKey is where a step is in an edit: its phase and its position in it.
type stepKey struct {
	phase Phase
	index int
}

// configure looks up each strategy of the edit, its action's and its steps', and
// configures it with its own values, and checks each compute step's rule.
func (e *Engine) configure(strategies *StrategyRegistry, ed *chain.Edit) error {
	var errs []error
	if ed.Strategy() != "" {
		applier, err := configureStrategy(strategies, ed.Strategy(), ed.With())
		if err != nil {
			errs = append(errs, fmt.Errorf("Edit %q: %w", ed.Name(), err))
		} else {
			e.appliers[ed] = applier
		}
	}
	for _, phase := range []struct {
		name  Phase
		steps []chain.Step
	}{{PreEdit, ed.PreEdit()}, {PostEdit, ed.PostEdit()}} {
		for i, st := range phase.steps {
			if st.IsCompute() {
				if err := checkRule(st); err != nil {
					errs = append(errs, fmt.Errorf("Edit %q: %s[%d]: %w", ed.Name(), phase.name, i, err))
				}
				continue
			}
			if !st.IsStrategy() {
				continue
			}
			applier, err := configureStrategy(strategies, st.Strategy, st.With)
			if err != nil {
				errs = append(errs, fmt.Errorf("Edit %q: %s[%d]: %w", ed.Name(), phase.name, i, err))
				continue
			}
			if e.stepAppliers[ed] == nil {
				e.stepAppliers[ed] = map[stepKey]Applier{}
			}
			e.stepAppliers[ed][stepKey{phase.name, i}] = applier
		}
	}
	return errors.Join(errs...)
}

// Values are the names the load and compute steps of a target's edits make, worked
// out from src without writing anything, as a run would make them before its first
// write: what a plan's texts, such as the pull request title, may use.
// Only loads and computes run here: what the steps between them change is not
// seen, so a load reads what the branch holds before the edit.
func (r Route) Values(ctx context.Context, src Tree, t Target, tag, commit string) (map[string]string, error) {
	holdings := r.holdingsOf(t)
	if len(holdings) == 0 {
		return nil, nil
	}
	rel, err := t.releaseOf(r.Producer, r.pull, holdings[0], tag, commit)
	if err != nil {
		return nil, err
	}
	byName := map[string]*chain.Edit{}
	for _, ed := range chain.EditsOf(holdings) {
		byName[ed.Name()] = ed
	}
	subject, err := r.subjectOf(holdings)
	if err != nil {
		return nil, err
	}
	land, err := r.landingOf(ctx, src, t, holdings, tag, commit)
	if err != nil {
		return nil, err
	}
	pre, _ := r.allSteps(t)
	contexts := map[string]map[string]string{} // each edit's context, as a run has it
	out := map[string]string{subjectName: subject}
	if land != nil {
		maps.Copy(out, land.values)
	}
	for _, ref := range pre {
		if !ref.Step.IsLoad() && !ref.Step.IsCompute() {
			continue
		}
		if contexts[ref.Edit] == nil {
			contexts[ref.Edit] = contextOf(rel, subject)
			if land != nil {
				maps.Copy(contexts[ref.Edit], land.values)
			}
		}
		value, _, err := stepValue(ctx, src, t, byName[ref.Edit], ref.Step, contexts[ref.Edit], rel)
		if err != nil {
			return nil, fmt.Errorf("%s[%d] of Edit %q: %w", ref.Phase, ref.Index, ref.Edit, err)
		}
		contexts[ref.Edit][ref.Step.As] = value
		out[ref.Step.As] = value
	}
	return out, nil
}

// subjectName is the name of what a change is called in an Edit's context.
const subjectName = "subject"

// subjectOf is what the change of a target's holdings is called: the subject its
// edits give, or the producer's config name when they give none. Two edits of the
// change that give different ones are an error.
func (r Route) subjectOf(holdings []*chain.Holding) (string, error) {
	subject, from := "", ""
	for _, ed := range chain.EditsOf(holdings) {
		s := ed.Subject()
		switch {
		case s == "":
		case subject == "":
			subject, from = s, ed.Name()
		case s != subject:
			return "", fmt.Errorf("Edits %q and %q of one change give different subjects, %q and %q: give one", from, ed.Name(), subject, s)
		}
	}
	if subject == "" && r.Producer != nil {
		subject = r.Producer.Name()
	}
	return subject, nil
}

// WriteCommit is the title template the edits of a target give the commit of its
// holdings' write, or empty when they give none.
func (r Route) WriteCommit(t Target) (string, error) {
	template, _, err := writeCommitOf(r.holdingsOf(t))
	return template, err
}

// writeCommitOf is the title template the actions of the edits of holdings give
// the commit of their write, and the edit that gives it, whose context renders it.
// Two edits of the change that give different ones are an error: the write is one
// commit.
func writeCommitOf(holdings []*chain.Holding) (template, edit string, err error) {
	for _, ed := range chain.EditsOf(holdings) {
		c := ed.ActionCommitTitle()
		switch {
		case c == "":
		case template == "":
			template, edit = c, ed.Name()
		case c != template:
			return "", "", fmt.Errorf("Edits %q and %q of one change give different commit titles for the write, %q and %q: the write is one commit, so give one", edit, ed.Name(), template, c)
		}
	}
	return template, edit, nil
}

// contextOf is an Edit's context before its first step: the release's variables
// and the subject.
func contextOf(rel Release, subject string) map[string]string {
	vars := releaseVars(rel)
	vars[subjectName] = subject
	return vars
}

// stepValue does a load or a compute step of an edit for a target in tree, with the
// values the edit's context has so far: the value it makes, and for a compute the
// ownVersion holding the value is for. It writes nothing.
func stepValue(ctx context.Context, tree Tree, t Target, ed *chain.Edit, st chain.Step, values map[string]string, rel Release) (string, *chain.Holding, error) {
	if st.IsLoad() {
		h := ed.Holding(st.Load)
		_, text, err := ReadValue(ctx, tree, h, t.Line, t.Branch)
		if err != nil {
			return "", nil, fmt.Errorf("load %s: %w", st.Load, err)
		}
		value, err := LoadedValue(h, text)
		if err != nil {
			return "", nil, fmt.Errorf("load %s: %w", st.Load, err)
		}
		return value, h, nil
	}
	value, err := compute(st, values, rel)
	if err != nil {
		return "", nil, fmt.Errorf("compute %s: %w", st.Compute, err)
	}
	return value, ed.Holding(st.Compute), nil
}

// compute runs a compute step's rule over its inputs, rendered with the values of
// the Edit's context.
func compute(st chain.Step, values map[string]string, rel Release) (string, error) {
	rule, err := RuleNamed(st.Rule)
	if err != nil {
		return "", err
	}
	inputs, err := renderAll(st.Inputs, values)
	if err != nil {
		return "", err
	}
	return rule.Compute(inputs, rel)
}

// renderAll renders each template of a map with the values of an Edit's context.
func renderAll(templatesOf map[string]string, values map[string]string) (map[string]string, error) {
	if templatesOf == nil {
		return nil, nil
	}
	out := make(map[string]string, len(templatesOf))
	for _, key := range slices.Sorted(maps.Keys(templatesOf)) {
		v, err := templates.Render(templatesOf[key], values)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		out[key] = v
	}
	return out, nil
}

// renderRun renders a step's program and arguments with the values of an Edit's
// context.
func renderRun(run []string, values map[string]string) ([]string, error) {
	out := make([]string, len(run))
	for i, arg := range run {
		v, err := templates.Render(arg, values)
		if err != nil {
			return nil, fmt.Errorf("run[%d] %q: %w", i, arg, err)
		}
		out[i] = v
	}
	return out, nil
}

// renderWith renders each item of each of a strategy's values with the values of an
// Edit's context.
func renderWith(with map[string][]string, values map[string]string) (map[string][]string, error) {
	if with == nil {
		return nil, nil
	}
	out := make(map[string][]string, len(with))
	for _, key := range slices.Sorted(maps.Keys(with)) {
		items := make([]string, len(with[key]))
		for i, item := range with[key] {
			v, err := templates.Render(item, values)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", key, err)
			}
			items[i] = v
		}
		out[key] = items
	}
	return out, nil
}

// checkRule checks that a compute step's rule exists and that the step gives it
// the inputs it takes, and no others.
func checkRule(st chain.Step) error {
	rule, err := RuleNamed(st.Rule)
	if err != nil {
		return err
	}
	var errs []error
	for _, name := range rule.Inputs() {
		if _, ok := st.Inputs[name]; !ok {
			errs = append(errs, fmt.Errorf("the rule %s needs %s", rule.Name(), name))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(st.Inputs)) {
		if !slices.Contains(rule.Inputs(), name) {
			errs = append(errs, fmt.Errorf("the rule %s takes no %s: it takes %s", rule.Name(), name, strings.Join(rule.Inputs(), ", ")))
		}
	}
	return errors.Join(errs...)
}

// configureStrategy finds a strategy by its name and configures it.
func configureStrategy(strategies *StrategyRegistry, name string, with map[string][]string) (Applier, error) {
	strategy, err := strategies.Get(name)
	if err != nil {
		return nil, err
	}
	return strategy.Configure(with)
}

// ErrNoEdit is returned for a pulled holding that no Edit follows: nothing writes a
// holding until an Edit says what a write of it takes.
var ErrNoEdit = errors.New("no Edit follows the holding")

// PullRoute is the route that writes holdings of one holder that are brought in line
// from where they hold, and not shipped from a producer's release: a series, and a release
// that the caller chose from the producer's tags (Target.Pulled). A holding that pins
// another Artifact is pulled with its companion, the virtual holding its pin makes, which
// the caller gives a release too (derived from the go.mod of the release the pinning
// holding is written with); the companion follows the Edits of the holding it comes from.
// The holdings may be of several producers, so
// the route has none of its own, and one run writes them all and runs the Edits that
// follow them once. A pulled holding is no route of the chain, and this is the one way
// to run it. It is an error, ErrNoEdit, when no Edit follows a holding, and when a
// holding or its edits cannot be used, or the holdings are not all of one holder.
func (e *Engine) PullRoute(holdings ...*chain.Holding) (Route, error) {
	if len(holdings) == 0 {
		return Route{}, errors.New("no holding to write")
	}
	var producer *chain.Project
	for i, h := range holdings {
		switch {
		case h.Kind() != chain.HoldsSeries && h.Kind() != chain.HoldsRelease:
			return Route{}, fmt.Errorf("Holding %q holds a %s, which is not pulled", h.Name(), h.Kind())
		case h.Holder() != holdings[0].Holder():
			return Route{}, fmt.Errorf("Holding %q is in %s, not %s like %q", h.Name(), h.Holder().Slug(), holdings[0].Holder().Slug(), holdings[0].Name())
		case len(PullEdits(h)) == 0:
			return Route{}, fmt.Errorf("%w: Holding %q is only read until one does", ErrNoEdit, h.Name())
		case e.unusable[h]:
			return Route{}, fmt.Errorf("Holding %q cannot be written: its format or an edit that follows it is not usable", h.Name())
		}
		if i == 0 {
			producer = h.Producer()
		} else if producer != h.Producer() {
			producer = nil
		}
	}
	return Route{Route: chain.Route{Producer: producer, Consumer: holdings[0].Holder(), Holdings: holdings}, engine: e, pull: true}, nil
}

// PullEdits returns the edits that follow a holding for a pull: its own, and for the virtual
// holding a pin makes, those of the holding it comes from, which write it.
func PullEdits(h *chain.Holding) []*chain.Edit {
	if h.Virtual() {
		return h.PinnedBy().Edits()
	}
	return h.Edits()
}

// producerSlug is the repository of the route's producer, and empty for a route of
// holdings of several.
func (r Route) producerSlug() string {
	if r.Producer == nil {
		return ""
	}
	return r.Producer.Slug()
}

// Route is one way out of a producer: the release holdings a consumer has of it, as
// the chain says (chain.Route), and what the engine adds to run them.
type Route struct {
	chain.Route
	// SkipProducerSteps leaves out the steps that run from the producer's repo, for
	// a producer the active team does not own: gero runs nothing out of a repo no
	// team of its own owns. They are reported by SkippedSteps.
	SkipProducerSteps bool
	// GoReleases names the newest patch of a Go minor, for a go.mod that pins no
	// more than go 1.26 (the Edit's {goToolchain}). The caller gives it, as it gives the
	// runner, so the engine reads no host. Nil means no list: such a go.mod is an error.
	GoReleases GoReleases
	engine     *Engine
	pull       bool // a route of PullRoute: its release holdings are written with Target.Pulled
}

// GoReleases is the list of Go releases, as far as the engine needs it.
type GoReleases interface {
	// NewestPatch returns the toolchain of the newest stable patch of a minor given as
	// 1.26, such as go1.26.10.
	NewestPatch(ctx context.Context, minor string) (string, error)
}

// EnvOf is the environment the steps and strategies of the target's edits run in:
// the edits' env values rendered for the target, each variable read from the tree
// only when a value uses it. An entry that renders empty is left out. Two edits that
// set one name to different values are an error.
func (r Route) EnvOf(ctx context.Context, tree Tree, t Target) (map[string]string, error) {
	vars := map[string]string{"line": t.Line, "branch": t.Branch}
	haveToolchain := false
	out, setBy := map[string]string{}, map[string]string{}
	for _, ed := range chain.EditsOf(r.holdingsOf(t)) {
		env := ed.Env()
		for _, name := range slices.Sorted(maps.Keys(env)) {
			uses, err := templates.Placeholders(env[name])
			if err != nil {
				return nil, fmt.Errorf("Edit %q: env %s: %w", ed.Name(), name, err)
			}
			if slices.Contains(uses, "goToolchain") && !haveToolchain {
				if vars["goToolchain"], err = r.goToolchain(ctx, tree); err != nil {
					return nil, fmt.Errorf("Edit %q: env %s: %w", ed.Name(), name, err)
				}
				haveToolchain = true
			}
			value, err := templates.Render(env[name], vars)
			if err != nil {
				return nil, fmt.Errorf("Edit %q: env %s: %w", ed.Name(), name, err)
			}
			if value == "" {
				continue // nothing to say: a variable set to empty is not one left unset
			}
			if prev, ok := out[name]; ok && prev != value {
				return nil, fmt.Errorf("Edits %q and %q set %s to different values for %s: %q and %q", setBy[name], ed.Name(), name, t.Branch, prev, value)
			}
			out[name], setBy[name] = value, ed.Name()
		}
	}
	return out, nil
}

var (
	goPatch      = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)        // 1.26.3
	goPrerelease = regexp.MustCompile(`^[0-9]+\.[0-9]+(rc|beta)[0-9]+$`) // 1.27rc1
	goMinor      = regexp.MustCompile(`^[0-9]+\.[0-9]+$`)                // 1.26
)

// goToolchain is the Go toolchain the tree pins, from the go.mod at its root: the
// toolchain line, else the go line when it names a patch, else the newest patch of
// its minor from the list of releases. It is empty when there is no go.mod or no go
// line, and an error when the file cannot be read or parsed, or a minor has no list
// to find its patch in.
func (r Route) goToolchain(ctx context.Context, tree Tree) (string, error) {
	data, err := tree.ReadFile(ctx, "go.mod")
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", nil
	case err != nil:
		return "", fmt.Errorf("read go.mod: %w", err)
	}
	goVersion, toolchain, err := gomodedit.Directives(data)
	if err != nil {
		return "", err
	}
	switch {
	case toolchain != "" && toolchain != "default":
		return toolchain, nil
	case goPatch.MatchString(goVersion) || goPrerelease.MatchString(goVersion):
		return "go" + goVersion, nil
	case !goMinor.MatchString(goVersion):
		return "", nil // no go line, or one that is not a version
	case r.GoReleases == nil:
		return "", fmt.Errorf("go.mod says go %s with no toolchain line, and there is no list of Go releases to find its patch in: add a toolchain line to it", goVersion)
	}
	newest, err := r.GoReleases.NewestPatch(ctx, goVersion)
	if err != nil {
		return "", fmt.Errorf("go.mod says go %s with no toolchain line, and its newest patch could not be found (%w): add a toolchain line to it", goVersion, err)
	}
	return newest, nil
}

// envAdding runs steps with an environment added to the one each step has, which a
// step's own values win over.
type envAdding struct {
	StepRunner
	env map[string]string
}

func (a envAdding) Run(ctx context.Context, step chain.Step, env StepEnv) error {
	merged := maps.Clone(a.env)
	maps.Copy(merged, env.Env)
	env.Env = merged
	return a.StepRunner.Run(ctx, step, env)
}

// withEnv is the runner with the edits' env added to every run of it, so a strategy
// that runs a program, such as goBump's go mod tidy, runs it in the same environment
// as the steps.
func withEnv(runner StepRunner, env map[string]string) StepRunner {
	if len(env) == 0 || runner == nil {
		return runner
	}
	return envAdding{StepRunner: runner, env: env}
}

// usable is the routes of the chain whose holdings can all be used, as engine routes:
// a holding that cannot be used leaves out the route it is in, and no other.
func (e *Engine) usable(routes []chain.Route) []Route {
	var out []Route
	for _, r := range routes {
		if !slices.ContainsFunc(r.Holdings, func(h *chain.Holding) bool { return e.unusable[h] }) {
			out = append(out, Route{Route: r, engine: e})
		}
	}
	return out
}

// RoutesFrom returns the routes out of a producer, one for each consumer and
// stream, in the order of the holdings, leaving out a route whose holdings or edits are not
// usable.
func (e *Engine) RoutesFrom(producer *chain.Project) []Route {
	return e.usable(producer.RoutesFrom())
}

// RoutesInto returns the routes into a consumer, one for each producer and stream, in the
// order of the holdings.
func (e *Engine) RoutesInto(consumer *chain.Project) []Route {
	return e.usable(consumer.RoutesInto())
}

// holdingsOf is the holdings a target writes: its own, or the route's when it
// names none.
func (r Route) holdingsOf(t Target) []*chain.Holding {
	if len(t.Holdings) > 0 {
		return t.Holdings
	}
	return r.Holdings
}

// changesOf is what the holdings of an edit wrote, in the order the edit lists them.
func changesOf(ed *chain.Edit, written map[*chain.Holding][]Change) []Change {
	var out []Change
	for _, h := range ed.Holdings() {
		out = append(out, written[h]...)
	}
	return out
}

// Target is a branch of the consumer a release goes to, and the holdings written
// there.
type Target struct {
	Branch   string
	Line     string // the Rancher line of the branch, empty for a branch of none
	Holdings []*chain.Holding
	// Pinned is the tag of each virtual Holding among Holdings: the release of the
	// pinned module that the pinning release requires, which the caller derived from
	// its file. The engine reads no host. A virtual Holding with no entry is an error.
	Pinned map[*chain.Holding]string
	// Pulled is the release each release holding of a pull route is written with, which
	// the caller chose from the producer's tags: a route that pulls ships no release of
	// its own. A pulled holding with no entry is an error.
	Pulled map[*chain.Holding]Release
}

// releaseOf is the release a holding of the target holds: the tag of the run for a
// holding of the route, and for a companion, a virtual one of another producer's
// Artifact that follows the route's holding, the tag that was derived for it. A
// virtual holding of the route's own producer is shipped as any other: when lasso is
// shipped, what its pins make in a consumer is written with the tag of the run.
func (t Target) releaseOf(producer *chain.Project, pull bool, h *chain.Holding, tag, commit string) (Release, error) {
	if h.Kind() == chain.HoldsSeries {
		return Release{}, nil // a series holds no release: its value is the stream's series for the line
	}
	if pull {
		rel, ok := t.Pulled[h]
		if !ok {
			return Release{}, fmt.Errorf("Holding %q is pulled and no release was chosen for it", h.Name())
		}
		return rel, nil
	}
	if !h.Virtual() || h.Producer() == producer {
		return ReleaseOf(h, tag, commit)
	}
	pinned, ok := t.Pinned[h]
	if !ok {
		return Release{}, fmt.Errorf("Holding %q is virtual and no release was derived for it", h.Name())
	}
	return ReleaseOf(h, pinned, "")
}

// Companions returns the virtual Holdings that follow the target's holdings: what
// the pins of their Artifacts make in the consumer, for the target's line, each once,
// in the order of the holdings they come from. A run that ships the release also
// writes these, with the releases the pins resolve; the caller gives them to the
// target in Holdings and Pinned.
func (r Route) Companions(t Target) []*chain.Holding {
	var out []*chain.Holding
	for _, h := range r.holdingsOf(t) {
		for _, v := range h.Pinned() {
			if (t.Line == "" || v.AppliesTo(t.Line)) && !slices.Contains(out, v) {
				out = append(out, v)
			}
		}
	}
	return out
}

// TargetsFor returns the targets a release goes to, in order. line is the
// producer's line the release is in, or empty when it is in none. A producer whose
// stream is universal sends it to every release branch of the consumer, narrowed
// to a holding's stage; one with lines sends it to the branch of its line.
func (r Route) TargetsFor(line string) ([]Target, error) {
	var targets []Target
	add := func(branch string, h *chain.Holding) {
		i := slices.IndexFunc(targets, func(t Target) bool { return t.Branch == branch })
		if i < 0 {
			targets = append(targets, Target{Branch: branch, Line: r.Consumer.LineOfBranch(branch)})
			i = len(targets) - 1
		}
		targets[i].Holdings = append(targets[i].Holdings, h)
	}
	noLine := false
	for _, h := range r.Holdings {
		stage := h.Stage()
		if h.Artifact().Stream().Universal() {
			for _, branch := range r.Consumer.BranchesOfStage(stage) {
				if l := r.Consumer.LineOfBranch(branch); l == "" || h.AppliesTo(l) {
					add(branch, h)
				}
			}
			continue
		}
		if line == "" {
			noLine = true
			continue
		}
		if !h.AppliesTo(line) {
			continue
		}
		if branch, ok := r.Consumer.BranchOfLine(line, stage); ok {
			add(branch, h)
		}
	}
	if len(targets) > 0 {
		return targets, nil
	}
	if noLine {
		return nil, fmt.Errorf("%w: the release is in none of the release lines of %s, so there is no branch to follow it to",
			ErrNoBranches, r.producerSlug())
	}
	if line != "" {
		return nil, fmt.Errorf("%w: %s has no branch for the release line %s, which the release is in", ErrNoBranches, r.Consumer.Slug(), line)
	}
	return nil, fmt.Errorf("%w: %s has no release branches", ErrNoBranches, r.Consumer.Slug())
}

// Phase is where in the lifecycle a step runs.
type Phase string

// The phases, in the order they run around the write.
const (
	PreEdit  Phase = "preEdit"
	PostEdit Phase = "postEdit"
)

// StepEnv is what a step runs with: the directory of the clone, and the
// environment the engine builds for it.
type StepEnv struct {
	Dir string
	Env map[string]string
}

// StepRunner runs one step. The engine decides which steps run and in what order;
// a runner owns how.
type StepRunner interface {
	Run(ctx context.Context, step chain.Step, env StepEnv) error
}

// StepRef is a step with the phase, the edit and the position it has.
type StepRef struct {
	Phase Phase
	Edit  string
	Index int
	Step  chain.Step
}

// Unit is the unit the step is when it has run, with what it changed: a program's
// step, or a strategy's.
func (ref StepRef) Unit(changes []Change) Unit {
	if ref.Step.IsStrategy() {
		return Unit{Kind: UnitStrategy, Phase: ref.Phase, Edit: ref.Edit, Strategy: ref.Step.Strategy, Index: ref.Index, Changes: changes, JoinNext: ref.Step.JoinNext}
	}
	return Unit{Kind: UnitStep, Phase: ref.Phase, Edit: ref.Edit, Index: ref.Index, Run: ref.Step.Run, JoinNext: ref.Step.JoinNext}
}

// Steps returns the steps that run for a target and do something a plan names, in
// the order they run: the edits' pre-edit programs and strategies before the write
// and their post-edit steps after it. A load or a compute step changes no file, so
// it is not among them. Only steps whose range holds the target's line run; a
// branch in no line gets every step that has no range. A route that skips the
// producer's steps leaves out the ones that run from the producer's repo
// (SkippedSteps).
func (r Route) Steps(t Target) (pre, post []StepRef) {
	pre, post = r.allSteps(t)
	return slices.DeleteFunc(pre, func(ref StepRef) bool { return ref.Step.IsLoad() || ref.Step.IsCompute() }), post
}

// allSteps is every step that runs for a target, loads and computes among them, in
// the order they run, by phase.
func (r Route) allSteps(t Target) (pre, post []StepRef) {
	ran, _ := r.split(t)
	for _, ref := range ran {
		if ref.Phase == PreEdit {
			pre = append(pre, ref)
		} else {
			post = append(post, ref)
		}
	}
	return pre, post
}

// SkippedSteps returns the steps Steps leaves out of the run for a target because
// they run from the producer's repo and the route skips those, in the order they
// would have run: the pre-edit steps, then the post-edit steps.
func (r Route) SkippedSteps(t Target) []StepRef {
	_, skipped := r.split(t)
	return skipped
}

// split is the steps of a target that apply to its line, divided into the ones that
// run and the ones the route skips, each in the order the steps would run: every
// pre-edit step of the edits, then every post-edit step.
func (r Route) split(t Target) (ran, skipped []StepRef) {
	var pre, post []StepRef
	collect := func(phase Phase, name string, steps []chain.Step) []StepRef {
		var out []StepRef
		for i, st := range steps {
			if st.AppliesTo(t.Line) {
				out = append(out, StepRef{Phase: phase, Edit: name, Index: i, Step: st})
			}
		}
		return out
	}
	for _, ed := range chain.EditsOf(r.holdingsOf(t)) {
		pre = append(pre, collect(PreEdit, ed.Name(), ed.PreEdit())...)
		post = append(post, collect(PostEdit, ed.Name(), ed.PostEdit())...)
	}
	for _, ref := range append(pre, post...) {
		if r.SkipProducerSteps && ref.Step.FromProducer() {
			skipped = append(skipped, ref)
		} else {
			ran = append(ran, ref)
		}
	}
	return ran, skipped
}

// StepError is a step that failed, naming where it was.
type StepError struct {
	Phase Phase
	Edit  string
	Index int
	Run   []string
	Err   error
}

func (e *StepError) Error() string {
	return fmt.Sprintf("%s[%d] of Edit %q: %s: %v", e.Phase, e.Index, e.Edit, strings.Join(e.Run, " "), e.Err)
}

func (e *StepError) Unwrap() error { return e.Err }

// UnitKind says what a Unit is.
type UnitKind string

// The kinds of unit.
const (
	UnitStep     UnitKind = "step"
	UnitEdit     UnitKind = "edit" // the action: the holdings written, and the strategies of the edits' actions
	UnitStrategy UnitKind = "strategy"
)

// Unit is one piece of the lifecycle that may leave changes behind.
type Unit struct {
	Kind     UnitKind
	Phase    Phase    // for a step: where it runs
	Edit     string   // for a step or a strategy: the edit it is of
	Strategy string   // for a strategy: its name
	Index    int      // for a step: its position in that edit's list
	Run      []string // for a step: its command
	Changes  []Change // for the write and a strategy: what it changed
	// Title is the commit's title the config gives, rendered over the Edit's
	// context, in place of the one gero makes; empty when it gives none.
	Title string
	// JoinNext says the step makes no commit: what it changed goes into the next
	// commit made.
	JoinNext bool
}

// WithTitle is a commit message with its first line replaced by title, and the
// rest of it kept. An empty title leaves the message as it is.
func WithTitle(message, title string) string {
	if title == "" {
		return message
	}
	if i := strings.IndexByte(message, '\n'); i >= 0 {
		return title + message[i:]
	}
	return title
}

// renderTitle renders a commit's title template with the values of an Edit's
// context; an empty template is no title.
func renderTitle(template string, values map[string]string) (string, error) {
	if template == "" {
		return "", nil
	}
	title, err := templates.Render(template, values)
	if err != nil {
		return "", fmt.Errorf("commit %q: %w", template, err)
	}
	return title, nil
}

// Checkpoint is called after each unit has finished, so the caller can act on
// what it left behind, such as committing it. An error stops the run.
type Checkpoint func(ctx context.Context, u Unit) error

// Ready says whether the route can be run: nothing it needs is declared and not
// built.
func (r Route) Ready() error { return r.readyFor(r.Holdings) }

func (r Route) readyFor(holdings []*chain.Holding) error {
	for _, ed := range chain.EditsOf(holdings) {
		for _, phase := range []struct {
			name  Phase
			steps []chain.Step
		}{{PreEdit, ed.PreEdit()}, {PostEdit, ed.PostEdit()}} {
			for i := range phase.steps {
				if nb, ok := r.engine.stepAppliers[ed][stepKey{phase.name, i}].(notBuilt); ok {
					return fmt.Errorf("Edit %q: %s[%d]: %w", ed.Name(), phase.name, i, nb.NotBuilt())
				}
			}
		}
		if nb, ok := r.engine.appliers[ed].(notBuilt); ok {
			return fmt.Errorf("Edit %q: %w", ed.Name(), nb.NotBuilt())
		}
	}
	return nil
}

// HoldingCheck is what one holding of a target holds.
type HoldingCheck struct {
	Holding *chain.Holding
	Check
}

// Check reads what each holding of the target holds in src and how it compares
// with the release of tag. It never writes.
func (r Route) Check(ctx context.Context, src Tree, t Target, tag, commit string) ([]HoldingCheck, error) {
	var out []HoldingCheck
	for _, h := range r.holdingsOf(t) {
		rel, err := t.releaseOf(r.Producer, r.pull, h, tag, commit)
		if err != nil {
			return nil, err
		}
		chk, err := CheckHolding(ctx, src, h, t.Line, t.Branch, rel)
		if err != nil {
			return nil, fmt.Errorf("Holding %q: %w", h.Name(), err)
		}
		out = append(out, HoldingCheck{Holding: h, Check: chk})
	}
	return out, nil
}

// Run runs the lifecycle of the target in dir: the pre-edit steps (programs and
// strategies, in the order written), the action (the write of each holding, then
// the strategies of the edits' actions, one unit), then the post-edit steps, calling after (when it is not nil) once
// each has finished. A program step that fails stops the run, as a *StepError; if
// it is a post-edit step the write has been made, and Result says what changed. A
// strategy that is declared and not built stops the run before anything is done.
func (r Route) Run(ctx context.Context, tree WritableTree, runner StepRunner, t Target, tag, commit, dir string, after Checkpoint) (Result, error) {
	holdings := r.holdingsOf(t)
	if err := r.readyFor(holdings); err != nil {
		return Result{}, err
	}
	pre, post := r.allSteps(t)
	var pattern string // the tag pattern of the stream the holdings' artifacts come from
	if len(holdings) > 0 {
		pattern = tagPatternOf(holdings[0])
	}
	edits, err := r.EnvOf(ctx, tree, t) // before anything is written: a toolchain it cannot name stops the run
	if err != nil {
		return Result{}, err
	}
	env := StepEnv{Dir: dir, Env: map[string]string{}}
	maps.Copy(env.Env, edits)
	maps.Copy(env.Env, map[string]string{
		"GERO_TAG": tag, "GERO_VERSION": newRelease(tag, pattern, "", "").Version, "GERO_TARGET_BRANCH": t.Branch,
		"GERO_SOURCE_REPO": r.producerSlug(),
	})
	checkpoint := func(u Unit) error {
		if after == nil {
			return nil
		}
		return after(ctx, u)
	}
	var res Result
	byName := map[string]*chain.Edit{}
	for _, ed := range chain.EditsOf(holdings) {
		byName[ed.Name()] = ed
	}
	var rel Release // the release, with the variables of the first holding's artifact
	if len(holdings) > 0 {
		if rel, err = t.releaseOf(r.Producer, r.pull, holdings[0], tag, commit); err != nil {
			return Result{}, err
		}
	}
	subject, err := r.subjectOf(holdings)
	if err != nil {
		return Result{}, err
	}
	writeTitle, writeEdit, err := writeCommitOf(holdings) // before anything runs: two titles for the write stop it
	if err != nil {
		return Result{}, err
	}
	land, err := r.landingOf(ctx, tree, t, holdings, tag, commit) // read before anything is written
	if err != nil {
		return Result{}, err
	}
	values := map[string]map[string]string{} // each edit's context: the release's variables, the subject, the landing's names and what its steps made
	valuesOf := func(edit string) map[string]string {
		if values[edit] == nil {
			values[edit] = contextOf(rel, subject)
			if land != nil {
				maps.Copy(values[edit], land.values)
			}
		}
		return values[edit]
	}
	computed := map[*chain.Holding]string{} // the value each ownVersion holding is written with
	step := func(ref StepRef) error {
		where := fmt.Sprintf("%s[%d] of Edit %q", ref.Phase, ref.Index, ref.Edit)
		ed := byName[ref.Edit]
		switch {
		case ref.Step.IsLoad() || ref.Step.IsCompute():
			value, h, err := stepValue(ctx, tree, t, ed, ref.Step, valuesOf(ref.Edit), rel)
			if err != nil {
				return fmt.Errorf("%s: %w", where, err)
			}
			valuesOf(ref.Edit)[ref.Step.As] = value
			if ref.Step.IsCompute() {
				computed[h] = value
			}
			return nil
		case ref.Step.IsStrategy():
			with, err := renderWith(ref.Step.With, valuesOf(ref.Edit))
			if err != nil {
				return fmt.Errorf("%s: %s: %w", where, ref.Step, err)
			}
			got, err := r.engine.stepAppliers[ed][stepKey{ref.Phase, ref.Index}].Apply(ctx, tree, StrategyInput{
				Edit: ref.Edit, Producer: r.Producer, Consumer: r.Consumer,
				Release: newRelease(tag, pattern, r.producerSlug(), commit),
				Line:    t.Line, Branch: t.Branch, Dir: dir, Runner: withEnv(runner, edits), With: with,
			})
			if err != nil {
				return fmt.Errorf("%s: %s: %w", where, ref.Step, err)
			}
			res.Changed = res.Changed || got.Changed
			res.Changes = append(res.Changes, got.Changes...)
			u := ref.Unit(got.Changes)
			if u.Title, err = renderTitle(ref.Step.CommitTitle, valuesOf(ref.Edit)); err != nil {
				return fmt.Errorf("%s: %w", where, err)
			}
			return checkpoint(u)
		}
		run, err := renderRun(ref.Step.Run, valuesOf(ref.Edit))
		if err != nil {
			return fmt.Errorf("%s: %w", where, err)
		}
		st := ref.Step
		st.Run = run
		if err := runner.Run(ctx, st, env); err != nil {
			return &StepError{Phase: ref.Phase, Edit: ref.Edit, Index: ref.Index, Run: run, Err: err}
		}
		u := StepRef{Phase: ref.Phase, Edit: ref.Edit, Index: ref.Index, Step: st}.Unit(nil)
		if u.Title, err = renderTitle(ref.Step.CommitTitle, valuesOf(ref.Edit)); err != nil {
			return fmt.Errorf("%s: %w", where, err)
		}
		return checkpoint(u)
	}
	for _, ref := range pre {
		if err := step(ref); err != nil {
			return res, err
		}
	}
	var wrote []Change                       // what the holdings wrote
	written := map[*chain.Holding][]Change{} // what each holding wrote
	for _, h := range holdings {
		rel, err := t.releaseOf(r.Producer, r.pull, h, tag, commit)
		if err != nil {
			return res, err
		}
		got, err := ApplyHolding(ctx, tree, h, t.Line, t.Branch, rel)
		if err != nil {
			return res, fmt.Errorf("Holding %q: %w", h.Name(), err)
		}
		res.Changed = res.Changed || got.Changed
		res.Changes = append(res.Changes, got.Changes...)
		wrote = append(wrote, got.Changes...)
		written[h] = got.Changes
	}
	if land != nil { // the landing's base, at the intake, with its holding's write
		got, err := applyPlaces(ctx, tree, land.holding, []Place{land.base}, []string{land.values[nameChartBase]})
		if err != nil {
			return res, fmt.Errorf("the landing of Holding %q: %w", land.holding.Name(), err)
		}
		res.Changed = res.Changed || got.Changed
		res.Changes = append(res.Changes, got.Changes...)
		wrote = append(wrote, got.Changes...)
		written[land.holding] = append(written[land.holding], got.Changes...)
	}
	for _, ed := range chain.EditsOf(holdings) {
		for _, h := range ed.Holdings() {
			value, ok := computed[h]
			if !ok {
				continue
			}
			got, err := ApplyValue(ctx, tree, h, t.Line, t.Branch, value)
			if err != nil {
				return res, fmt.Errorf("Holding %q: %w", h.Name(), err)
			}
			res.Changed = res.Changed || got.Changed
			res.Changes = append(res.Changes, got.Changes...)
			wrote = append(wrote, got.Changes...)
			written[h] = got.Changes
		}
	}
	for _, ed := range chain.EditsOf(holdings) { // each action's strategy adds to the write, in its commit
		applier := r.engine.appliers[ed]
		if applier == nil {
			continue
		}
		with, err := renderWith(ed.With(), valuesOf(ed.Name()))
		if err != nil {
			return res, fmt.Errorf("Edit %q: %s: %w", ed.Name(), ed.Strategy(), err)
		}
		got, err := applier.Apply(ctx, tree, StrategyInput{
			Edit: ed.Name(), Producer: r.Producer, Consumer: r.Consumer,
			Release: newRelease(tag, tagPatternOf(holdings[0]), r.producerSlug(), commit),
			Line:    t.Line, Branch: t.Branch,
			Dir: dir, Runner: withEnv(runner, edits), Changes: changesOf(ed, written), With: with,
		})
		if err != nil {
			return res, fmt.Errorf("Edit %q: %w", ed.Name(), err)
		}
		res.Changed = res.Changed || got.Changed
		res.Changes = append(res.Changes, got.Changes...)
		wrote = append(wrote, got.Changes...)
	}
	title, err := renderTitle(writeTitle, valuesOf(writeEdit))
	if err != nil {
		return res, fmt.Errorf("Edit %q: the action: %w", writeEdit, err)
	}
	if err := checkpoint(Unit{Kind: UnitEdit, Changes: wrote, Title: title}); err != nil {
		return res, err
	}
	for _, ref := range post {
		if err := step(ref); err != nil {
			return res, err
		}
	}
	return res, nil
}

// TargetsOn returns the targets of a line of the consumer, in order: for each
// holding that applies to the line, the consumer's branch of the line for the
// holding's stage. It is how a run to named lines of the consumer finds its
// branches. It is an error when no holding of the route has a branch for the line.
func (r Route) TargetsOn(line string) ([]Target, error) {
	targets := r.targetsOnLine(line, r.Holdings)
	if len(targets) == 0 {
		return nil, fmt.Errorf("%w: %s has no branch for the release line %s that a holding of %s is for", ErrNoBranches, r.Consumer.Slug(), line, r.producerSlug())
	}
	return targets, nil
}

// targetsOnLine groups the holdings that apply to the consumer's line by the
// branch each is on for its stage.
func (r Route) targetsOnLine(line string, holdings []*chain.Holding) []Target {
	var targets []Target
	for _, h := range holdings {
		if !h.AppliesTo(line) {
			continue
		}
		branch, ok := r.Consumer.BranchOfLine(line, h.Stage())
		if !ok {
			continue
		}
		i := slices.IndexFunc(targets, func(t Target) bool { return t.Branch == branch })
		if i < 0 {
			targets = append(targets, Target{Branch: branch, Line: r.Consumer.LineOfBranch(branch)})
			i = len(targets) - 1
		}
		targets[i].Holdings = append(targets[i].Holdings, h)
	}
	return targets
}
