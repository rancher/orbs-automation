package templates

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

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

// Value is what a resolver resolves a call to: the text written in place of
// the placeholder, and a note that explains it, such as the release a commit
// is of, or "" for none.
type Value struct {
	Text, Note string
}

// Note is a value's note on the line of the filled text it was written on,
// counted from 1, with the value as written. Where the note goes is the
// caller's: the text alone does not say what field a line is in.
type Note struct {
	Line        int
	Value, Text string
}

// Resolver resolves a call.
type Resolver func(ctx context.Context, c Call) (Value, error)

// Resolvers are the functions of the resolvers a text may use, by name.
type Resolvers map[string]Resolver

// ValidateWith is Validate for a place that may also use the resolvers allowed.
func ValidateWith(text string, allowed, resolvers []string) error {
	return tags.validateWith(text, allowed, resolvers)
}

// RenderWith is Render for a text that may use resolvers: each is resolved by its
// function in resolvers, and one with no function there is an error. notes are
// the notes of names, by name. A value is written bare, its modifiers respelling
// it and not its note, and each note is returned with the line it is on.
func RenderWith(ctx context.Context, text string, vars, notes map[string]string, resolvers Resolvers) (string, []Note, error) {
	out, err := tags.renderWith(ctx, text, vars, resolvers)
	return out, nil, err
}

// resolverNames are the resolvers there are.
var resolverNames = []string{ResolverAction, ResolverK3s}

var (
	actionRef = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+(/[^@\s]+)?@[^@\s]+$`)
	k8sMinor  = regexp.MustCompile(`^[0-9]+\.[0-9]+$`)
)

// resolverHead is a placeholder whose head is resolver:input, checked as far
// as the text alone says.
func resolverHead(resolver, input, placeholder string) (part, error) {
	if !name.MatchString(resolver) {
		return part{}, fmt.Errorf("%s: %s is not a resolver name: use letters and digits", placeholder, resolver)
	}
	if !slices.Contains(resolverNames, resolver) {
		return part{}, fmt.Errorf("unknown resolver %q in %s: use one of %s", resolver, placeholder, strings.Join(resolverNames, ", "))
	}
	if input == "" {
		return part{}, fmt.Errorf("%s needs an input, in %s", resolver, placeholder)
	}
	if n, ok := strings.CutPrefix(input, "$"); ok && !name.MatchString(n) {
		return part{}, fmt.Errorf("%s: $%s is not a name: use letters and digits", placeholder, n)
	}
	return part{isPlaceholder: true, resolver: resolver, input: input}, nil
}

// checkInput checks the value a resolver is given, a literal or a name's.
func checkInput(p part, value string) error {
	n, isName := p.inputName()
	switch p.resolver {
	case ResolverAction:
		if !actionRef.MatchString(value) {
			if isName {
				return fmt.Errorf("%s is %s, and an action is owner/repo[/path]@version", n, value)
			}
			return fmt.Errorf("an action is owner/repo[/path]@version, not %s", value)
		}
	case ResolverK3s:
		if !k8sMinor.MatchString(value) {
			if isName {
				return fmt.Errorf("%s is %s, not a Kubernetes minor such as 1.34", n, value)
			}
			return fmt.Errorf("%s is not a Kubernetes minor such as 1.34", value)
		}
	}
	return nil
}
