package workflowsclone

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rancher/orbs-automation/internal/bundlestore"
	"github.com/rancher/orbs-automation/internal/workspace"
)

func TestTheManifestNamesTheCentralConfigWithNoLocalPath(t *testing.T) {
	tests := map[string]struct {
		src  workspace.ConfigSource
		want string
	}{
		"a directory":          {workspace.ConfigSource{Dir: workspace.CentralConfigDir{Dir: "/home/someone/config"}}, "a local directory"},
		"a release":            {workspace.ConfigSource{Bundle: &bundlestore.Source{Tag: "v2026.12.3"}}, "bundle v2026.12.3"},
		"the one built in":     {workspace.ConfigSource{Bundle: &bundlestore.Source{Tag: "v2026.12.3", Embedded: true}}, "bundle v2026.12.3, built into gero"},
		"a file given by hand": {workspace.ConfigSource{Bundle: &bundlestore.Source{Tag: "v2026.12.3", File: "/home/someone/b.tar"}}, "bundle v2026.12.3, from a file"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tt.want, centralConfig(tt.src))
		})
	}
}
