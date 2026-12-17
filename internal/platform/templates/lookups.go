package templates

import "context"

// A lookup is a modifier that resolves: it turns the value before it into
// another when the text is filled, from outside the text, such as a Kubernetes
// minor into the newest stable k3s release of it, <% k8sMin|k3s %>. The lookups
// are a closed set, as the other modifiers are. A place allows the lookups it
// may use, as it allows names, and the caller that fills a text gives the
// function of each.
const (
	// LookupK3s turns a Kubernetes minor, such as 1.35, into the newest stable
	// k3s release of it, such as v1.35.9+k3s1.
	LookupK3s = "k3s"
)

// lookupNames are the lookups there are.
var lookupNames = []string{LookupK3s}

// Lookup resolves the value before it in a placeholder.
type Lookup func(ctx context.Context, value string) (string, error)

// Lookups are the functions of the lookups a text may use, by name.
type Lookups map[string]Lookup

// ValidateWith is Validate for a place that may also use the lookups allowed.
func ValidateWith(text string, allowed, lookups []string) error {
	return tags.validateWith(text, allowed, lookups)
}

// RenderWith is Render for a text that may use lookups: each is resolved by its
// function in lookups, and one with no function there is an error.
func RenderWith(ctx context.Context, text string, vars map[string]string, lookups Lookups) (string, error) {
	return tags.renderWith(ctx, text, vars, lookups)
}
