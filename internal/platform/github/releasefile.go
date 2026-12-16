package github

import (
	"context"
	"net/http"
)

// ReleaseFile reads a file of a GitHub release at its download address,
// https://github.com/<owner>/<name>/releases/download/<tag>/<file>.
func ReleaseFile(ctx context.Context, client *http.Client, token, fileURL string) ([]byte, error) {
	return nil, nil
}
