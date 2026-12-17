// Package templates fills the <% name %> placeholders of the texts gero writes:
// the commit message, the PR title, the branch name, the value a strategy sets
// and the workflows it renders. The syntax is deliberately small: a name between
// <% and %>, spaces inside optional, with <%% for a literal <%. It collides with
// nothing a workflow, YAML or a shell script holds. There are no conditions,
// loops or functions, so a text cannot grow into a program that differs per
// project. The variables a text may use are a closed set that the caller
// supplies, and an unknown one is an error, both when the config is validated
// and when the text is filled.
//
// A placeholder may carry modifiers after a pipe, applied left to right, to spell
// a value the way a file does: <% line|trimprefix:v %> turns v2.16 into 2.16 and
// <% stage|replace:stable=prod %> turns stable into prod. The set is closed (upper,
// lower, title, trimprefix, trimsuffix and replace of a whole value), and an
// argument cannot contain %> or |.
//
// The brace syntax {name} is read only in a user's own file, which gero does not
// rewrite: FromBraces turns such a text into this syntax.
package templates

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// name is what a placeholder may be called.
var name = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*$`)

// part is a run of literal text, or one placeholder.
type part struct {
	text          string // the literal, or the placeholder's name
	isPlaceholder bool
	mods          []modifier // a placeholder's modifiers, in order
}

// modifier respells a value: a name and, for some, an argument. A lookup is a
// modifier that resolves, by a function the caller gives.
type modifier struct {
	name, arg string
	lookup    bool
}

// lookupNames, Lookup and Lookups are left for the stub of resolvers.
var lookupNames = []string{}

type Lookup func(ctx context.Context, value string) (string, error)

type Lookups map[string]Lookup

// modifierNames are the modifiers there are.
var modifierNames = []string{"upper", "lower", "title", "trimprefix", "trimsuffix", "replace", "replaceall", "imagetag"}

// reversible are the modifiers that lose nothing, so a text that is read as well
// as written may use them.
var reversible = []string{"trimprefix", "trimsuffix", "replace"}

// parseModifier reads one modifier such as trimprefix:v and checks its argument.
func parseModifier(f, placeholder string) (modifier, error) {
	if f == "" {
		return modifier{}, fmt.Errorf("empty modifier in %s", placeholder)
	}
	mod, arg, hasArg := strings.Cut(f, ":")
	if slices.Contains(lookupNames, mod) {
		if hasArg {
			return modifier{}, fmt.Errorf("%s takes no argument, in %s", mod, placeholder)
		}
		return modifier{name: mod, lookup: true}, nil
	}
	switch mod {
	case "upper", "lower", "title", "imagetag":
		if hasArg {
			return modifier{}, fmt.Errorf("%s takes no argument, in %s", mod, placeholder)
		}
	case "trimprefix", "trimsuffix":
		if arg == "" {
			return modifier{}, fmt.Errorf("%s needs an argument, in %s", mod, placeholder)
		}
	case "replace", "replaceall":
		if from, _, ok := strings.Cut(arg, "="); !ok || from == "" {
			return modifier{}, fmt.Errorf("%s needs FROM=TO with a FROM, in %s", mod, placeholder)
		}
	default:
		return modifier{}, fmt.Errorf("unknown modifier %q in %s: use one of %s", mod, placeholder, strings.Join(slices.Concat(modifierNames, lookupNames), ", "))
	}
	return modifier{name: mod, arg: arg}, nil
}

// apply respells value by the modifier.
func (m modifier) apply(value string) string {
	switch m.name {
	case "upper":
		return strings.ToUpper(value)
	case "lower":
		return strings.ToLower(value)
	case "title":
		r, size := utf8.DecodeRuneInString(value)
		if size == 0 {
			return value
		}
		return string(unicode.ToUpper(r)) + value[size:]
	case "trimprefix":
		return strings.TrimPrefix(value, m.arg)
	case "trimsuffix":
		return strings.TrimSuffix(value, m.arg)
	case "replace":
		from, to, _ := strings.Cut(m.arg, "=")
		if value == from {
			return to
		}
	case "replaceall":
		from, to, _ := strings.Cut(m.arg, "=")
		return strings.ReplaceAll(value, from, to)
	case "imagetag":
		// An OCI tag cannot hold a plus, so build metadata is written after an
		// underscore, as Helm writes a chart's version.
		return strings.ReplaceAll(value, "+", "_")
	}
	return value
}

// Placeholders is Placeholders of the <% name %> syntax.
func Placeholders(text string) ([]string, error) { return tags.Placeholders(text) }

// Validate is Validate of the <% name %> syntax.
func Validate(text string, allowed []string) error { return tags.Validate(text, allowed) }

// Render is Render of the <% name %> syntax.
func Render(text string, vars map[string]string) (string, error) { return tags.Render(text, vars) }

// CheckReversible is CheckReversible of the <% name %> syntax.
func CheckReversible(text string) error { return tags.CheckReversible(text) }

// PrefixRepeats is PrefixRepeats of the <% name %> syntax.
func PrefixRepeats(text string) []string { return tags.PrefixRepeats(text) }

// StrategyVars are the extra variables a strategy supplies to the texts of a PR
// of a project that uses it, by the strategy's name. They are listed here, and
// not only in the strategy, so config validation can accept them without
// importing the domain, and so a strategy that is not implemented yet can have
// its variables written in config.
var StrategyVars = map[string][]string{}

// Placeholders returns the names used by the text, in order of first use and
// without repeats. It returns an error for a delimiter that is not part of a
// placeholder or an escape.
func (s syntax) Placeholders(text string) ([]string, error) {
	parts, err := s.parse(text)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, p := range parts {
		if p.isPlaceholder && !slices.Contains(names, p.text) {
			names = append(names, p.text)
		}
	}
	return names, nil
}

// Validate returns an error for a malformed text or a placeholder that is not in
// allowed.
func (s syntax) Validate(text string, allowed []string) error {
	return s.validateWith(text, allowed, nil)
}

// validateWith is Validate for a place that may also use the lookups allowed.
func (s syntax) validateWith(text string, allowed, lookups []string) error {
	parts, err := s.parse(text)
	if err != nil {
		return err
	}
	for _, p := range parts {
		if !p.isPlaceholder {
			continue
		}
		if !slices.Contains(allowed, p.text) {
			return fmt.Errorf("unknown placeholder %s: use one of %s", s.show(p.text), strings.Join(allowed, ", "))
		}
		for _, m := range p.mods {
			if m.lookup && !slices.Contains(lookups, m.name) {
				return fmt.Errorf("lookup %s of %s cannot be used here%s", m.name, s.show(p.text), oneOf(lookups))
			}
		}
	}
	return nil
}

// oneOf ends a message with the lookups a place allows, or says it allows none.
func oneOf(lookups []string) string {
	if len(lookups) == 0 {
		return ": this text has no lookups"
	}
	return ": use one of " + strings.Join(lookups, ", ")
}

// Render fills the placeholders of text from vars. It returns an error for a
// malformed text or a placeholder that vars does not have; a variable whose
// value is empty is filled with nothing.
func (s syntax) Render(text string, vars map[string]string) (string, error) {
	return s.renderWith(context.Background(), text, vars, nil)
}

// renderWith is Render for a text that may use lookups, each resolved by its
// function in lookups, in order with the other modifiers.
func (s syntax) renderWith(ctx context.Context, text string, vars map[string]string, lookups Lookups) (string, error) {
	parts, err := s.parse(text)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	for _, p := range parts {
		if !p.isPlaceholder {
			out.WriteString(p.text)
			continue
		}
		v, ok := vars[p.text]
		if !ok {
			return "", fmt.Errorf("unknown placeholder %s", s.show(p.text))
		}
		for _, m := range p.mods {
			if !m.lookup {
				v = m.apply(v)
				continue
			}
			resolve, ok := lookups[m.name]
			if !ok {
				return "", fmt.Errorf("lookup %s of %s cannot be used in this text", m.name, s.show(p.text))
			}
			if v, err = resolve(ctx, v); err != nil {
				return "", fmt.Errorf("lookup %s of %s: %w", m.name, s.show(p.text), err)
			}
		}
		out.WriteString(v)
	}
	return out.String(), nil
}

// CheckReversible returns an error when the text uses a modifier that loses
// information. A text that is read as well as written, such as the form of a
// holding, may use only modifiers that can be undone.
func (s syntax) CheckReversible(text string) error {
	parts, err := s.parse(text)
	if err != nil {
		return err
	}
	for _, p := range parts {
		for _, m := range p.mods {
			if !slices.Contains(reversible, m.name) {
				return fmt.Errorf("modifier %s of %s loses information, so it cannot be used where the text is also read: use %s",
					m.name, s.show(p.text), strings.Join(reversible, ", "))
			}
		}
	}
	return nil
}

// PrefixRepeats returns the variables of a branchPrefix that say what the key
// gero appends to every branch name already says: the producer, the tag and the
// target. They still render. A malformed text has none, for Validate to report.
func (s syntax) PrefixRepeats(text string) []string {
	names, err := s.Placeholders(text)
	if err != nil {
		return nil
	}
	var repeats []string
	for _, n := range names {
		if slices.Contains(keyVars, n) {
			repeats = append(repeats, n)
		}
	}
	return repeats
}

// keyVars are the variables whose values the key gero appends to a branch name
// already holds: the producer's name, the tag (as tag or version) and the target
// branch.
var keyVars = []string{"source", "tag", "version", "branch"}
