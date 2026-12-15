package ship

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/rancher/orbs-automation/internal/cli/proposer"
	"github.com/rancher/orbs-automation/internal/platform/git"
	"github.com/rancher/orbs-automation/internal/platform/github/pulls"
	"github.com/rancher/orbs-automation/internal/proposal"
	"github.com/rancher/orbs-automation/internal/registry"
	domain "github.com/rancher/orbs-automation/internal/ship"
	"github.com/rancher/orbs-automation/internal/ui"
	"github.com/rancher/orbs-automation/internal/ui/style"
)

// humanSink shows the events of a run as lines and tables on an Output, as they
// arrive: the title, each branch read, the images, what the PR would be, each
// commit as it is made, and a summary at the end. The branches read are a table,
// held until the last is in so that it aligns, and everything else streams.
type humanSink struct {
	out  ui.Output
	full bool            // show the commit message and body of each PR too
	st   *style.Renderer // how roles look; plain when there is no color

	header    domain.Plan         // from Resolved: who ships what to whom
	targets   []domain.TargetPlan // the branches read so far
	inTargets bool                // the table of branches is open
	prShown   bool
	working   bool // the section for the work on branches has been started
	deciding  bool // the section for the open PRs of each branch has been started
	destShown bool // the section for the final destination has been started
	inImages  bool // the table of artifacts is open: a companion's rows go into it
	imageWarn []string
}

var _ domain.Sink = (*humanSink)(nil)

func newHumanSink(out ui.Output, full bool) *humanSink {
	return newStyledSink(out, full, style.Plain())
}

// newStyledSink is newHumanSink with the report styled by st.
func newStyledSink(out ui.Output, full bool, st *style.Renderer) *humanSink {
	return &humanSink{out: out, full: full, st: st}
}

// label is the name of a field in a line, as secondary text.
func (h *humanSink) label(text string) string { return h.st.Style(style.Dim, text) }

// heading shows a heading.
func (h *humanSink) heading(text string) { h.out.Line(h.st.Style(style.Heading, text)) }

// table starts a table whose column heads are secondary text.
func (h *humanSink) table(head ...string) {
	styled := make([]string, len(head))
	for i, c := range head {
		styled[i] = h.st.Style(style.Dim, c)
	}
	h.out.BeginTable(styled...)
}

// status is a status word in the look of what it says.
func (h *humanSink) status(text string) string {
	if role, ok := statusRole(text); ok {
		return h.st.Style(role, text)
	}
	return text
}

// statusRole is the look of a status of a target, a result or an image.
func statusRole(status string) (style.Role, bool) {
	switch status {
	case "ready", "found", "opened", "refreshed", "committed":
		return style.OK, true
	case "already up to date", "already open", "would commit", "would refresh":
		return style.Dim, true
	case "blocked":
		return style.Warn, true
	case "failed", "not found", "unreachable":
		return style.Error, true
	}
	return style.Dim, false
}

// Event shows one event.
func (h *humanSink) Event(e domain.Event) {
	if e.Kind != domain.EventImagesChecked {
		h.endImages()
	}
	switch e.Kind {
	case domain.EventResolved:
		h.resolved(e.Plan)
	case domain.EventTargetChecked:
		h.targetChecked(e.Target)
	case domain.EventTargetsChecked:
		h.endTargets()
	case domain.EventDestination:
		h.endTargets()
		h.destination(e.Destination)
	case domain.EventImagesChecked:
		h.endTargets()
		h.images(e.Producer, e.Release, e.Images)
	case domain.EventActor:
		h.endTargets()
		h.pr()
		h.actor(e.Actor)
	case domain.EventDecided:
		h.endTargets()
		h.pr()
		h.decided(e)
	case domain.EventTargetStarted:
		h.endTargets()
		h.pr()
		h.started(e)
	case domain.EventCommit:
		h.out.Line(fmt.Sprintf("    %s  %s", h.st.Style(style.Dim, git.Short(e.Commit.Hash)), e.Commit.Subject))
		if files := filesText(e.Commit.Files); files != "" {
			h.out.Line("             " + files) // under the subject: four spaces, the short hash and two more
		}
	case domain.EventPushed:
		h.out.Line(fmt.Sprintf("  %s: %s %s to %s", name(e), h.st.Style(style.OK, "pushed"), e.NewBranch, e.Remote))
	case domain.EventPROpened:
		h.out.Line(fmt.Sprintf("  %s: %s #%d %s", name(e), h.status("opened"), e.PR.Number, e.PR.URL))
	case domain.EventSuperseded:
		h.out.Line(fmt.Sprintf("  %s: %s #%d", name(e), h.st.Style(style.Dim, "closed"), e.PR.Number))
	case domain.EventRefreshed:
		h.out.Line(fmt.Sprintf("  %s: %s #%d %s", name(e), h.status("refreshed"), e.PR.Number, e.PR.URL))
	case domain.EventTargetDone:
		h.done(e)
	case domain.EventDone:
		h.endTargets()
		h.pr()
		h.summary(e.Plan)
	}
}

func (h *humanSink) resolved(p *domain.Plan) {
	switch {
	case len(p.Releases) == 1:
		kind := "stable"
		if !p.Releases[0].Stable {
			kind = "prerelease"
		}
		h.heading(fmt.Sprintf("Ship %s %s (%s) to %s", p.Producer, p.Releases[0].Tag, kind, p.Consumer))
	default:
		// Each target has its own release, which the table of targets names.
		h.heading(fmt.Sprintf("Ship %s to %s", p.Producer, p.Consumer))
	}
	for _, note := range p.Notes {
		h.out.Line("  " + h.label("left out") + "  " + note)
	}
	for _, c := range p.Companions {
		if c.Error != "" {
			h.out.Line("  " + h.label("with") + "  " + h.st.Style(style.Warn, c.Module+": "+c.Error))
			continue
		}
		h.out.Line(fmt.Sprintf("  %s  %s %s of %s, which %s requires", h.label("with"), c.Module, c.Tag, c.Producer, c.RequiredBy))
	}
	h.out.Line("")
	h.header = *p
}

// targetChecked adds a branch to the table of branches, which is opened by the
// first one, after the method and the wanted value that its read made known.
func (h *humanSink) targetChecked(t *domain.TargetPlan) {
	if !h.inTargets {
		h.out.Line(fmt.Sprintf("  %s  %s", h.label("holdings"), holdingList(t.Holdings)))
		if want := valuesOf(*t, func(hp domain.HoldingPlan) string { return hp.Want }); want != "" && h.header.Uniform() && len(t.Holdings) == 1 {
			h.out.Line("  " + h.label("want") + "    " + want)
		}
		h.out.Line("")
		h.heading("Targets")
		if h.header.Uniform() {
			h.table("LINE", "BRANCH", "HEAD", "ARTIFACT", "NOW", "STATUS")
		} else {
			h.table("LINE", "BRANCH", "RELEASE", "HEAD", "ARTIFACT", "NOW", "WANT", "STATUS")
		}
		h.inTargets = true
	}
	// A row for each artifact of the target: the release asked for, and each
	// companion that goes with it, so lasso's value is read beside wrangler's.
	for _, a := range artifactsOf(*t) {
		if h.header.Uniform() {
			h.out.Row(t.Key(), t.Branch, git.Short(t.Commit), a.project, a.now, h.status(a.status))
		} else {
			h.out.Row(t.Key(), t.Branch, a.release, git.Short(t.Commit), a.project, a.now, a.want, h.status(a.status))
		}
	}
	h.targets = append(h.targets, *t)
}

// envText is the env of a target as one text, "A=b, C=d" in the order of the names,
// as a list of one so branches that have the same are grouped; none for no env.
func envText(env map[string]string) []string {
	if len(env) == 0 {
		return nil
	}
	pairs := make([]string, 0, len(env))
	for _, name := range slices.Sorted(maps.Keys(env)) {
		pairs = append(pairs, name+"="+env[name])
	}
	return []string{strings.Join(pairs, ", ")}
}

// artifactRow is what the table of targets says of one artifact of a target: whose
// release it is, what the branch holds of it, what it would, and where that stands.
type artifactRow struct {
	project, release, now, want, status string
}

// artifactsOf groups the holdings of a target by the project whose release they
// hold, in the order they come, for the rows of the table of targets. The status of
// a row is the target's, except that a ready target says of an artifact it holds
// already that it is up to date.
func artifactsOf(t domain.TargetPlan) []artifactRow {
	if len(t.Holdings) == 0 {
		return []artifactRow{{release: t.Release, status: string(t.Status)}}
	}
	var rows []artifactRow
	for _, project := range projectsOf(t) {
		in := domain.TargetPlan{Release: t.Release}
		stale := false
		for _, hp := range t.Holdings {
			if hp.Project != project {
				continue
			}
			in.Holdings = append(in.Holdings, hp)
			stale = stale || !hp.UpToDate
			if hp.Release != "" {
				in.Release = hp.Release
			}
		}
		status := string(t.Status)
		if t.Status == domain.StatusReady && !stale {
			status = string(domain.StatusUpToDate)
		}
		rows = append(rows, artifactRow{
			project: project, release: in.Release, status: status,
			now:  valuesOf(in, func(hp domain.HoldingPlan) string { return hp.Current }),
			want: valuesOf(in, func(hp domain.HoldingPlan) string { return hp.Want }),
		})
	}
	return rows
}

// projectsOf is the projects whose releases a target's holdings hold, each once.
func projectsOf(t domain.TargetPlan) []string {
	var out []string
	for _, hp := range t.Holdings {
		if !slices.Contains(out, hp.Project) {
			out = append(out, hp.Project)
		}
	}
	return out
}

// endTargets prints the table of branches, with what stands in the way of each
// and what could not be read, when the last branch is in.
func (h *humanSink) endTargets() {
	if !h.inTargets {
		return
	}
	h.out.EndTable()
	h.inTargets = false
	// What the steps run in, for the branches that it is the same for.
	for _, g := range groupTargets(h.targets, func(t domain.TargetPlan) []string { return envText(t.Env) }) {
		h.out.Line(fmt.Sprintf("  %s (%s): %s", h.label("env"), strings.Join(g.branches, ", "), g.text))
	}
	for _, g := range groupTargets(h.targets, func(t domain.TargetPlan) []string { return t.Blockers }) {
		h.out.Line(h.st.Style(style.Warn, fmt.Sprintf("  blocked (%s): %s", strings.Join(g.branches, ", "), g.text)))
	}
	for _, t := range h.targets {
		if t.Error != "" {
			h.out.Line(h.st.Style(style.Error, fmt.Sprintf("  %s failed: %s", t.Key(), t.Error)))
		}
	}
	for _, g := range groupTargets(h.targets, func(t domain.TargetPlan) []string { return t.Warnings }) {
		h.out.Line("")
		h.out.Line(h.st.Style(style.Warn, fmt.Sprintf("Warning (%s): %s", strings.Join(g.branches, ", "), g.text)))
	}
}

// destination shows what the final destination holds on a line, under a heading of
// its own: the reference the release is compared with.
func (h *humanSink) destination(d *domain.Destination) {
	if d == nil {
		return
	}
	if !h.destShown {
		h.destShown = true
		h.out.Line("")
		h.heading("Destination")
	}
	switch {
	case d.Error != "":
		of := ""
		if d.Producer != "" {
			of = " (" + d.Producer + ")"
		}
		h.out.Line(h.st.Style(style.Warn, fmt.Sprintf("  %s: %s%s could not be read: %s", d.Line, d.Project, of, d.Error)))
	default:
		var held []string
		for _, v := range d.Held {
			held = append(held, v.Current)
		}
		of := ""
		if d.Producer != "" {
			of = " of " + d.Producer
		}
		h.out.Line(fmt.Sprintf("  %s: %s holds %s%s through %s, on %s", d.Line, d.Project, strings.Join(held, ", "), of, d.Stream, d.Branch))
	}
}

// images adds the artifacts of a release to the table of artifacts: its images in
// their registries and its Go modules on the proxy. The table of a release is opened
// by its own rows, and the rows of a companion, a release that goes with it because
// its Artifact is pinned by the release's, join the table that is open, so what goes
// out together is read together. The table is closed, and its warnings shown, by the
// next event of another kind (endImages).
func (h *humanSink) images(producer, release string, r *registry.Report) {
	if r == nil {
		return
	}
	if len(r.Rows) > 0 {
		if producer == "" || !h.inImages {
			h.endImages()
			h.out.Line("")
			if h.header.Uniform() {
				h.heading("Artifacts")
			} else {
				h.heading("Artifacts (" + release + ")")
			}
			h.table("ARTIFACT", "REGISTRY", "STATUS", "REFERENCE")
			h.inImages = true
		}
		for _, row := range r.Rows {
			status := h.status(row.Status)
			if row.Detail != "" {
				status += " (" + row.Detail + ")"
			}
			h.out.Row(row.Image, row.Label, status, row.Reference)
		}
	}
	h.imageWarn = append(h.imageWarn, r.Warnings...)
}

// endImages closes the table of artifacts, if one is open, and shows the warnings
// of the checks that filled it, then the PR, which follows them.
func (h *humanSink) endImages() {
	if !h.inImages && len(h.imageWarn) == 0 {
		return
	}
	if h.inImages {
		h.out.EndTable()
		h.inImages = false
	}
	for _, w := range h.imageWarn {
		h.out.Line("")
		h.out.Line(h.st.Style(style.Warn, "Warning: "+w))
	}
	h.imageWarn = nil
	h.pr()
}

// actor says who the run acts as, before anything is written: the identity of
// its commits, whether they are signed, and the account the PRs are opened by.
func (h *humanSink) actor(a *proposal.Actor) {
	signing := "commits not signed"
	if a.Signing {
		signing = "commits signed"
	}
	line := fmt.Sprintf("  %s  %s <%s>, %s", h.label("acting as"), a.Name, a.Email, signing)
	if a.Login != "" {
		line += ", PRs by " + a.Login
	}
	h.out.Line("")
	h.out.Line(line)
}

// pr shows what the PR of each branch that needs one would be, once.
func (h *humanSink) pr() {
	if h.prShown {
		return
	}
	h.prShown = true
	prs := previews(domain.Plan{Targets: h.targets})
	if len(prs) == 0 {
		return
	}
	h.out.Line("")
	h.heading("PR")
	h.table("LINE", "NEW BRANCH", "TITLE")
	for _, t := range prs {
		h.out.Row(t.Key(), t.Preview.Branch, t.Preview.Title)
	}
	h.out.EndTable()
	if labels := prs[0].Preview.Labels; len(labels) > 0 {
		h.out.Line("  labels: " + strings.Join(labels, ", "))
	}
	if h.full {
		for _, t := range prs {
			h.block("Commit message ("+t.Key()+")", t.Preview.CommitMessage)
			h.block("Body ("+t.Key()+")", t.Preview.Body)
			if len(t.Preview.Steps) > 0 {
				h.block("Step commits ("+t.Key()+")", stepsText(t.Preview.Steps))
			}
		}
	}
}

// block shows a heading and the text under it, indented.
func (h *humanSink) block(heading, text string) {
	h.out.Line("")
	h.heading(heading)
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if line == "" {
			h.out.Line("")
			continue
		}
		h.out.Line("  " + line)
	}
}

// decided says what will be done about the PR of a branch, and which older ones
// will be closed.
func (h *humanSink) decided(e domain.Event) {
	if !h.deciding {
		h.deciding = true
		h.out.Line("")
		h.heading("Open PRs")
	}
	d := e.Decision
	closing := ""
	if len(d.Supersede) > 0 {
		closing = " " + numbers(d.Supersede) + " will be closed"
	}
	switch d.Action {
	case proposal.PublishBlocked:
		h.out.Line(h.st.Style(style.Warn, fmt.Sprintf("  %s: blocked by #%d, which is newer", name(e), d.Newer.Number)))
	case proposal.PublishAlreadyOpen:
		h.out.Line(fmt.Sprintf("  %s: already open as #%d%s", name(e), d.Open.Number, strings.Replace(closing, " #", ", and #", 1)))
	default:
		if closing != "" {
			closing = ", and" + closing
		}
		h.out.Line(fmt.Sprintf("  %s: a new PR%s", name(e), closing))
	}
}

// name is what the report calls the target an event is about: its line, or its
// branch when it is in none.
func name(e domain.Event) string {
	if e.Line != "" {
		return e.Line
	}
	return e.Branch
}

// numbers lists PRs by number: #101, #90.
func numbers(prs []pulls.PR) string {
	out := make([]string, len(prs))
	for i, p := range prs {
		out[i] = fmt.Sprintf("#%d", p.Number)
	}
	return strings.Join(out, ", ")
}

func (h *humanSink) startWork() {
	if !h.working {
		h.working = true
		h.out.Line("")
		h.heading("Working")
	}
}

func (h *humanSink) started(e domain.Event) {
	h.startWork()
	newBranch := ""
	for _, t := range h.targets {
		if t.Branch == e.Branch && t.Preview != nil {
			newBranch = t.Preview.Branch
		}
	}
	h.out.Line(fmt.Sprintf("  %s: %s, %s", name(e), newBranch, e.Place))
}

func (h *humanSink) done(e domain.Event) {
	h.startWork()
	r := e.Result
	switch r.Status {
	case proposal.ResultFailed:
		h.out.Line(h.st.Style(style.Error, fmt.Sprintf("  %s: failed: %s", name(e), r.Error)))
	case proposal.ResultBlocked:
		h.out.Line(h.st.Style(style.Warn, fmt.Sprintf("  %s: blocked: %s", name(e), r.Error)))
	case proposal.ResultAlreadyOpen:
		behind := ""
		if r.BehindBy > 0 {
			conflicts := ""
			if r.Conflicts {
				conflicts = ", conflicts"
			}
			behind = fmt.Sprintf(" (behind %s by %d%s%s)", e.Branch, r.BehindBy, conflicts, refreshHint(h.header.Refresh, r))
		}
		note := ""
		if r.Note != "" {
			note = " (" + r.Note + ")"
		}
		h.out.Line(fmt.Sprintf("  %s: %s #%d %s%s%s", name(e), h.status("already open"), r.PR.Number, r.PR.URL, behind, note))
	case proposal.ResultWouldRefresh:
		h.out.Line(fmt.Sprintf("  %s: %s #%d", name(e), h.status("would refresh"), r.PR.Number))
	default:
		h.out.Line(fmt.Sprintf("  %s: %s", name(e), h.status(string(r.Status))))
	}
}

// refreshHint is what to say after an already open PR that is behind: the mode
// that would rebuild it, when the run's mode did not pick it, or nothing when the
// mode looked at it and the result says what came of that.
func refreshHint(mode proposal.RefreshMode, r *proposal.TargetResult) string {
	switch {
	case mode == proposal.RefreshOff:
		return "; --refresh to rebuild"
	case mode == proposal.RefreshConflict && !r.Conflicts:
		return "; --refresh=" + proposal.RefreshStale.String() + " to rebuild"
	}
	return ""
}

// summary is the end of the report: what was done for each branch and where it
// is, how to review it, the state of the whole, and what was and was not done.
func (h *humanSink) summary(p *domain.Plan) {
	if hasResults(*p) {
		h.results(p)
	}
	h.out.Line("")
	if p.Push != nil {
		h.out.Line(fmt.Sprintf("  %s  %s (%s), as %s", h.label("push to"), p.Push.Role, p.Push.Remote, p.Push.Source))
	}
	h.out.Line("  " + h.label("status") + "  " + h.status(string(p.Status)))
	for _, blocker := range p.Blockers {
		h.out.Line(h.st.Style(style.Warn, "  blocked: "+blocker))
	}
	h.out.Line("")
	h.out.Line(h.trailer(p))
	h.links(p)
}

// links ends the report with the PRs the run opened, refreshed or found already
// open, each with its link, so they can be copied or clicked. A run that opened
// none, such as a dry run or one that stopped at the commits, has no list.
func (h *humanSink) links(p *domain.Plan) {
	var rows [][]string
	for _, t := range p.Targets {
		r := t.Result
		if r == nil || r.PR == nil {
			continue
		}
		switch r.Status {
		case proposal.ResultOpened, proposal.ResultRefreshed, proposal.ResultAlreadyOpen:
			rows = append(rows, []string{string(r.Status), t.Key(), t.Branch, r.PR.URL})
		}
	}
	if len(rows) == 0 {
		return
	}
	h.out.Line("")
	h.heading("Pull requests")
	h.table("RESULT", "LINE", "BASE", "LINK")
	for _, row := range rows {
		row[0] = h.status(row[0])
		h.out.Row(row...)
	}
	h.out.EndTable()
}

// results is the table of what came of each target, with where the work was done
// when any was, then why a worktree was used and what failed, each grouped over
// the targets it applies to, and how to review the branches that were kept.
func (h *humanSink) results(p *domain.Plan) {
	h.out.Line("")
	h.heading("Results")
	// Where the work was done is only worth a column when some target had work done.
	anyPlace := false
	for _, t := range p.Targets {
		if r := t.Result; r != nil && r.Place != "" {
			anyPlace = true
		}
	}
	header := []string{"LINE", "RESULT", "BRANCH"}
	if anyPlace {
		header = []string{"LINE", "RESULT", "WHERE", "BRANCH"}
	}
	h.table(header...)
	for _, t := range p.Targets {
		r := t.Result
		if r == nil {
			continue
		}
		row := []string{t.Key(), h.status(string(r.Status)), r.Branch}
		if anyPlace {
			where := string(r.Place)
			if where == "" {
				where = "-"
			}
			row = []string{t.Key(), h.status(string(r.Status)), where, r.Branch}
		}
		h.out.Row(row...)
	}
	h.out.EndTable()
	text := func(field func(*proposal.TargetResult) string) func(domain.TargetPlan) []string {
		return func(t domain.TargetPlan) []string {
			if t.Result == nil || field(t.Result) == "" {
				return nil
			}
			return []string{field(t.Result)}
		}
	}
	for _, g := range groupTargets(p.Targets, text(func(r *proposal.TargetResult) string { return r.Reason })) {
		h.out.Line(fmt.Sprintf("  worktree (%s): %s", strings.Join(g.branches, ", "), g.text))
	}
	for _, status := range []proposal.ResultStatus{proposal.ResultFailed, proposal.ResultBlocked} {
		only := func(r *proposal.TargetResult) string {
			if r.Status != status {
				return ""
			}
			return r.Error
		}
		for _, g := range groupTargets(p.Targets, text(only)) {
			h.out.Line(h.st.Style(statusRoleOf(status), fmt.Sprintf("  %s (%s): %s", status, strings.Join(g.branches, ", "), g.text)))
		}
	}
	for _, t := range p.Targets {
		if r := t.Result; r != nil && len(r.WouldSupersede) > 0 {
			h.out.Line(fmt.Sprintf("  %s: would close %s", t.Key(), proposer.RefNumbers(r.WouldSupersede)))
		}
	}
	for _, g := range groupTargets(p.Targets, func(t domain.TargetPlan) []string {
		if t.Result == nil {
			return nil
		}
		return t.Result.Warnings
	}) {
		h.out.Line(h.st.Style(style.Warn, fmt.Sprintf("  warning (%s): %s", strings.Join(g.branches, ", "), g.text)))
	}
	if p.DryRun {
		return // the branches were removed, so there is nothing to review
	}
	var review []string
	for _, t := range p.Targets {
		if r := t.Result; r != nil && r.Status == proposal.ResultCommitted {
			rng := fmt.Sprintf("%s/%s", p.Remote, t.Branch)
			review = append(review,
				fmt.Sprintf("  git -C %s log --oneline %s..%s", p.Clone, rng, r.Branch),
				fmt.Sprintf("  git -C %s diff %s...%s", p.Clone, rng, r.Branch))
		}
	}
	if len(review) > 0 {
		h.out.Line("")
		h.heading("Review:")
		for _, line := range review {
			h.out.Line(h.st.Style(style.Dim, line))
		}
	}
}

// statusRoleOf is statusRole for a status that is known to have one.
func statusRoleOf(status proposal.ResultStatus) style.Role {
	role, _ := statusRole(string(status))
	return role
}

// trailer is the closing line, in the look of what came of the run: green when
// PRs were opened or refreshed, secondary text when nothing was written.
func (h *humanSink) trailer(p *domain.Plan) string {
	text := trailer(p)
	if strings.HasPrefix(text, "Opened") || strings.HasPrefix(text, "Refreshed") {
		return h.st.Style(style.OK, text)
	}
	return h.st.Style(style.Dim, text)
}

// trailer says what the run did and did not do.
func trailer(p *domain.Plan) string {
	switch {
	case p.DryRun && hasResults(*p):
		return "Dry run: the commits were made in temporary worktrees and removed. Nothing was pushed, and no branch or PR was created."
	case p.DryRun:
		return "Dry run: nothing was written, and no branch or PR was created."
	case p.NoPush && hasResults(*p):
		return "No push: the commits are on branches in your clone, with nothing pushed and no PR created."
	case p.NoPush:
		return "No push: no commit was made."
	}
	opened := 0
	for _, t := range p.Targets {
		if t.Result != nil && t.Result.Status == proposal.ResultOpened {
			opened++
		}
	}
	refreshed := 0
	for _, t := range p.Targets {
		if t.Result != nil && t.Result.Status == proposal.ResultRefreshed {
			refreshed++
		}
	}
	switch {
	case opened == 1:
		return "Opened 1 PR."
	case opened > 1:
		return fmt.Sprintf("Opened %d PRs.", opened)
	case refreshed == 1:
		return "Refreshed 1 PR."
	case refreshed > 1:
		return fmt.Sprintf("Refreshed %d PRs.", refreshed)
	case hasResults(*p):
		return "No PR was opened."
	}
	return "Nothing was written."
}

// filesText says what a commit changed on one line: the file for one, else how
// many with the first few named. It is empty for a commit whose files are not known.
func filesText(files []string) string {
	switch n := len(files); {
	case n == 0:
		return ""
	case n == 1:
		return files[0]
	case n <= 4:
		return fmt.Sprintf("%d files: %s", n, strings.Join(files, ", "))
	default:
		return fmt.Sprintf("%d files: %s and %d more", n, strings.Join(files[:3], ", "), n-3)
	}
}

// stepsText lists the commits the steps of a bump may make, in the order they run,
// with where each fits around the edit and what ran it.
func stepsText(steps []proposal.StepPreview) string {
	lines := []string{"a step's commit is made only if it changes files"}
	for _, s := range steps {
		when, _, _ := strings.Cut(s.CommitMessage, "\n")
		if s.JoinsNext {
			when = "`" + s.Run + "`, in the next commit"
		}
		where := "after the edit "
		if s.BeforeEdit {
			where = "before the edit"
		}
		lines = append(lines, fmt.Sprintf("%s  %s  (%s)", where, when, s.Phase))
	}
	return strings.Join(lines, "\n")
}

// valuesOf is one value of each holding of a target, with the repeats left out and
// the rest joined by a comma: one value when the holdings share it.
func valuesOf(t domain.TargetPlan, of func(domain.HoldingPlan) string) string {
	var seen []string
	for _, hp := range t.Holdings {
		if v := of(hp); v != "" && !slices.Contains(seen, v) {
			seen = append(seen, v)
		}
	}
	return strings.Join(seen, ", ")
}

// holdingList names the holdings of a target and the file each is in.
func holdingList(holdings []domain.HoldingPlan) string {
	parts := make([]string, len(holdings))
	for i, hp := range holdings {
		parts[i] = fmt.Sprintf("%s (%s)", hp.Name, hp.File)
	}
	return strings.Join(parts, ", ")
}
