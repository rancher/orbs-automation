package ship

import (
	"context"
	"fmt"

	"github.com/rancher/orbs-automation/internal/apis/lines"
	"github.com/rancher/orbs-automation/internal/bump"
	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/platform/git"
)

// What a branch a project follows is, against the line of the project that follows it.
const (
	FollowCurrent       = "current"        // the branch is of the same line as the one that follows it
	FollowOtherLine     = "other line"     // the branch is of another line
	FollowUnknownBranch = "unknown branch" // no line or stage of the producer has that branch
)

// Followed is what one project holds of the branches of another that it follows: the
// read half of a holding of kind branch, with nothing written. Release holdings are
// the business of Holdings and Sources, and a commit holding is not read yet.
type Followed struct {
	Producer string   `json:"producer"` // the repository, owner/name
	Name     string   `json:"name"`     // its config name
	Error    string   `json:"error,omitempty"`
	Targets  []Follow `json:"targets,omitempty"`
}

// Follow is one branch of the holder and the branch of the producer it names.
type Follow struct {
	Line    string `json:"line,omitempty"` // the Rancher line of the holder's branch
	Branch  string `json:"branch"`         // the holder's branch
	Head    string `json:"head,omitempty"` // its head on the host
	Holding string `json:"holding"`
	File    string `json:"file,omitempty"`
	// Held is the branch of the producer the file names, with the line and stage the
	// producer's config gives it, and the commit at its head on the host.
	Held      string `json:"held,omitempty"`
	HeldLine  string `json:"heldLine,omitempty"`
	HeldStage string `json:"heldStage,omitempty"`
	HeldHead  string `json:"heldHead,omitempty"`
	Status    string `json:"status,omitempty"`
	Error     string `json:"error,omitempty"`
}

// Follows reads what the holder holds of the branches of each project it follows, for each
// of its release branches the holding is for. A project that follows none has none. A
// branch that cannot be read is an error of its own and the others are read all the same.
func Follows(ctx context.Context, ws Reader, holder *chain.Project) ([]Followed, error) {
	var order []*chain.Project
	byProducer := map[*chain.Project][]*chain.Holding{}
	for _, h := range holder.Held() {
		if h.Kind() != chain.HoldsBranch || h.Virtual() {
			continue
		}
		if _, ok := byProducer[h.Producer()]; !ok {
			order = append(order, h.Producer())
		}
		byProducer[h.Producer()] = append(byProducer[h.Producer()], h)
	}
	if len(order) == 0 {
		return nil, nil
	}
	holderRefs, holderErr := ws.UpstreamRefs(ctx, holder.Slug())
	var out []Followed
	for _, producer := range order {
		f := Followed{Producer: producer.Slug(), Name: producer.Name()}
		producerRefs, err := ws.UpstreamRefs(ctx, producer.Slug())
		switch {
		case holderErr != nil:
			f.Error = fmt.Sprintf("read the branches of %s: %v", holder.Slug(), holderErr)
		case err != nil:
			f.Error = fmt.Sprintf("read the branches of %s: %v", producer.Slug(), err)
		default:
			for _, h := range byProducer[producer] {
				f.Targets = append(f.Targets, followTargets(ctx, ws, holder, producer, h, holderRefs, producerRefs)...)
			}
		}
		out = append(out, f)
	}
	return out, nil
}

// followTargets reads one holding of the branch kind on each release branch of the holder
// that it is for.
func followTargets(ctx context.Context, ws Reader, holder, producer *chain.Project, h *chain.Holding, holderRefs, producerRefs git.Refs) []Follow {
	var out []Follow
	seen := map[string]bool{}
	for _, t := range holder.ReleaseTargets() {
		if t.Line == "" || t.Branch == "" || seen[t.Branch] || !h.AppliesTo(t.Line) {
			continue
		}
		seen[t.Branch] = true
		f := Follow{Line: t.Line, Branch: t.Branch, Holding: h.Name()}
		head, ok := holderRefs.Branch(t.Branch)
		if !ok {
			f.Error = fmt.Sprintf("%s has no branch %s", holder.Slug(), t.Branch)
			out = append(out, f)
			continue
		}
		f.Head = head.Commit
		file, held, err := bump.ReadValue(ctx, bump.HostTree(ws, holder.Slug(), head.Commit), h, t.Line, t.Branch)
		if err != nil {
			f.Error = err.Error()
			out = append(out, f)
			continue
		}
		f.File, f.Held = file, held
		if b, ok := producerRefs.Branch(held); ok {
			f.HeldHead = b.Commit
		}
		line, stage, known := producer.LineAndStageOfBranch(held)
		switch {
		case !known:
			f.Status = FollowUnknownBranch
		case lines.Normalize(line) == lines.Normalize(t.Line):
			f.HeldLine, f.HeldStage, f.Status = line, stage, FollowCurrent
		default:
			f.HeldLine, f.HeldStage, f.Status = line, stage, FollowOtherLine
		}
		out = append(out, f)
	}
	return out
}
