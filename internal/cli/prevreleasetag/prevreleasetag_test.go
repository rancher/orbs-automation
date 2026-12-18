package prevreleasetag

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeRepo answers NearestTagged from the tags of the nearest commit, filtered
// by keep as the adapter does, and NewestFirst from every tag.
type fakeRepo struct {
	nearest    []string
	all        []string
	nearestErr error
	allErr     error
}

func (f fakeRepo) NearestTagged(keep func(string) bool) ([]string, error) {
	var out []string
	for _, n := range f.nearest {
		if keep(n) {
			out = append(out, n)
		}
	}
	return out, f.nearestErr
}

func (f fakeRepo) NewestFirst() ([]string, error) { return f.all, f.allErr }

func opens(r Repository) func() (Repository, error) {
	return func() (Repository, error) { return r, nil }
}

func TestResolve(t *testing.T) {
	tags := fakeRepo{
		nearest: []string{"v0.0.12-rc.5", "main-65e2134", "v0.0.12"},
		all:     []string{"v0.0.12", "v0.0.12-rc.5", "v0.0.11", "main-65e2134"},
	}
	tests := []struct {
		name string
		next string
		repo fakeRepo
		want string
	}{
		{"no argument: highest SemVer tag of the nearest tagged commit", "", tags, "v0.0.12"},
		{"argument: previous release by version", "v0.0.13-rc.1", tags, "v0.0.12"},
		{"argument: a stable follows the previous stable", "v0.0.12", tags, "v0.0.11"},
		{"no argument, no SemVer tag: empty", "", fakeRepo{nearest: []string{"main-65e2134"}}, ""},
		{"argument, no previous release: empty", "v0.0.1", tags, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolve(tt.next, opens(tt.repo))

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestResolveErrors(t *testing.T) {
	boom := errors.New("boom")

	t.Run("argument not SemVer", func(t *testing.T) {
		_, err := resolve("main-65e2134", opens(fakeRepo{}))
		assert.ErrorIs(t, err, ErrNotSemver)
	})
	t.Run("repository not opened", func(t *testing.T) {
		_, err := resolve("", func() (Repository, error) { return nil, boom })
		assert.ErrorIs(t, err, boom)
	})
	t.Run("nearest tags not read", func(t *testing.T) {
		_, err := resolve("", opens(fakeRepo{nearestErr: boom}))
		assert.ErrorIs(t, err, boom)
	})
	t.Run("tags not listed", func(t *testing.T) {
		_, err := resolve("v1.0.0", opens(fakeRepo{allErr: boom}))
		assert.ErrorIs(t, err, boom)
	})
}

func TestRender(t *testing.T) {
	assert.Equal(t, "prev_release_tag=v0.0.12\n", Render("v0.0.12"))
	assert.Equal(t, "prev_release_tag=\n", Render(""), "no previous release keeps the line")
}
