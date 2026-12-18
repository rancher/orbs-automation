package v1alpha3

import "slices"

// Project is a repo as a place: who owns it, how its pull requests look, and
// which branch each Rancher line is on.
type Project struct {
	TypeMeta   `yaml:",inline"`
	ObjectMeta `yaml:",inline"`
	Spec       ProjectSpec `yaml:"spec"`
}

// ProjectSpec is the fields of a Project.
type ProjectSpec struct {
	Repo             Repo         `yaml:"repo"`
	Aliases          []string     `yaml:"aliases"` // shorthand names, as good as the name to find the Project
	FinalDestination bool         `yaml:"finalDestination"`
	PullRequests     PullRequests `yaml:"pullRequests"`
	Branches         Branches     `yaml:"branches"`
}

// ManagedByShared is the managedBy of a project no team owns and every team may
// write into, such as rancher/rancher. It is not a team.
const ManagedByShared = "shared"

// Repo identifies the repository.
type Repo struct {
	Name          string    `yaml:"name"`     // owner/name
	External      bool      `yaml:"external"` // outside our organization
	ManagedBy     ManagedBy `yaml:"managedBy"`
	DefaultBranch string    `yaml:"defaultBranch"`
}

// ManagedBy is the teams responsible for a repo, each the id of a team in Teams,
// written as one id or a list. The one id shared stands alone.
type ManagedBy []string

// PullRequests holds the conventions for PRs opened against the repo.
type PullRequests struct {
	Title        string   `yaml:"title"`
	BranchPrefix string   `yaml:"branchPrefix"`
	Labels       []string `yaml:"labels"`
	BotLabels    []string `yaml:"botLabels"`
	PushTo       string   `yaml:"pushTo"`
}

// Branches is the repo's branch layout: one block, or a list of blocks each
// covering its own lines, for a repo that works one way for some lines and
// another way for others.
type Branches []BranchBlock

// BranchBlock is how the releases of some lines are laid out over branches.
type BranchBlock struct {
	ID     string   `yaml:"id"`     // names the block in output
	Layout string   `yaml:"layout"` // single, perLine or stageBranches
	Stages []string `yaml:"stages"` // for a layout whose stages are branches
	// Branch is the branch of each stage, shared by every line of the block, for
	// the stageBranches layout.
	Branch map[string]string `yaml:"branch"`
	// Lines are the lines of the block: for stageBranches, line ids only.
	Lines []BranchLine `yaml:"lines"`
	// Intake is the receiving repo's rules for what lands on the block's branches.
	Intake *Intake `yaml:"intake"`
}

// Intake is how an artifact of a kind lands on a block's branches.
type Intake struct {
	HelmChart *HelmChartIntake `yaml:"helmChart"`
}

// HelmChartIntake is how a helmChart lands: where its base version is kept.
type HelmChartIntake struct {
	Version IntakePlace `yaml:"version"`
}

// IntakePlace is a place in the receiving repo: a file and a key, templates over
// <% chart %>, and the format.
type IntakePlace struct {
	File   string `yaml:"file"`
	Key    string `yaml:"key"`
	Format string `yaml:"format"`
}

// Lines is every line the blocks list, in the order written. A line of a
// stageBranches block has the block's branch for each stage.
func (b Branches) Lines() []BranchLine {
	var out []BranchLine
	for _, block := range b {
		for _, bl := range block.Lines {
			if block.Layout == LayoutStageBranches {
				bl.Branch = &Branch{Stages: block.Branch}
			}
			out = append(out, bl)
		}
	}
	return out
}

// Single reports whether every release is on the default branch: no block, or
// one block with the single layout.
func (b Branches) Single() bool {
	return len(b) == 0 || (len(b) == 1 && b[0].Layout == LayoutSingle)
}

// BlockOf returns the block that lists the line, or nil.
func (b Branches) BlockOf(line string) *BranchBlock {
	for i := range b {
		for _, bl := range b[i].Lines {
			if bl.Line == line {
				return &b[i]
			}
		}
	}
	return nil
}

// Layouts is the distinct layouts of the blocks, in order.
func (b Branches) Layouts() []string {
	var out []string
	for _, block := range b {
		if !slices.Contains(out, block.Layout) {
			out = append(out, block.Layout)
		}
	}
	return out
}

// Stages is the distinct stages of the blocks, in order.
func (b Branches) Stages() []string {
	var out []string
	for _, block := range b {
		for _, st := range block.Stages {
			if !slices.Contains(out, st) {
				out = append(out, st)
			}
		}
	}
	return out
}

// BranchLine is the branch of one Rancher line.
type BranchLine struct {
	Line string `yaml:"line"`
	// Branch is nil when the field is omitted, which means the default branch for
	// a line in development.
	Branch *Branch `yaml:"branch"`
}

// Branch is a line's branch in the forms it can be written: a string, an empty
// string (the line has no branch yet), or a map of stage to branch.
type Branch struct {
	Name   string            // a single branch; empty with no Stages means no branch yet
	Stages map[string]string // a branch for each stage
}
