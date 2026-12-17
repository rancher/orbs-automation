package appconfig

import (
	"bytes"
	"fmt"
	"io/fs"

	"github.com/rancher/orbs-automation/internal/apis/meta"
	"github.com/rancher/orbs-automation/internal/apis/v1alpha3"
	"github.com/rancher/orbs-automation/internal/platform/config"
)

// RepoFile is the name of a repo's own config, at the root of the repo.
const RepoFile = "gero.yaml"

// LoadRepo reads a repo's own config, RepoFile at the root of fsys, and returns
// its WorkflowsConfig, decoded, defaulted and validated. A repo's config holds
// that one document of config.gero/v1alpha3 and no other kind, as the graph and
// the mechanics are central (docs/specs/APP_CONFIG.md). The Report has the
// findings, errors and warnings; the WorkflowsConfig is nil unless it has no
// error.
//
// Each document's kind is checked before any is decoded, so a document of
// another kind is reported as one, not by the rules of its kind.
func LoadRepo(fsys fs.FS, ctx config.Context) (*v1alpha3.WorkflowsConfig, config.Report) {
	var rep config.Report
	fail := func(doc int, format string, args ...any) {
		rep.Findings = append(rep.Findings, config.Finding{Source: RepoFile, Doc: doc, Msg: fmt.Sprintf(format, args...)})
	}
	data, err := fs.ReadFile(fsys, RepoFile)
	if err != nil {
		fail(0, "%v", err)
		return nil, rep
	}
	for i, kind := range meta.DocumentKinds(bytes.NewReader(data)) {
		if kind != v1alpha3.KindWorkflowsConfig {
			fail(i+1, "a repo's %s holds only WorkflowsConfig, not %s: the graph and the mechanics are central config", RepoFile, kindName(kind))
		}
	}
	if rep.Err() != nil {
		return nil, rep
	}

	scheme := meta.NewScheme()
	v1alpha3.AddRepoToScheme(scheme)
	objs, rep := scheme.DecodeReport(bytes.NewReader(data), RepoFile, ctx)
	if rep.Err() != nil {
		return nil, rep
	}
	switch len(objs) {
	case 1:
		return objs[0].(*v1alpha3.WorkflowsConfig), rep
	case 0:
		fail(0, "it has no WorkflowsConfig")
	default:
		fail(0, "it holds one WorkflowsConfig, not %d", len(objs))
	}
	return nil, rep
}

func kindName(kind string) string {
	if kind == "" {
		return "a document with no kind"
	}
	return kind
}
