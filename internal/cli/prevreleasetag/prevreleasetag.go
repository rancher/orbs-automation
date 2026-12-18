// Package prevreleasetag holds the logic of gero repo prev-release-tag: the
// release a new SemVer tag follows, for the start of a changelog. It is
// framework-free: cmd/ owns the cobra wiring.
package prevreleasetag

import (
	"errors"
	"fmt"

	"github.com/rancher/orbs-automation/internal/gero/clicfg"
	"github.com/rancher/orbs-automation/internal/platform/semver"
	"github.com/rancher/orbs-automation/internal/workspace"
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
func Resolve(s clicfg.Settings, cwd, next string) (string, error) {
	ws := workspace.Open(s, cwd)
	return resolve(next, func() (Repository, error) {
		r, err := ws.Current()
		if err != nil {
			return nil, err
		}
		return r, nil
	})
}

func resolve(next string, open func() (Repository, error)) (string, error) {
	var nextV semver.Version
	if next != "" {
		v, ok := semver.Parse(next)
		if !ok {
			return "", fmt.Errorf("%w: %q", ErrNotSemver, next)
		}
		nextV = v
	}
	r, err := open()
	if err != nil {
		return "", err
	}
	if next == "" {
		names, err := r.NearestTagged(isSemver)
		if err != nil {
			return "", err
		}
		prev, _ := semver.Highest(names)
		return prev, nil
	}
	names, err := r.NewestFirst()
	if err != nil {
		return "", err
	}
	prev, _ := semver.PreviousRelease(nextV, names)
	return prev, nil
}

func isSemver(name string) bool {
	_, ok := semver.Parse(name)
	return ok
}

// Render formats prev as the one prev_release_tag line.
func Render(prev string) string {
	return "prev_release_tag=" + prev + "\n"
}
