package workspace

import (
	"context"

	"github.com/rancher/orbs-automation/internal/platform/git"
)

// UpstreamRefs lists the tags and branches of the repository slug (owner/name)
// on its host: each tag with its commit and the head commit of each branch. It
// reads the host and not any local clone, so it is as fresh as the remote. It
// reads anonymously and sends a token only when the host asks for one, which a
// private repository does. It is one network call.
func (w *Workspace) UpstreamRefs(ctx context.Context, slug string) (git.Refs, error) {
	host, token := w.credentials()
	return w.remoteRefs(ctx, "https://"+host+"/"+slug+".git", token)
}

// UpstreamFile reads one file of the repository slug (owner/name) at ref, a
// commit or a branch, from its host, so it is what the remote has and not what
// a local clone last fetched. A commit from UpstreamRefs is the exact version.
// It reads anonymously and sends a token only when the host answers 404, which a
// private repository does. It is one network call.
func (w *Workspace) UpstreamFile(ctx context.Context, slug, ref, path string) ([]byte, error) {
	host, token := w.credentials()
	return w.remoteFile(ctx, host, token, slug, ref, path)
}

// ReadReleaseFile reads a file of a producer's release at its download address,
// such as a chart archive whose annotation gives a landing its floor. The engine
// Bump builds reads a release's files through it.
func (w *Workspace) ReadReleaseFile(ctx context.Context, url string) ([]byte, error) {
	_, token := w.credentials()
	return w.releaseFile(ctx, token, url)
}
