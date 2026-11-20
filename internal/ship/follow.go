package ship

import (
	"context"

	"github.com/rancher/orbs-automation/internal/chain"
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

// Follows reads what the holder holds of the branches of each project it follows.
func Follows(ctx context.Context, ws Reader, holder *chain.Project) ([]Followed, error) {
	return nil, nil
}
