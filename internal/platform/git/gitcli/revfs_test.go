package gitcli

import (
	"io"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRevFSReadsTheFilesOfARevision(t *testing.T) {
	dir := clone(t, upstream(t))
	write(t, dir, "build.yaml", "image: edited\n")
	fsys := RevFS(ctx, dir, "upstream/release/v1")

	got, err := fs.ReadFile(fsys, "build.yaml")
	require.NoError(t, err)
	assert.Equal(t, "image: old\n", string(got))

	f, err := fsys.Open("app/gen.go")
	require.NoError(t, err)
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	require.NoError(t, err)
	assert.Equal(t, "gen.go", info.Name())
	assert.Equal(t, int64(len("package app\n")), info.Size())
	assert.False(t, info.IsDir())
	body, err := io.ReadAll(f)
	require.NoError(t, err)
	assert.Equal(t, "package app\n", string(body))
}

func TestRevFSOfAMissingFileIsNotExistAndAnInvalidNameIsRefused(t *testing.T) {
	fsys := RevFS(ctx, clone(t, upstream(t)), "upstream/main")

	_, err := fs.ReadFile(fsys, "app/gen.go")
	require.ErrorIs(t, err, fs.ErrNotExist)

	_, err = fsys.Open("../build.yaml")
	require.ErrorIs(t, err, fs.ErrInvalid)
}
