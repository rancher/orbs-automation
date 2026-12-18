package gitcli

import (
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadFileAtReadsWhatACommitHoldsAndNotTheCheckout(t *testing.T) {
	dir := clone(t, upstream(t))
	write(t, dir, "build.yaml", "image: edited\n")

	got, err := ReadFileAt(ctx, dir, "upstream/main", "build.yaml")
	require.NoError(t, err)
	assert.Equal(t, "image: old\n", string(got))

	got, err = ReadFileAt(ctx, dir, "upstream/release/v1", "app/gen.go")
	require.NoError(t, err)
	assert.Equal(t, "package app\n", string(got))
}

func TestReadFileAtOfAPathTheCommitLacksIsNotExist(t *testing.T) {
	dir := clone(t, upstream(t))

	_, err := ReadFileAt(ctx, dir, "upstream/main", "app/gen.go")

	require.ErrorIs(t, err, fs.ErrNotExist)
	assert.Contains(t, err.Error(), "app/gen.go")
}

func TestReadFileAtOfADirectoryOrAMissingRevisionIsAnError(t *testing.T) {
	dir := clone(t, upstream(t))

	_, err := ReadFileAt(ctx, dir, "upstream/release/v1", "app")
	require.Error(t, err)
	assert.NotErrorIs(t, err, fs.ErrNotExist)

	_, err = ReadFileAt(ctx, dir, "upstream/release/v1", "app/")
	require.Error(t, err, "a directory written with its slash is not its first file")

	_, err = ReadFileAt(ctx, dir, "upstream/nope", "build.yaml")
	require.Error(t, err)
	assert.NotErrorIs(t, err, fs.ErrNotExist)
}
