package v1alpha3

import (
	"fmt"
	"slices"
	"strings"

	"github.com/rancher/orbs-automation/internal/platform/config"
	"github.com/rancher/orbs-automation/internal/platform/templates"
)

// The defaults of a Project, and the layouts and push targets it may name.
const (
	DefaultBranch = "main"

	LayoutSingle        = "single"
	LayoutPerLine       = "perLine"
	LayoutStageBranches = "stageBranches"

	PushToFork     = "fork"
	PushToUpstream = "upstream"
)

// prVars are the variables a pull request text may use: the ones every text has,
// and the ones a strategy adds, since a text is written for the repo it is opened
// in and the strategy that edits it is another document.
var prVars = func() []string {
	vars := slices.Clone(templates.TextVars)
	for _, extra := range templates.StrategyVars {
		vars = append(vars, extra...)
	}
	return vars
}()

// prefixVars are the variables a branchPrefix may use: those of the other texts,
// less the key, which gero appends to the prefix.
var prefixVars = slices.DeleteFunc(slices.Clone(prVars), func(v string) bool { return v == "key" })

// SetDefaults fills the default branch and the layout. managedBy is not filled:
// whether a team owns the repo depends on the active team, which only the CLI
// settings know, so it is read through a getter.
func (p *Project) SetDefaults() {
	if p.Spec.Repo.DefaultBranch == "" {
		p.Spec.Repo.DefaultBranch = DefaultBranch
	}
	if len(p.Spec.Branches) == 0 {
		p.Spec.Branches = Branches{{}}
	}
	for i := range p.Spec.Branches {
		if p.Spec.Branches[i].Layout == "" {
			p.Spec.Branches[i].Layout = LayoutSingle
		}
		if in := p.Spec.Branches[i].Intake; in != nil && in.HelmChart != nil && in.HelmChart.Version.Format == "" {
			in.HelmChart.Version.Format = FormatYAML
		}
	}
}

// intakeVars are the variables an intake's file and key may use.
var intakeVars = []string{"chart"}

// validateIntake checks a block's intake: where a helmChart's base is kept, a file
// and a key over {chart} in a listed format.
func validateIntake(r *config.Report, path string, in *Intake) {
	if in == nil || in.HelmChart == nil {
		return
	}
	at, v := path+".intake.helmChart.version", in.HelmChart.Version
	for _, f := range []struct{ key, value string }{{"file", v.File}, {"key", v.Key}} {
		if f.value == "" {
			r.Errorf(at+"."+f.key, "is required")
			continue
		}
		if err := templates.Validate(f.value, intakeVars); err != nil {
			r.Errorf(at+"."+f.key, "%v", err)
		}
	}
	oneOf(r, at+".format", v.Format, FormatYAML, FormatDockerfile, FormatGoMod, FormatRegex)
}

// Validate checks what a Project can alone: its repo, its pull request texts and
// its branch layout. What needs another document is checked across documents.
func (p *Project) Validate(_ config.Context, r *config.Report) {
	repo := p.Spec.Repo
	switch owner, name, ok := strings.Cut(repo.Name, "/"); {
	case repo.Name == "":
		r.Errorf("spec.repo.name", "is required")
	case !ok || owner == "" || name == "" || strings.Contains(name, "/"):
		r.Errorf("spec.repo.name", "%q must be owner/name", repo.Name)
	case strings.ContainsAny(repo.Name, " \t"):
		r.Errorf("spec.repo.name", "%q has a space", repo.Name)
	}
	p.validateManagedBy(r)
	if repo.External && len(repo.ManagedBy) > 0 {
		r.Errorf("spec.repo.external", "a repo outside the organization has no managing team: remove managedBy")
	}

	p.validateAliases(r)

	pr := p.Spec.PullRequests
	if pr.PushTo != "" {
		oneOf(r, "spec.pullRequests.pushTo", pr.PushTo, PushToFork, PushToUpstream)
	}
	// The title may also use the names the project's Edits make, so here only its
	// form is checked, and its names across documents (titleNames).
	if _, err := templates.Placeholders(pr.Title); err != nil {
		r.Errorf("spec.pullRequests.title", "%v", err)
	}
	// The key is appended to the prefix, so it cannot be in it.
	if err := templates.Validate(pr.BranchPrefix, prefixVars); err != nil {
		r.Errorf("spec.pullRequests.branchPrefix", "%v", err)
	}

	p.validateBranches(r)
}

// validateAliases checks that each alias is a lowercase slug, listed once, and
// not the Project's own name, which already finds it. Whether another Project has
// the alias or the name is checked across documents.
func (p *Project) validateAliases(r *config.Report) {
	seen := map[string]bool{}
	for i, alias := range p.Spec.Aliases {
		at := fmt.Sprintf("spec.aliases[%d]", i)
		switch {
		case !slug.MatchString(alias):
			r.Errorf(at, "%q must be a lowercase slug such as rk", alias)
		case seen[alias]:
			r.Errorf(at, "%q is listed twice", alias)
		case alias == p.Name:
			r.Errorf(at, "%q is the name of the Project, which finds it already", alias)
		}
		seen[alias] = true
	}
}

func (p *Project) validateBranches(r *config.Report) {
	seen := map[string]bool{}
	ids := map[string]bool{}
	var onDefault []string
	for i, b := range p.Spec.Branches {
		path := p.blockPath(i)
		switch {
		case b.ID == "":
		case ids[b.ID]:
			r.Errorf(path+".id", "%q is listed twice", b.ID)
		}
		ids[b.ID] = true
		if b.Layout == LayoutSingle && len(p.Spec.Branches) > 1 {
			r.Errorf(path+".layout", "single keeps every release on the default branch, so it is the only block")
		}
		onDefault = append(onDefault, p.validateBlock(r, path, b, seen)...)
		validateIntake(r, path, b.Intake)
	}
	if len(onDefault) > 1 {
		at := "spec.branches"
		if len(p.Spec.Branches) == 1 {
			at += ".lines"
		}
		r.Errorf(at, "%s all use the default branch: give all but one a branch, or \"\" for a line that has none yet", strings.Join(onDefault, ", "))
	}
}

// blockPath is where a block of branches is reported: spec.branches for the one
// block, else with its index.
func (p *Project) blockPath(i int) string {
	if len(p.Spec.Branches) == 1 {
		return "spec.branches"
	}
	return fmt.Sprintf("spec.branches[%d]", i)
}

// validateBlock checks one block of branches, with seen the lines listed by the
// blocks before it. It returns the lines of the block on the default branch.
func (p *Project) validateBlock(r *config.Report, path string, b BranchBlock, seen map[string]bool) (onDefault []string) {
	if !oneOf(r, path+".layout", b.Layout, LayoutSingle, LayoutPerLine, LayoutStageBranches) {
		return nil
	}
	if b.Layout == LayoutSingle && len(b.Lines) > 0 {
		r.Errorf(path+".lines", "are not given with the single layout, which keeps every release on the default branch")
	}
	shared := b.Layout == LayoutStageBranches
	if !shared && b.Branch != nil {
		r.Errorf(path+".branch", "is given only with the stageBranches layout, whose lines share it; a perLine block gives each line its branch")
	}

	declared := map[string]bool{}
	for i, st := range b.Stages {
		at := fmt.Sprintf("%s.stages[%d]", path, i)
		switch {
		case st == "":
			r.Errorf(at, "is empty")
		case declared[st]:
			r.Errorf(at, "%q is listed twice", st)
		}
		declared[st] = true
	}

	for i, l := range b.Lines {
		at := fmt.Sprintf("%s.lines[%d]", path, i)
		switch {
		case l.Line == "":
			r.Errorf(at+".line", "is required")
		case seen[l.Line]:
			r.Errorf(at+".line", "%q is listed twice", l.Line)
		default:
			checkLineID(r, at+".line", l.Line)
		}
		seen[l.Line] = true

		if shared {
			if l.Branch != nil {
				r.Errorf(at+".branch", "is not given: a line of the stageBranches layout shares the block's branch")
			}
			continue
		}
		if l.Branch == nil {
			onDefault = append(onDefault, l.Line)
			continue
		}
		if l.Branch.Stages == nil {
			continue
		}
		if len(b.Stages) == 0 {
			r.Errorf(at+".branch", "is a branch for each stage, so branches.stages must name the stages")
			continue
		}
		for stage := range l.Branch.Stages {
			if !declared[stage] {
				r.Errorf(at+".branch."+stage, "%q is not a stage of branches.stages (%s)", stage, quoteAll(b.Stages))
			}
		}
	}
	if shared {
		validateSharedBranch(r, path, b, declared)
	}
	return onDefault
}

// validateSharedBranch checks the branch a stageBranches block gives its lines:
// one for each of the block's stages, and none for a stage it does not have.
func validateSharedBranch(r *config.Report, path string, b BranchBlock, declared map[string]bool) {
	if len(b.Stages) == 0 {
		r.Errorf(path+".stages", "is required with the stageBranches layout: each stage is a branch")
	}
	if len(b.Branch) == 0 {
		r.Errorf(path+".branch", "is required with the stageBranches layout: the branch of each stage, shared by its lines")
		return
	}
	for _, st := range b.Stages {
		if b.Branch[st] == "" {
			r.Errorf(path+".branch", "has no branch for the stage %s", st)
		}
	}
	for stage := range b.Branch {
		if !declared[stage] {
			r.Errorf(path+".branch."+stage, "%q is not a stage of the block (%s)", stage, quoteAll(b.Stages))
		}
	}
}

// validateManagedBy checks each team id of managedBy: a lowercase slug, listed
// once, and shared only when it is the one.
func (p *Project) validateManagedBy(r *config.Report) {
	by := p.Spec.Repo.ManagedBy
	seen := map[string]bool{}
	for i, id := range by {
		at := fmt.Sprintf("spec.repo.managedBy[%d]", i)
		switch {
		case !slug.MatchString(id):
			r.Errorf(at, "%q must be a lowercase slug such as release-team", id)
		case seen[id]:
			r.Errorf(at, "team %s is listed twice", id)
		}
		seen[id] = true
	}
	if len(by) > 1 && seen[ManagedByShared] {
		r.Errorf("spec.repo.managedBy", "%s is every team, not one to list with others: write it alone", ManagedByShared)
	}
}
