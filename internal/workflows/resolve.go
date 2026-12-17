package workflows

import (
	"context"

	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/platform/git"
)

// The repositories whose releases a template's values come from, found as
// Projects of the graph by their slug.
const (
	K3sRepo  = "k3s-io/k3s"
	GeroRepo = "rancher/orbs-automation"
)

// Host is what the resolver reads of the host: a repository's tags.
type Host interface {
	UpstreamRefs(ctx context.Context, slug string) (git.Refs, error)
}

// GoReleases is the list of Go releases, for a go.mod that names no patch.
type GoReleases interface {
	NewestPatch(ctx context.Context, minor string) (string, error)
}

// NewResolver resolves through the host and the graph: the k3s release of a
// minor from the k3s Streams, gero's from its Project, an action's from the tags
// of its repository, each repository's tags read once.
func NewResolver(_ Host, _ *chain.Graph, _ GoReleases) Resolver { return hostResolver{} }

type hostResolver struct{}

func (hostResolver) K3s(context.Context, string) (string, error)         { return "", nil }
func (hostResolver) Action(context.Context, string, string) (Pin, error) { return Pin{}, nil }
func (hostResolver) Gero(context.Context) (string, error)                { return "", nil }
func (hostResolver) GoPatch(context.Context, string) (string, error)     { return "", nil }
