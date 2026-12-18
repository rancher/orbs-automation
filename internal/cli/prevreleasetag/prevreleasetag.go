// Package prevreleasetag holds the logic of gero repo prev-release-tag: the
// release a new SemVer tag follows, for the start of a changelog. It is
// framework-free: cmd/ owns the cobra wiring.
package prevreleasetag

import (
	"errors"

	"github.com/rancher/orbs-automation/internal/gero/clicfg"
)

// ErrNotSemver is returned when the next tag given is not SemVer.
var ErrNotSemver = errors.New("not a SemVer tag")

// Repository is what the command reads from the repository. It is defined here,
// where it is consumed, so tests can use a fake.
type Repository interface {
	// NearestTagged walks first parents from HEAD and returns the names of the
	// first commit's tags that keep accepts, only those.
	NearestTagged(keep func(name string) bool) ([]string, error)
	// NewestFirst lists every tag name.
	NewestFirst() ([]string, error)
}

// Resolve returns the previous release for next, or with next empty the
// highest SemVer tag of the nearest tagged commit, reading the repository found
// from cwd upward. No previous release is "" and no error.
func Resolve(_ clicfg.Settings, _, next string) (string, error) {
	return resolve(next, nil)
}

func resolve(_ string, _ func() (Repository, error)) (string, error) {
	return "", nil
}

// Render formats prev as the one prev_release_tag line.
func Render(_ string) string {
	return ""
}
