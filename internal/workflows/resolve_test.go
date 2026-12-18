package workflows

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/chain/chaintest"
	"github.com/rancher/orbs-automation/internal/platform/git"
)

// fakeHost is the tags of each repository, and how often each was asked for.
type fakeHost struct {
	tags  map[string][]string
	asked map[string]int
}

func (h *fakeHost) UpstreamRefs(_ context.Context, slug string) (git.Refs, error) {
	h.asked[slug]++
	names, ok := h.tags[slug]
	if !ok {
		return git.Refs{}, errors.New("no such repository")
	}
	var refs git.Refs
	for _, n := range names {
		refs.Tags = append(refs.Tags, git.Tag{Name: n, Commit: "commit-of-" + n})
	}
	return refs, nil
}

type fakeGo map[string]string

func (g fakeGo) NewestPatch(_ context.Context, minor string) (string, error) {
	if v, ok := g[minor]; ok {
		return v, nil
	}
	return "", errors.New("no such minor")
}

func resolverGraph(t *testing.T) *chain.Graph {
	t.Helper()
	return chaintest.Load(t,
		chaintest.Doc("Project", "k3s", "", "  repo: {name: k3s-io/k3s, external: true}\n  branches: {layout: single}\n"),
		chaintest.Doc("Stream", "k3s-1-31", "{project: k3s}", "  scheme: semver\n  tagPattern: \"v1.31.*\"\n  universal: true\n"),
		chaintest.Doc("Stream", "k3s-1-32", "{project: k3s}", "  scheme: semver\n  tagPattern: \"v1.32.*\"\n  universal: true\n"),
		chaintest.Doc("Project", "orbs-automation", "", "  repo: {name: rancher/orbs-automation, managedBy: orbs}\n  branches: {layout: single}\n"),
		chaintest.Doc("Stream", "orbs-automation", "{project: orbs-automation}", "  scheme: semver\n  tagPattern: \"v*\"\n  universal: true\n"),
	)
}

func newHost() *fakeHost {
	return &fakeHost{asked: map[string]int{}, tags: map[string][]string{
		K3sRepo:                          {"v1.31.13+k3s1", "v1.31.14+k3s1", "v1.31.15-rc1+k3s1", "v1.32.1+k3s1"},
		GeroRepo:                         {"v0.3.0", "v0.4.1", "v0.5.0-rc1"},
		"actions/checkout":               {"v5.9.9", "v6", "v6.0.0", "v6.0.2", "v6.1.0", "v7.0.0-beta.1"},
		"rancher-eio/read-vault-secrets": {"v2", "v3"},
	}}
}

func TestTheK3sLookupIsTheNewestStableReleaseOfTheMinor(t *testing.T) {
	r := NewResolver(newHost(), resolverGraph(t), nil)

	got, err := r.K3s(ctx, "1.31")

	require.NoError(t, err)
	assert.Equal(t, "v1.31.14+k3s1", got)
}

func TestTheK3sLookupOfAMinorWithNoStreamIsAnError(t *testing.T) {
	_, err := NewResolver(newHost(), resolverGraph(t), nil).K3s(ctx, "1.40")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "1.40")
}

func TestGeroIsItsNewestStableRelease(t *testing.T) {
	got, err := NewResolver(newHost(), resolverGraph(t), nil).Gero(ctx)

	require.NoError(t, err)
	assert.Equal(t, "v0.4.1", got)
}

func TestAnActionIsPinnedToTheNewestStableReleaseItAccepts(t *testing.T) {
	tests := map[string]struct{ repo, accepts, version string }{
		"a major":                              {"actions/checkout", "v6", "v6.1.0"},
		"a minor":                              {"actions/checkout", "v6.0", "v6.0.2"},
		"a release":                            {"actions/checkout", "v6.0.0", "v6.0.0"},
		"a moving tag with no semver releases": {"rancher-eio/read-vault-secrets", "v3", "v3"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := NewResolver(newHost(), resolverGraph(t), nil).Action(ctx, tt.repo, tt.accepts)

			require.NoError(t, err)
			assert.Equal(t, Pin{Commit: "commit-of-" + tt.version, Version: tt.version}, got)
		})
	}
}

func TestAnActionWithNoReleaseItAcceptsIsAnError(t *testing.T) {
	r := NewResolver(newHost(), resolverGraph(t), nil)

	_, err := r.Action(ctx, "actions/checkout", "v8")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "v8")

	_, err = r.Action(ctx, "actions/gone", "v1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "actions/gone")
}

func TestEachRepositoryTagsAreReadOnce(t *testing.T) {
	host := newHost()
	r := NewResolver(host, resolverGraph(t), nil)

	for range 2 {
		_, err := r.Action(ctx, "actions/checkout", "v6")
		require.NoError(t, err)
		_, err = r.K3s(ctx, "1.31")
		require.NoError(t, err)
	}

	assert.Equal(t, map[string]int{"actions/checkout": 1, K3sRepo: 1}, host.asked)
}

func TestAGoPatchComesFromTheGoReleases(t *testing.T) {
	got, err := NewResolver(newHost(), resolverGraph(t), fakeGo{"1.26": "go1.26.2"}).GoPatch(ctx, "1.26")

	require.NoError(t, err)
	assert.Equal(t, "go1.26.2", got)
}
