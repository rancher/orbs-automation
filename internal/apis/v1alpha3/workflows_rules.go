package v1alpha3

import (
	"fmt"
	"path"
	"strings"

	"github.com/rancher/orbs-automation/internal/platform/config"
)

// WorkflowsDir is where a workflow is written on a branch when its path is left
// out.
const WorkflowsDir = ".github/workflows"

// SetDefaults gives each workflow its path: WorkflowsDir and the template's name,
// less .tmpl.
func (w *WorkflowsConfig) SetDefaults() {
	for i := range w.Spec.Workflows {
		wf := &w.Spec.Workflows[i]
		if wf.Path == "" && wf.Template != "" {
			wf.Path = path.Join(WorkflowsDir, strings.TrimSuffix(path.Base(wf.Template), ".tmpl"))
		}
	}
}

// Validate checks each workflow: a template, a path inside the repo, lines in
// order, and no two workflows writing one path for a line they share.
func (w *WorkflowsConfig) Validate(_ config.Context, r *config.Report) {
	if len(w.Spec.Workflows) == 0 {
		r.Errorf("spec.workflows", "name at least one workflow")
	}
	for i, wf := range w.Spec.Workflows {
		at := fmt.Sprintf("spec.workflows[%d]", i)
		if wf.Template == "" {
			r.Errorf(at+".template", "template is required")
		} else if !inRepo(wf.Template) {
			r.Errorf(at+".template", "%q must be a relative path inside the repo", wf.Template)
		}
		if wf.Path != "" && !inRepo(wf.Path) {
			r.Errorf(at+".path", "%q must be a relative path inside the repo", wf.Path)
		}
		checkRange(r, at+".lines", wf.Lines)
		for j, earlier := range w.Spec.Workflows[:i] {
			if wf.Path != "" && path.Clean(earlier.Path) == path.Clean(wf.Path) && earlier.Lines.Overlaps(wf.Lines) {
				r.Errorf(at+".path", "%s is also written by spec.workflows[%d] for a line they share: give them lines that do not overlap", wf.Path, j)
			}
		}
	}
}

// inRepo reports whether p is a relative, slash-separated path that stays inside
// the repo.
func inRepo(p string) bool {
	return !path.IsAbs(p) && p != ".." && !strings.HasPrefix(path.Clean(p), "../")
}
