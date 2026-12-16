package v1alpha3

import (
	"fmt"
	"path"
	"strings"

	"github.com/rancher/orbs-automation/internal/platform/config"
	"github.com/rancher/orbs-automation/internal/platform/templates"
)

// The kinds of artifact, and the registries an image may name.
const (
	ArtifactImage = "image"
	ArtifactFile  = "file"
	// ArtifactHelmChart is a file of the release that is a packaged Helm chart.
	ArtifactHelmChart = "helmChart"
	ArtifactGoMod     = "gomod"

	RegistryDockerHub       = "dockerhub"
	RegistryPrimeStaging    = "prime-staging"
	RegistryPrimeProduction = "prime-production"
)

// fileNameVars are the variables the name of a file may use.
var fileNameVars = []string{"tag", "version"}

// helmChartFile is the file of a release that is a Helm chart's package, by Helm's
// own naming, when the Artifact does not say another.
const helmChartFile = "-{version}.tgz"

// SetDefaults fills the file a pin reads, for an Artifact that pins, and the file
// of a helmChart, Helm's package name for it. Its registries, when it names none,
// are the ones its release kind goes to, which a getter gives.
func (a *Artifact) SetDefaults() {
	if a.Spec.Kind == ArtifactHelmChart && a.Spec.File == "" && a.Spec.Name != "" {
		a.Spec.File = a.Spec.Name + helmChartFile
	}
	for i, p := range a.Spec.Parts {
		if a.Spec.Kind == ArtifactHelmChart && p.File == "" && p.Name != "" {
			a.Spec.Parts[i].File = p.Name + helmChartFile
		}
	}
	if len(RefList(a, "pins")) > 0 && a.Spec.Pins.File == "" {
		a.Spec.Pins.File = DefaultPinFile
	}
}

// Validate checks what an Artifact can alone: its kind, its name or its parts, the
// registries of an image and the range of lines that produce it.
func (a *Artifact) Validate(_ config.Context, r *config.Report) {
	spec := a.Spec
	kindOK := oneOf(r, "spec.kind", spec.Kind, ArtifactImage, ArtifactFile, ArtifactHelmChart, ArtifactGoMod)
	if len(spec.Parts) == 0 {
		validateThing(r, "spec", spec.Kind, kindOK, ArtifactPart{Name: spec.Name, File: spec.File, Registries: spec.Registries})
	} else {
		a.validateParts(r, kindOK)
	}
	a.validatePins(r, kindOK)
	checkRange(r, "spec.lines", spec.Lines)
}

// validateParts checks the parts of a partnered Artifact: two or more, each named
// once and each a thing of the Artifact's kind, in place of the Artifact's own.
func (a *Artifact) validateParts(r *config.Report, kindOK bool) {
	spec := a.Spec
	if spec.Name != "" {
		r.Errorf("spec.name", "is not given when the Artifact has parts: each part has its own")
	}
	if spec.File != "" {
		r.Errorf("spec.file", "is not given when the Artifact has parts: each part has its own")
	}
	if len(spec.Registries) > 0 {
		r.Errorf("spec.registries", "are not given when the Artifact has parts: each part has its own")
	}
	if len(spec.Parts) < 2 {
		r.Errorf("spec.parts", "has at least two: one thing is the Artifact's own name")
	}
	if len(RefList(a, "pins")) > 0 {
		r.Errorf("refs.pins", "an Artifact with parts pins nothing")
	}
	seen := map[string]bool{}
	for i, p := range spec.Parts {
		at := fmt.Sprintf("spec.parts[%d]", i)
		if p.Name != "" && seen[p.Name] {
			r.Errorf(at+".name", "%q is listed twice", p.Name)
			continue
		}
		seen[p.Name] = true
		validateThing(r, at, spec.Kind, kindOK, p)
	}
}

// validateThing checks one thing of a kind, at a path: an Artifact of one, or a
// part. Its name, its file for a helmChart, and its registries for an image.
func validateThing(r *config.Report, path, kind string, kindOK bool, t ArtifactPart) {
	switch {
	case t.Name == "":
		r.Errorf(path+".name", "is required")
	case kindOK && kind == ArtifactImage && strings.ContainsAny(t.Name, "{}"):
		r.Errorf(path+".name", "%q is a repository path and has no variables", t.Name)
	case kindOK && kind == ArtifactImage && strings.ContainsAny(t.Name, " \t"):
		r.Errorf(path+".name", "%q is a repository path and has no space", t.Name)
	case kindOK && kind == ArtifactGoMod && strings.ContainsAny(t.Name, "{} \t"):
		r.Errorf(path+".name", "%q is a module path and has no variables or space", t.Name)
	case kindOK && kind == ArtifactHelmChart && !slug.MatchString(t.Name):
		r.Errorf(path+".name", "%q must be a chart's name: lowercase letters, digits and dashes", t.Name)
	case kindOK && kind == ArtifactFile:
		if err := templates.Validate(t.Name, fileNameVars); err != nil {
			r.Errorf(path+".name", "%v", err)
		}
	}
	switch {
	case t.File != "" && kindOK && kind != ArtifactHelmChart:
		r.Errorf(path+".file", "is only for a %s", ArtifactHelmChart)
	case t.File != "" && kindOK:
		if err := templates.Validate(t.File, fileNameVars); err != nil {
			r.Errorf(path+".file", "%v", err)
		}
	}

	if len(t.Registries) > 0 && kindOK && kind != ArtifactImage {
		r.Errorf(path+".registries", "are only for an image")
	}
	seen := map[string]bool{}
	for i, reg := range t.Registries {
		at := fmt.Sprintf("%s.registries[%d]", path, i)
		if !oneOf(r, at, reg, RegistryDockerHub, RegistryPrimeStaging, RegistryPrimeProduction) {
			continue
		}
		if seen[reg] {
			r.Errorf(at, "%q is listed twice", reg)
		}
		seen[reg] = true
	}
}

// Things are the names of what the Artifact is: its parts' names, or its own.
func (a *Artifact) Things() []string {
	if len(a.Spec.Parts) == 0 {
		return []string{a.Spec.Name}
	}
	names := make([]string, len(a.Spec.Parts))
	for i, p := range a.Spec.Parts {
		names[i] = p.Name
	}
	return names
}

// Part returns the part of the name, and false when the Artifact has none.
func (a *Artifact) Part(name string) (ArtifactPart, bool) {
	for _, p := range a.Spec.Parts {
		if p.Name == name {
			return p, true
		}
	}
	return ArtifactPart{}, false
}

// validatePins checks a pin alone: only a Go module pins, the file it reads is a
// relative path inside the repo, and a file is named only when something is pinned.
// That what it pins is a Go module too, and that the pins do not circle, is
// checked across documents.
func (a *Artifact) validatePins(r *config.Report, kindOK bool) {
	pinned, file := RefList(a, "pins"), a.Spec.Pins.File
	if len(pinned) > 0 && kindOK && a.Spec.Kind != ArtifactGoMod {
		r.Errorf("refs.pins", "only a %s Artifact pins another, and this one is %s", ArtifactGoMod, a.Spec.Kind)
	}
	if len(pinned) == 0 {
		if file != "" {
			r.Errorf("spec.pins", "names the file %q and nothing is pinned: add refs.pins", file)
		}
		return
	}
	switch {
	case strings.ContainsAny(file, "{}"):
		r.Errorf("spec.pins.file", "%q is a path in the repo and has no variables", file)
	case path.IsAbs(file):
		r.Errorf("spec.pins.file", "%q must be relative to the repo", file)
	case path.Clean(file) == ".." || strings.HasPrefix(path.Clean(file), "../"):
		r.Errorf("spec.pins.file", "%q must stay inside the repo", file)
	}
}
