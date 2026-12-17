package ship

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/rancher/orbs-automation/internal/bump"
	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/gero/texts"
	"github.com/rancher/orbs-automation/internal/platform/templates"
	"github.com/rancher/orbs-automation/internal/proposal"
)

// previewInput is everything the texts are made from.
type previewInput struct {
	producer   *chain.Project
	consumer   *chain.Project
	release    Release
	target     Target
	line       string              // the Rancher line of the target branch, or "" for a branch in no line
	checks     []bump.HoldingCheck // the holdings that change: the file, the old and new values and the change of each
	steps      []bump.StepRef      // the steps that run around the write for this branch, in order, with their phase
	skipped    []bump.StepRef      // the steps the producer's team does not let gero run, which the body lists
	pins       []Companion         // the releases of pinned modules this bump takes with it, which the body says why
	env        map[string]string   // what the steps run in, which the body says
	userPrefix string              // the user's branchPrefix setting, which replaces the project's whole
	values     map[string]string   // the names the target's landing gives, which the title may use
	commit     string              // the title template the edits give the write's commit, or empty
}

// renderPreview fills the texts. The branch name is a prefix, then the key
// (BranchKey): the prefix is the user's setting if set, else the project's
// pullRequests.branchPrefix, else the default, and may not use <% key %>, since the
// key is what follows it. The title is
// the project's pullRequests.title, else the default. An unknown placeholder in
// either is an error, though config validation rejects it sooner.
func renderPreview(in previewInput) (proposal.Preview, error) {
	prs := in.consumer.PullRequests()
	tag := in.release.Tag
	marker := proposal.Marker{
		Source: in.producer.Slug(), Consumer: in.consumer.Slug(),
		Target: in.target.Branch, Version: tag,
	}
	vars := textVars(in)
	vars["companions"] = companionsText(in.pins)
	vars["changes"] = changes(in)
	vars["marker"] = marker.String()

	prefix := proposal.FirstNonEmpty(in.userPrefix, prs.BranchPrefix, texts.DefaultBranchPrefix())
	prefixVars := maps.Clone(vars)
	delete(prefixVars, "key")
	renderedPrefix, err := templates.Render(prefix, prefixVars)
	if err != nil {
		return proposal.Preview{}, fmt.Errorf("branch prefix %q: %w", prefix, err)
	}
	defaultTitle, defaultCommit := texts.DefaultTitle(), texts.CommitMessage()
	if len(in.pins) > 0 { // lasso goes with wrangler: the title and the commit say so
		defaultTitle, defaultCommit = texts.DefaultTitleWith(), texts.CommitMessageWith()
	}
	titleTemplate := proposal.FirstNonEmpty(prs.Title, defaultTitle)
	titleVars := maps.Clone(in.values) // the names the edits' steps make; a variable of every PR wins over one
	if titleVars == nil {
		titleVars = map[string]string{}
	}
	maps.Copy(titleVars, vars)
	title, err := templates.Render(titleTemplate, titleVars)
	if err != nil {
		return proposal.Preview{}, fmt.Errorf("title %q: %w", titleTemplate, err)
	}
	commit, err := templates.Render(defaultCommit, vars)
	if err != nil {
		return proposal.Preview{}, fmt.Errorf("commit message: %w", err)
	}
	if in.commit != "" { // the title the edits give the write, with gero's body
		title, err := templates.Render(in.commit, planVars(in))
		if err != nil {
			return proposal.Preview{}, fmt.Errorf("commit title %q: %w", in.commit, err)
		}
		commit = bump.WithTitle(commit, title)
	}
	body, err := templates.Render(texts.Body(), vars)
	if err != nil {
		return proposal.Preview{}, fmt.Errorf("body: %w", err)
	}
	steps, err := stepPreviews(in)
	if err != nil {
		return proposal.Preview{}, err
	}
	return proposal.Preview{
		Branch: renderedPrefix + vars["key"], Key: vars["key"], Title: title, Labels: prs.Labels,
		CommitMessage: commit, Body: body, Steps: steps,
	}, nil
}

// stepPreviews is the commit each step would make, if it changes files, with the
// message a run gives it (stepMessage), so the preview shows what will be written.
func stepPreviews(in previewInput) ([]proposal.StepPreview, error) {
	var out []proposal.StepPreview
	for _, ref := range in.steps {
		ref = renderedStep(in, ref)
		message, err := stepMessage(in)(ref.Unit(nil))
		if err != nil {
			return nil, fmt.Errorf("commit message for %s: %w", ref.Step, err)
		}
		if ref.Step.CommitTitle != "" {
			vars, err := bump.WithGiven(ref.Step, planVars(in))
			if err != nil {
				return nil, fmt.Errorf("commit title of %s: %w", ref.Step, err)
			}
			title, err := templates.Render(ref.Step.CommitTitle, vars)
			if err != nil {
				return nil, fmt.Errorf("commit title for %s: %w", ref.Step, err)
			}
			message = bump.WithTitle(message, title)
		}
		out = append(out, proposal.StepPreview{
			Phase: string(ref.Phase), Edit: ref.Edit, Run: ref.Step.String(),
			BeforeEdit: ref.Phase == bump.PreEdit, CommitMessage: message, JoinsNext: ref.Step.JoinNext,
		})
	}
	return out, nil
}

// companionsText says what goes with the release as a title does: "lasso to
// v0.2.10", and for more than one "a to v1, b to v2 and c to v3".
func companionsText(pins []Companion) string {
	parts := make([]string, len(pins))
	for i, c := range pins {
		parts[i] = c.Name + " to " + c.Tag
	}
	switch len(parts) {
	case 0, 1:
		return strings.Join(parts, "")
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

// textVars are the variables of the texts that only need to know what the bump
// is: the producer, the consumer, the release and the target.
func textVars(in previewInput) map[string]string {
	prefix, bareTag := in.producer.ReleaseTagParts(in.release.Tag)
	return map[string]string{
		"tag":              in.release.Tag,
		"prefix":           prefix,
		"bareTag":          bareTag,
		"version":          in.producer.ReleaseVersion(in.release.Tag),
		"releaseType":      releaseType(in.release),
		"commit":           in.release.Commit,
		"source":           in.producer.Name(),
		"sourceRepo":       in.producer.Slug(),
		"sourceReleaseURL": "https://github.com/" + in.producer.Slug() + "/releases/tag/" + in.release.Tag,
		"consumer":         in.consumer.Name(),
		"consumerRepo":     in.consumer.Slug(),
		"line":             in.line,
		"branch":           in.target.Branch,
		"key":              proposal.BranchKey(in.producer.Name(), in.release.Tag, in.target.Branch),
		"changedFiles":     changedFiles(in.checks),
		"changedFrom":      joined(in.checks, func(c bump.HoldingCheck) string { return c.Current }),
		"changedTo":        joined(in.checks, func(c bump.HoldingCheck) string { return c.Want }),
	}
}

// planVars are what a plan renders a step's command and its commit's title with:
// the names the edits' steps make, and the texts' variables, which win.
func planVars(in previewInput) map[string]string {
	vars := maps.Clone(in.values)
	if vars == nil {
		vars = map[string]string{}
	}
	maps.Copy(vars, textVars(in))
	return vars
}

// renderedStep is a step with its program's arguments rendered as a run renders
// them: over the texts' variables and the names the edits' steps make. An argument
// that cannot be rendered with what the plan knows is left as written.
func renderedStep(in previewInput, ref bump.StepRef) bump.StepRef {
	if ref.Step.IsStrategy() || len(ref.Step.Run) == 0 {
		return ref
	}
	vars, err := bump.WithGiven(ref.Step, planVars(in))
	if err != nil {
		vars = planVars(in)
	}
	run := make([]string, len(ref.Step.Run))
	for i, arg := range ref.Step.Run {
		v, err := templates.Render(arg, vars)
		if err != nil {
			v = arg
		}
		run[i] = v
	}
	ref.Step.Run = run
	return ref
}

// releaseType says whether a release is a prerelease or a stable one, as the
// texts' releaseType has it.
func releaseType(r Release) string {
	if r.Stable {
		return "stable"
	}
	return "prerelease"
}

// stepMessage returns the function that makes the commit message of a step that
// changed files: what ran and where it fits in the bump, from the embedded
// template. The preview (stepPreviews) and a run (Apply) both use it, so what is
// previewed is what is committed; whether a step changes files, and so commits at
// all, is only known once it has run.
func stepMessage(in previewInput) func(bump.Unit) (string, error) {
	return func(u bump.Unit) (string, error) {
		vars := textVars(in)
		vars["command"] = strings.Join(u.Run, " ")
		vars["phase"] = string(u.Phase)
		return templates.Render(texts.StepCommitMessage(), vars)
	}
}

// strategyMessage returns the function that makes the commit message of a
// strategy that changed files: which strategy ran and what it changed, from the
// embedded template.
func strategyMessage(in previewInput) func(bump.Unit) (string, error) {
	return func(u bump.Unit) (string, error) {
		vars := textVars(in)
		vars["strategy"] = u.Strategy
		vars["edit"] = u.Edit
		vars["changes"] = proposal.Bullets(u.Changes)
		msg, err := templates.Render(texts.StrategyCommitMessage(), vars)
		if err != nil {
			return "", err
		}
		// A strategy that names no change leaves two blank lines where the list was.
		return proposal.CollapseBlankLines(msg), nil
	}
}

// joined is a value of each check, in order, with the repeats left out and the
// rest joined by a comma: one value when the holdings share it.
func joined(checks []bump.HoldingCheck, of func(bump.HoldingCheck) string) string {
	var seen []string
	for _, c := range checks {
		if v := of(c); !slices.Contains(seen, v) {
			seen = append(seen, v)
		}
	}
	return strings.Join(seen, ", ")
}

// changedFiles is the files that a bump changes, in order and without repeats,
// joined by a comma: every location of a holding that is not up to date.
func changedFiles(checks []bump.HoldingCheck) string {
	var files []string
	for _, c := range checks {
		for _, change := range c.Changes() {
			if !slices.Contains(files, change.Path) {
				files = append(files, change.Path)
			}
		}
	}
	return strings.Join(files, ", ")
}

// changes lists what a bump changes, from what each holding changes and the
// commands that run around the write, one bullet each.
func changes(in previewInput) string {
	var lines []string
	for _, c := range in.checks {
		for _, change := range c.Changes() {
			lines = append(lines, "- "+change.Description)
		}
	}
	for _, ref := range in.steps {
		lines = append(lines, "- Ran `"+renderedStep(in, ref).Step.String()+"`")
	}
	if len(in.env) > 0 {
		pairs := make([]string, 0, len(in.env))
		for _, name := range slices.Sorted(maps.Keys(in.env)) {
			pairs = append(pairs, "`"+name+"="+in.env[name]+"`")
		}
		lines = append(lines, "- The steps ran with "+strings.Join(pairs, ", "))
	}
	for _, c := range in.pins {
		lines = append(lines, "- `"+c.Module+"` goes to "+c.Tag+", which "+c.RequiredBy+" requires")
	}
	for _, ref := range in.skipped {
		lines = append(lines, "- Skipped `"+renderedStep(in, ref).Step.String()+"`: it runs from "+in.producer.Slug()+", "+managedByWords(in.producer)+", so this PR may be incomplete")
	}
	return strings.Join(lines, "\n")
}

// managedByWords says who manages a project, for the PR to read: managed by a
// team, or by none that is named.
func managedByWords(p *chain.Project) string {
	if team := p.ManagedByLabel(); team != "" {
		return "which " + team + " manages"
	}
	return "which no team names"
}
