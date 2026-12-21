package bump

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/platform/dockerfileedit"
	"github.com/rancher/orbs-automation/internal/platform/gomodedit"
	"github.com/rancher/orbs-automation/internal/platform/regexedit"
	"github.com/rancher/orbs-automation/internal/platform/semver"
	"github.com/rancher/orbs-automation/internal/platform/templates"
	"github.com/rancher/orbs-automation/internal/platform/yamledit"
	"github.com/rancher/orbs-automation/internal/tagscheme"
)

// ErrFormatNotBuilt is returned for a holding whose format gero cannot read or write
// yet.
var ErrFormatNotBuilt = errors.New("format not built")

// A format reads the value at a key in a file and replaces it, leaving the rest of
// the file as it was. Only the formats here are built: a holding in another one is
// refused with ErrFormatNotBuilt.
type format struct {
	get func(src []byte, key string) (string, error)
	set func(src []byte, key, value string) (out []byte, old string, err error)
}

var formats = map[string]format{
	"yaml":       {get: yamledit.Get, set: yamledit.Set},
	"dockerfile": {get: dockerfileedit.Get, set: dockerfileedit.Set},
	"gomod":      {get: gomodedit.Get, set: gomodedit.Set},
	"regex":      {get: regexedit.Get, set: regexedit.Set},
}

// ReleaseOf makes the variables of a release of the producer for what a holding
// holds of it: the tag, the artifact's image or file, and where the file is among
// the release's files.
func ReleaseOf(h *chain.Holding, tag, commit string) (Release, error) {
	a := h.Artifact()
	if a == nil {
		return Release{}, fmt.Errorf("Holding %q holds no artifact of a release", h.Name())
	}
	rel := newRelease(tag, tagPatternOf(h), h.Producer().Slug(), commit)
	rel.Source, rel.Stable = h.Producer().Name(), stableIn(a.Stream(), tag)
	return releaseOfArtifact(a, rel)
}

// stableIn reports whether a tag of a stream is a release and not a prerelease, by
// the stream's scheme; a scheme gero cannot list tags of reads it as semver does.
func stableIn(st *chain.Stream, tag string) bool {
	if st != nil {
		if scheme, err := tagscheme.ForStream(st); err == nil && scheme != nil {
			return scheme.IsStable(tag)
		}
	}
	return !semver.Classify(tag).HasPrerelease
}

// releaseOfArtifact fills what a release is of one artifact: its image, or its
// file and where the file is among the release's files.
func releaseOfArtifact(a *chain.Artifact, rel Release) (Release, error) {
	rel.Image, rel.File, rel.URL = "", "", ""
	if a.IsImage() {
		rel.Image = a.Ref()
		return rel, nil
	}
	file, err := templates.Render(a.FileName(), releaseVars(rel))
	if err != nil {
		return Release{}, fmt.Errorf("Artifact %q: file %q: %w", a.Name(), a.FileName(), err)
	}
	rel.File = file
	rel.URL = fmt.Sprintf("https://github.com/%s/releases/download/%s/%s", rel.SourceRepo, rel.Tag, file)
	return rel, nil
}

// newRelease makes the variables that come from a tag, for a stream whose tags
// match a pattern. The prefix is the pattern up to its last slash, when the tag
// starts with it; the bare tag is the tag without it, and the version is that
// without a leading v.
func newRelease(tag, pattern, sourceRepo, commit string) Release {
	return Release{
		Tag: tag, Prefix: chain.TagPrefix(pattern, tag), BareTag: chain.BareTag(pattern, tag), Version: chain.Version(pattern, tag),
		SourceRepo: sourceRepo, Commit: commit,
	}
}

// tagPatternOf is the pattern of the tags of the stream a holding's artifact is
// produced by, or none when the holding has no artifact.
func tagPatternOf(h *chain.Holding) string {
	if a := h.Artifact(); a != nil && a.Stream() != nil {
		return a.Stream().TagPattern()
	}
	return ""
}

// Place is where a holding is found in a consumer's repo for one target.
type Place struct {
	File   string
	Key    string
	Format string
	// Part is the part held at the place, for a Holding of a whole Artifact with
	// parts.
	Part string
}

// PlacesOf renders where a holding is found for a line and a branch of the
// consumer, one place for each of its locations that exists for the line: the
// file and key with the line, the holding's stage and the branch, and a landing's
// package. A location limited to other lines is left out, so a holding can have
// none for a line.
func PlacesOf(h *chain.Holding, line, branch string) ([]Place, error) {
	vars := targetVars(h.Holder(), line, branch)
	vars["stage"] = h.Stage()
	if pkg := h.ChartPackage(); pkg != "" {
		vars[templates.ChartPackageName] = pkg
	}
	var places []Place
	for _, at := range h.Locations() {
		if !at.AppliesTo(line) {
			continue
		}
		file, err := templates.Render(at.File, vars)
		if err != nil {
			return nil, fmt.Errorf("Holding %q: at.file %q: %w", h.Name(), at.File, err)
		}
		key, err := templates.Render(at.Key, vars)
		if err != nil {
			return nil, fmt.Errorf("Holding %q: at.key %q: %w", h.Name(), at.Key, err)
		}
		places = append(places, Place{File: file, Key: key, Format: at.Format, Part: at.Part})
	}
	return places, nil
}

// ReadValue reads what a holding holds in src for a line and a branch of its holder, in the
// first of its locations that exists for the line, with no release to compare it with: a
// branch or a commit a holding names has none. It returns the file it was read from and the
// value, and never writes.
func ReadValue(ctx context.Context, src Tree, h *chain.Holding, line, branch string) (file, value string, err error) {
	places, err := PlacesOf(h, line, branch)
	if err != nil {
		return "", "", err
	}
	if len(places) == 0 {
		return "", "", fmt.Errorf("Holding %q has no location for %s", h.Name(), line)
	}
	place := places[0]
	f, built := formats[place.Format]
	if !built {
		return "", "", fmt.Errorf("%w: Holding %q is in %s, which gero cannot read or write yet", ErrFormatNotBuilt, h.Name(), place.Format)
	}
	data, err := src.ReadFile(ctx, place.File)
	if err != nil {
		return "", "", fmt.Errorf("read %s: %w", place.File, err)
	}
	value, err = f.get(data, place.Key)
	if err != nil {
		return "", "", fmt.Errorf("read %s: %w", place.File, err)
	}
	return place.File, value, nil
}

// FormOf renders how a holding writes the release: its form, with the release's
// names and the target's, of the holder's branch of a line.
func FormOf(h *chain.Holding, rel Release, line, branch string) (string, error) {
	form := h.Form()
	vars := releaseVars(rel)
	maps.Copy(vars, targetVars(h.Holder(), line, branch))
	value, err := templates.Render(form, vars)
	if err != nil {
		return "", fmt.Errorf("Holding %q: form %q: %w", h.Name(), form, err)
	}
	return value, nil
}

// releaseVars are the variables of a release that a form, and an Edit's context,
// have.
func releaseVars(rel Release) map[string]string {
	releaseType := "prerelease"
	if rel.Stable {
		releaseType = "stable"
	}
	return map[string]string{
		"tag": rel.Tag, "prefix": rel.Prefix, "bareTag": rel.BareTag, "version": rel.Version, "releaseType": releaseType, "commit": rel.Commit,
		"source": rel.Source, "sourceRepo": rel.SourceRepo, "sourceReleaseURL": "https://github.com/" + rel.SourceRepo + "/releases/tag/" + rel.Tag,
		"image": rel.Image, "url": rel.URL, "file": rel.File,
	}
}

// targetVars are the names of a target: the consumer, and its branch of a line.
func targetVars(consumer *chain.Project, line, branch string) map[string]string {
	vars := map[string]string{"line": line, "branch": branch}
	if consumer != nil {
		vars["consumer"], vars["consumerRepo"] = consumer.Name(), consumer.Slug()
	}
	return vars
}

// LoadedValue is the version in the text a holding of a release holds, such as
// 11.0.5 in a chart's URL.
func LoadedValue(h *chain.Holding, text string) (string, error) {
	token := versionToken.FindString(text)
	if token == "" {
		return "", fmt.Errorf("Holding %q holds %q, which has no version in it", h.Name(), text)
	}
	return strings.TrimPrefix(token, "v"), nil
}

// SeriesFormOf renders how a series holding writes the series its stream has for the
// line: its form, over the series, its major and its minor. It is an error when the
// stream has no series for the line, or the form asks for a minor the series has none of.
func SeriesFormOf(h *chain.Holding, line, branch string) (string, error) {
	stream := h.Stream()
	if stream == nil {
		return "", fmt.Errorf("Holding %q holds no stream of a series", h.Name())
	}
	text, ok := stream.Series(line)
	if !ok {
		return "", fmt.Errorf("Stream %q has no series for %s, so Holding %q has nothing to hold there", stream.Name(), line, h.Name())
	}
	series, ok := semver.ParseSeries(text)
	if !ok {
		return "", fmt.Errorf("Stream %q: %q is not a series", stream.Name(), text)
	}
	vars := targetVars(h.Holder(), line, branch)
	vars["series"] = series.String()
	vars["major"], _ = series.Major()
	uses, err := templates.Placeholders(h.Form())
	if err != nil {
		return "", fmt.Errorf("Holding %q: form %q: %w", h.Name(), h.Form(), err)
	}
	if slices.Contains(uses, "minor") {
		if vars["minor"], ok = series.Minor(); !ok {
			return "", fmt.Errorf("Holding %q: form %q uses <%% minor %%>, and the series %s of Stream %q for %s has none", h.Name(), h.Form(), text, stream.Name(), line)
		}
	}
	value, err := templates.Render(h.Form(), vars)
	if err != nil {
		return "", fmt.Errorf("Holding %q: form %q: %w", h.Name(), h.Form(), err)
	}
	return value, nil
}

// resolveHolding finds the places and the value a holding wants for a target. It
// refuses a holding with no location for the line, and a format that is not
// built, before anything is read or written.
func resolveHolding(h *chain.Holding, line, branch string, rel Release) ([]Place, []string, error) {
	places, err := PlacesOf(h, line, branch)
	if err != nil {
		return nil, nil, err
	}
	if len(places) == 0 {
		return nil, nil, fmt.Errorf("Holding %q has no location for %s", h.Name(), line)
	}
	for _, place := range places {
		if _, built := formats[place.Format]; !built {
			return nil, nil, fmt.Errorf("%w: Holding %q is in %s, which gero cannot read or write yet", ErrFormatNotBuilt, h.Name(), place.Format)
		}
	}
	form := func(h *chain.Holding, r Release) (string, error) { return FormOf(h, r, line, branch) }
	if h.Kind() == chain.HoldsSeries {
		form = func(h *chain.Holding, _ Release) (string, error) { return SeriesFormOf(h, line, branch) }
	}
	wants := make([]string, len(places))
	for i, place := range places {
		r := rel
		if place.Part != "" { // the release of the part held here, by its own file
			if r, err = releaseOfArtifact(h.ArtifactAt(chain.Location{Part: place.Part}), rel); err != nil {
				return nil, nil, err
			}
		}
		if wants[i], err = form(h, r); err != nil {
			return nil, nil, err
		}
	}
	return places, wants, nil
}

// CheckHolding reads what a holding holds, in each of its locations, in src for a
// line and a branch, and says how it compares with what the release wants. It
// never writes.
func CheckHolding(ctx context.Context, src Tree, h *chain.Holding, line, branch string, rel Release) (Check, error) {
	places, wants, err := resolveHolding(h, line, branch, rel)
	if err != nil {
		return Check{}, err
	}
	check := Check{Want: wants[0], UpToDate: true}
	for i, place := range places {
		want := wants[i]
		data, err := src.ReadFile(ctx, place.File)
		if err != nil {
			return Check{}, fmt.Errorf("read %s: %w", place.File, err)
		}
		current, err := formats[place.Format].get(data, place.Key)
		if err != nil {
			if h.Virtual() && errors.Is(err, gomodedit.ErrNotRequired) {
				continue // a file of the pinning Holding that does not need the pinned module has nothing to hold
			}
			return Check{}, fmt.Errorf("read %s: %w", place.File, err)
		}
		rel := relation(current, want)
		newer := h.Virtual() && rel == RelationOlder // a pin is a floor: a newer version holds it
		check.Locations = append(check.Locations, LocationCheck{
			Place: place, Current: current, UpToDate: current == want || newer, HeldNewer: newer,
			Relation: rel, Change: change(place, current, want),
		})
		check.HeldNewer = check.HeldNewer || newer
	}
	if len(check.Locations) == 0 {
		check.Absent = true
		return check, nil
	}
	first := check.Locations[0]
	check.Current, check.Relation, check.Change = first.Current, first.Relation, first.Change
	for _, loc := range check.Locations {
		if !loc.UpToDate {
			check.UpToDate = false
			check.Relation, check.Change = loc.Relation, loc.Change
			break
		}
	}
	return check, nil
}

// ApplyHolding writes the release into each of the holding's locations in dst,
// changing only those values, and says what changed. Every location is read and
// set before any file is written, so a location that cannot be written leaves the
// tree as it was.
func ApplyHolding(ctx context.Context, dst WritableTree, h *chain.Holding, line, branch string, rel Release) (Result, error) {
	places, wants, err := resolveHolding(h, line, branch, rel)
	if err != nil {
		return Result{}, err
	}
	return applyPlaces(ctx, dst, h, places, wants)
}

// applyPlaces sets each place's want at it, changing only those values, and says
// what changed. Every place is read and set before any file is written.
func applyPlaces(ctx context.Context, dst WritableTree, h *chain.Holding, places []Place, wants []string) (Result, error) {
	var err error
	pending := map[string][]byte{} // each file as it is once the places so far are set
	var order []string             // the files that changed, in the order they first did
	var res Result
	for i, place := range places {
		want := wants[i]
		data, read := pending[place.File]
		if !read {
			if data, err = dst.ReadFile(ctx, place.File); err != nil {
				return Result{}, fmt.Errorf("read %s: %w", place.File, err)
			}
		}
		out, old, err := formats[place.Format].set(data, place.Key, want)
		if err != nil {
			if h.Virtual() && errors.Is(err, gomodedit.ErrNotRequired) {
				pending[place.File] = data
				continue // nothing to hold in a file that does not need the pinned module
			}
			return Result{}, fmt.Errorf("set %s in %s: %w", place.Key, place.File, err)
		}
		pending[place.File] = data
		if old == want || (h.Virtual() && relation(old, want) == RelationOlder) {
			continue // up to date, or a pin's floor already met by a newer version
		}
		pending[place.File] = out
		if !slices.Contains(order, place.File) {
			order = append(order, place.File)
		}
		res.Changes = append(res.Changes, change(place, old, want))
	}
	for _, file := range order {
		if err := dst.WriteFile(ctx, file, pending[file]); err != nil {
			return Result{}, fmt.Errorf("write %s: %w", file, err)
		}
	}
	res.Changed = len(res.Changes) > 0
	return res, nil
}

func change(place Place, from, to string) Change {
	return Change{
		Path: place.File, From: from, To: to,
		Description: fmt.Sprintf("Updated `%s` in `%s` from `%s` to `%s`", place.Key, place.File, from, to),
	}
}

// versionToken is a version inside a longer value: a tag after a colon, a bare
// version, or one with a prerelease or build part.
var versionToken = regexp.MustCompile(`v?[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?`)

// relation compares the versions found in two values, and says unknown when
// either has none, so a value like latest is never judged.
func relation(current, want string) Relation {
	cv, ok := versionIn(current)
	if !ok {
		return RelationUnknown
	}
	wv, ok := versionIn(want)
	if !ok {
		return RelationUnknown
	}
	switch semver.Compare(wv, cv) {
	case 1:
		return RelationNewer
	case -1:
		return RelationOlder
	}
	return RelationSame
}

func versionIn(value string) (semver.Version, bool) {
	token := versionToken.FindString(value)
	if token == "" {
		return semver.Version{}, false
	}
	return semver.Parse(token)
}
