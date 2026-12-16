package github

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// ReleaseFile reads a file of a GitHub release at its download address,
// https://github.com/<owner>/<name>/releases/download/<tag>/<file>. As RawFile,
// it asks anonymously first and sends token only when the host answers 404, as a
// private repository's release does. Only github.com is supported.
func ReleaseFile(ctx context.Context, client *http.Client, token, fileURL string) ([]byte, error) {
	u, err := url.Parse(fileURL)
	if err != nil {
		return nil, fmt.Errorf("the release file %q: %w", fileURL, err)
	}
	if u.Scheme != "https" || u.Host != "github.com" {
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedHost, u.Host)
	}
	body, status, err := rawGet(ctx, client, fileURL, "")
	if err == nil && status == http.StatusNotFound && token != "" {
		body, status, err = rawGet(ctx, client, fileURL, token)
	}
	switch {
	case err != nil:
		return nil, err
	case status == http.StatusOK:
		return body, nil
	case status == http.StatusNotFound:
		return nil, fmt.Errorf("%w: %s", ErrFileNotFound, fileURL)
	}
	return nil, fmt.Errorf("read %s: %d %s", fileURL, status, http.StatusText(status))
}
