package workflows

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/platform/git"
	"github.com/rancher/orbs-automation/internal/tagscheme"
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
func NewResolver(host Host, g *chain.Graph, goReleases GoReleases) Resolver {
	return &hostResolver{host: host, graph: g, goReleases: goReleases, tags: map[string]tagsResult{}}
}

type hostResolver struct {
	host       Host
	graph      *chain.Graph
	goReleases GoReleases
	tags       map[string]tagsResult
}

type tagsResult struct {
	tags []git.Tag
	err  error
}

// tagsOf is the tags of a repository, read from the host the first time.
func (r *hostResolver) tagsOf(ctx context.Context, slug string) ([]git.Tag, error) {
	if got, ok := r.tags[slug]; ok {
		return got.tags, got.err
	}
	refs, err := r.host.UpstreamRefs(ctx, slug)
	if err != nil {
		err = fmt.Errorf("read the tags of %s: %w", slug, err)
	}
	r.tags[slug] = tagsResult{refs.Tags, err}
	return refs.Tags, err
}

// K3s is the newest stable release of the k3s Stream whose tags are of the minor.
func (r *hostResolver) K3s(ctx context.Context, minor string) (string, error) {
	p := r.graph.Project(K3sRepo)
	if p == nil {
		return "", fmt.Errorf("the config has no Project for %s, so there is no k3s release of %s", K3sRepo, minor)
	}
	for _, st := range p.Streams() {
		if !st.TagMatches("v" + minor + ".0+k3s1") {
			continue
		}
		return r.newestOf(ctx, st)
	}
	return "", fmt.Errorf("no Stream of %s has the tags of Kubernetes %s", K3sRepo, minor)
}

// Gero is the newest stable release of gero's Project.
func (r *hostResolver) Gero(ctx context.Context) (string, error) {
	p := r.graph.Project(GeroRepo)
	if p == nil {
		return "", fmt.Errorf("the config has no Project for %s", GeroRepo)
	}
	st, err := p.OnlyStream()
	if err != nil {
		return "", err
	}
	return r.newestOf(ctx, st)
}

// newestOf is the newest stable tag of a stream, by its scheme.
func (r *hostResolver) newestOf(ctx context.Context, st *chain.Stream) (string, error) {
	scheme, err := tagscheme.ForStream(st)
	if err != nil {
		return "", err
	}
	tags, err := r.tagsOf(ctx, st.Project().Slug())
	if err != nil {
		return "", err
	}
	newest := scheme.Latest(tags, "").Stable
	if newest == nil {
		return "", fmt.Errorf("%s has no stable release of %s", st.Project().Slug(), st.Name())
	}
	return newest.Name, nil
}

// Action is the newest stable release of the repository within what accepts
// names, v6 holding v6.1.0 and v6.0 holding v6.0.2, else the tag accepts itself,
// for a repository that moves a tag such as v3 and makes no release under it.
func (r *hostResolver) Action(ctx context.Context, repo, accepts string) (Pin, error) {
	tags, err := r.tagsOf(ctx, repo)
	if err != nil {
		return Pin{}, err
	}
	var within []git.Tag
	var exact *git.Tag
	for i, t := range tags {
		switch {
		case t.Name == accepts:
			exact = &tags[i]
		case strings.HasPrefix(t.Name, accepts+"."):
			within = append(within, t)
		}
	}
	if newest := git.LatestReleases(within, "*").Stable; newest != nil {
		return Pin{Commit: newest.Commit, Version: newest.Name}, nil
	}
	if exact != nil {
		return Pin{Commit: exact.Commit, Version: exact.Name}, nil
	}
	return Pin{}, fmt.Errorf("%s has no stable release of %s", repo, accepts)
}

// GoPatch is the newest patch of a Go minor, from the Go releases.
func (r *hostResolver) GoPatch(ctx context.Context, minor string) (string, error) {
	if r.goReleases == nil {
		return "", errors.New("there is no list of Go releases to find its patch in: add a toolchain line to go.mod")
	}
	return r.goReleases.NewestPatch(ctx, minor)
}
