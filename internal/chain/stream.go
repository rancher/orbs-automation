package chain

import (
	"path"
	"strings"

	"github.com/rancher/orbs-automation/internal/apis/lines"
	"github.com/rancher/orbs-automation/internal/apis/v1alpha3"
	"github.com/rancher/orbs-automation/internal/platform/semver"
)

// Stream is what a project releases.
type Stream struct {
	Doc       *v1alpha3.Stream
	project   *Project
	artifacts []*Artifact
}

// Name is the name of the document.
func (s *Stream) Name() string { return s.Doc.Name }

// Artifacts returns what each release of the stream produces, in the order read.
func (s *Stream) Artifacts() []*Artifact { return s.artifacts }

// Project is the project that releases the stream.
func (s *Stream) Project() *Project { return s.project }

// Scheme is how the stream's releases are listed and ordered.
func (s *Stream) Scheme() string { return s.Doc.Spec.Scheme }

// TagPattern is the glob a release's tag matches.
func (s *Stream) TagPattern() string { return s.Doc.Spec.TagPattern }

// TagPrefix is the prefix of a tag that its stream's pattern puts before the
// version: the pattern up to its last slash, when the tag starts with it (a module
// in a subdirectory is tagged helmtools/v0.1.2), and none otherwise.
func TagPrefix(pattern, tag string) string {
	if i := strings.LastIndex(pattern, "/"); i >= 0 && strings.HasPrefix(tag, pattern[:i+1]) {
		return pattern[:i+1]
	}
	return ""
}

// BareTag is a tag without the prefix a pattern puts before it: what a Go module
// is required at.
func BareTag(pattern, tag string) string {
	return strings.TrimPrefix(tag, TagPrefix(pattern, tag))
}

// Version is the version of a release whose tag a pattern matches: the tag without
// the pattern's prefix and without a leading v.
func Version(pattern, tag string) string {
	return strings.TrimPrefix(BareTag(pattern, tag), "v")
}

// BareTag is a tag without the prefix of the stream: what a Go module is
// required at.
func (s *Stream) BareTag(tag string) string { return BareTag(s.Doc.Spec.TagPattern, tag) }

// Version is the version of a release of the stream: its tag without the stream's
// prefix (helmtools/v0.1.2 has helmtools/) and without a leading v.
func (s *Stream) Version(tag string) string { return Version(s.Doc.Spec.TagPattern, tag) }

// HasRelease reports whether a value a holding read is a release of the stream: a
// tag of it, or a tag without the prefix a Go module goes without.
func (s *Stream) HasRelease(value string) bool {
	if s.TagMatches(value) {
		return true
	}
	pattern := s.TagPattern()
	if i := strings.LastIndex(pattern, "/"); i >= 0 {
		return s.TagMatches(pattern[:i+1] + value)
	}
	return false
}

// TagMatches reports whether a tag is a release of the stream: it matches the
// pattern and none of the excludes.
func (s *Stream) TagMatches(tag string) bool {
	if ok, _ := path.Match(s.Doc.Spec.TagPattern, tag); !ok {
		return false
	}
	for _, ex := range s.Doc.Spec.TagExclude {
		if ok, _ := path.Match(ex, tag); ok {
			return false
		}
	}
	return true
}

// Series is the version series of a line, such as 0.9.x. ok is false when the
// stream does not list the line or lists it with no series.
func (s *Stream) Series(line string) (series string, ok bool) {
	for _, l := range s.Doc.Spec.Lines {
		if lines.Normalize(l.Line) == lines.Normalize(line) {
			return l.Series, l.Series != ""
		}
	}
	return "", false
}

// Floor is the chart major of a line of a chartVersion stream, the major charts
// gives a chart whose floor is the line. ok is false when the stream does not list
// the line or gives it no floor.
func (s *Stream) Floor(line string) (major int, ok bool) {
	if s.Doc.Spec.Scheme != v1alpha3.SchemeChartVersion {
		return 0, false
	}
	for _, l := range s.Doc.Spec.Lines {
		if lines.Normalize(l.Line) == lines.Normalize(line) {
			return l.Floor, l.Floor > 0
		}
	}
	return 0, false
}

// Serves reports whether releases of the stream are for the line: it is
// universal, or it lists the line.
func (s *Stream) Serves(line string) bool {
	if s.Doc.Spec.Universal {
		return true
	}
	for _, l := range s.Doc.Spec.Lines {
		if lines.Normalize(l.Line) == lines.Normalize(line) {
			return true
		}
	}
	return false
}

// Stages are the stages of the stream: those written, else its scheme's, which for
// a chart is the stages of the project's branches.
func (s *Stream) Stages() []v1alpha3.Stage {
	return s.Doc.EffectiveStages(s.project.Doc.Spec.Branches.Stages())
}

// LineOf returns the line a tag is of, for a stream whose lines are version
// series: the line whose series holds the tag's version, or for a chart version
// the line whose floor is its major. ok is false for a tag in no series or of no
// floor, for a universal stream, and for a calver stream, whose tag carries its
// line and is read by the tag scheme.
func (s *Stream) LineOf(tag string) (line string, ok bool) {
	if s.Doc.Spec.Universal || s.Doc.Spec.Scheme == v1alpha3.SchemeCalverLineStage {
		return "", false
	}
	if s.Doc.Spec.Scheme == v1alpha3.SchemeChartVersion {
		v, ok := semver.Parse(tag)
		if !ok {
			return "", false
		}
		for _, l := range s.Doc.Spec.Lines {
			if l.Floor > 0 && uint64(l.Floor) == v.Major {
				return l.Line, true
			}
		}
		return "", false
	}
	for _, l := range s.Doc.Spec.Lines {
		if l.Series != "" && semver.InSeries(tag, l.Series) {
			return l.Line, true
		}
	}
	return "", false
}

// Lines returns the ids of the lines the stream lists, as written; none for a
// universal stream.
func (s *Stream) Lines() []string {
	var ids []string
	for _, l := range s.Doc.Spec.Lines {
		ids = append(ids, l.Line)
	}
	return ids
}

// Universal reports whether any release of the stream serves every line.
func (s *Stream) Universal() bool { return s.Doc.Spec.Universal }

// RequiresPrerelease reports whether a stable release of a version follows a
// prerelease of it.
func (s *Stream) RequiresPrerelease() bool { return s.Doc.Spec.RequiresPrerelease }

// AllowRetag reports whether the stream may have a new tag on a commit that
// already has the line's newest tag.
func (s *Stream) AllowRetag() bool { return s.Doc.Spec.AllowRetag }
