package github

import (
	"context"
	"io/fs"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const chartPath = "/acme/prod/releases/download/v1.0.1/prod-1.0.1.tgz"

func TestReleaseFileReadsTheDownloadAnonymouslyFirst(t *testing.T) {
	host := &rawHost{files: map[string]string{chartPath: "archive"}}

	got, err := ReleaseFile(context.Background(), &http.Client{Transport: host}, "secret", "https://github.com"+chartPath)

	require.NoError(t, err)
	assert.Equal(t, "archive", string(got))
	require.Len(t, host.seen, 1)
	assert.Empty(t, host.seen[0].Header.Get("Authorization"), "no token for a public release")
}

func TestReleaseFileSendsTheTokenOnlyWhenTheHostAsks(t *testing.T) {
	host := &rawHost{files: map[string]string{chartPath: "archive"}, private: map[string]bool{chartPath: true}, token: "secret"}

	got, err := ReleaseFile(context.Background(), &http.Client{Transport: host}, "secret", "https://github.com"+chartPath)

	require.NoError(t, err)
	assert.Equal(t, "archive", string(got))
	assert.Len(t, host.seen, 2)
}

func TestReleaseFileRefuses(t *testing.T) {
	t.Run("a file the release does not have", func(t *testing.T) {
		_, err := ReleaseFile(context.Background(), &http.Client{Transport: &rawHost{}}, "", "https://github.com"+chartPath)

		assert.ErrorIs(t, err, fs.ErrNotExist)
	})
	t.Run("an address not on github.com", func(t *testing.T) {
		_, err := ReleaseFile(context.Background(), &http.Client{Transport: &rawHost{}}, "", "https://example.com"+chartPath)

		assert.ErrorIs(t, err, ErrUnsupportedHost)
	})
	t.Run("a host error", func(t *testing.T) {
		_, err := ReleaseFile(context.Background(), &http.Client{Transport: &rawHost{status: http.StatusBadGateway}}, "", "https://github.com"+chartPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "502")
	})
}
