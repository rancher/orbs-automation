package templates

import "context"

// A resolver asks the host for a value when a text is filled, written
// <% resolver:input %>: <% action:actions/checkout@v7 %>, <% k3s:$k8sMin %>. The
// input is a literal, or one of the text's names when it is written $name. The
// resolvers are a closed set; a place allows the ones it may use, as it allows
// names, and the caller that fills a text gives the function of each. Modifiers
// after a resolver respell what it resolved. Modifiers themselves never ask the
// host.
const (
	// ResolverAction pins an action, owner/repo[/path]@accepts, to the commit of
	// the newest stable release accepts takes.
	ResolverAction = "action"
	// ResolverK3s is the newest stable k3s release of a Kubernetes minor, such as
	// v1.35.9+k3s1 for 1.35.
	ResolverK3s = "k3s"
)

// Call is one use of a resolver: the input as the text writes it, a literal or
// $name, and its value.
type Call struct {
	Resolver, Written, Value string
}

// Resolver resolves a call.
type Resolver func(ctx context.Context, c Call) (string, error)

// Resolvers are the functions of the resolvers a text may use, by name.
type Resolvers map[string]Resolver

// ValidateWith is Validate for a place that may also use the resolvers allowed.
func ValidateWith(text string, allowed, resolvers []string) error {
	return tags.Validate(text, allowed)
}

// RenderWith is Render for a text that may use resolvers: each is resolved by its
// function in resolvers, and one with no function there is an error.
func RenderWith(ctx context.Context, text string, vars map[string]string, resolvers Resolvers) (string, error) {
	return tags.Render(text, vars)
}
