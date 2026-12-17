package gitcli

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRevCommitResolvesARevisionOfTheClone(t *testing.T) {
	dir := clone(t, upstream(t))
	head, err := inDir(ctx, dir, "rev-parse", "HEAD")
	require.NoError(t, err)
	release, err := inDir(ctx, dir, "rev-parse", "upstream/release/v1")
	require.NoError(t, err)

	for rev, want := range map[string]string{"HEAD": head, "main": head, "upstream/release/v1": release, head[:12]: head} {
		got, ok, err := RevCommit(ctx, dir, rev)
		require.NoError(t, err, rev)
		assert.True(t, ok, rev)
		assert.Equal(t, want[:40], got, rev)
	}
}

func TestRevCommitOfARevisionTheCloneLacksIsNotFound(t *testing.T) {
	dir := clone(t, upstream(t))

	for _, rev := range []string{"nope", "upstream/nope", "--all"} {
		_, ok, err := RevCommit(ctx, dir, rev)
		require.NoError(t, err, rev)
		assert.False(t, ok, rev)
	}
}
