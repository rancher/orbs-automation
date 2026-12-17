package templates

import (
	"fmt"
	"strings"
)

// Syntax is how a text marks its placeholders: the delimiters around one, and how
// a literal delimiter is written. The grammar inside is the same in every syntax:
// a name, then modifiers after a pipe.
type Syntax struct {
	open, close string
	// escOpen and escClose are written for a literal open and close delimiter. An
	// empty escClose means a close delimiter outside a placeholder is plain text.
	escOpen, escClose string
	// trim allows spaces just inside the delimiters.
	trim bool
}

// Braces is the syntax {name}, with {{ and }} for a literal brace.
var Braces = Syntax{open: "{", close: "}", escOpen: "{{", escClose: "}}"}

// Tags is the syntax <% name %>, with <%% for a literal <%. Spaces just inside the
// delimiters are optional, and a %> outside a placeholder is plain text. It
// collides with nothing a workflow, YAML or a shell script holds.
var Tags = Syntax{open: "<%", close: "%>", escOpen: "<%%", trim: true}

// FromBraces rewrites a text of the brace syntax {name} in Tags, <% name %>: the
// form a user's own file may still be written in, which gero does not rewrite.
// It returns an error for a text that is malformed in the brace syntax.
func FromBraces(text string) (string, error) {
	parts, err := Braces.parse(text)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	for _, p := range parts {
		if !p.isPlaceholder {
			out.WriteString(strings.ReplaceAll(p.text, Tags.open, Tags.escOpen))
			continue
		}
		var inside strings.Builder
		inside.WriteString(p.text)
		for _, m := range p.mods {
			inside.WriteString("|" + m.name)
			if m.arg != "" {
				inside.WriteString(":" + m.arg)
			}
		}
		out.WriteString(Tags.show(inside.String()))
	}
	return out.String(), nil
}

// Default is the syntax of every text gero fills, and of the package's functions.
var Default = Tags

// show writes the inside of a placeholder back in the syntax, for a message.
func (s Syntax) show(inside string) string {
	if s.trim {
		return s.open + " " + inside + " " + s.close
	}
	return s.open + inside + s.close
}

// parse splits text into literals and placeholders, turning the escapes into
// literal delimiters.
func (s Syntax) parse(text string) ([]part, error) {
	var parts []part
	var lit strings.Builder
	flush := func() {
		if lit.Len() > 0 {
			parts = append(parts, part{text: lit.String()})
			lit.Reset()
		}
	}
	for i := 0; i < len(text); {
		rest := text[i:]
		switch {
		case strings.HasPrefix(rest, s.escOpen):
			lit.WriteString(s.open)
			i += len(s.escOpen)
		case s.escClose != "" && strings.HasPrefix(rest, s.escClose):
			lit.WriteString(s.close)
			i += len(s.escClose)
		case strings.HasPrefix(rest, s.open):
			end := strings.Index(rest[len(s.open):], s.close)
			if end < 0 {
				return nil, fmt.Errorf("unclosed %s at position %d", s.open, i)
			}
			inside := rest[len(s.open) : len(s.open)+end]
			if s.trim {
				inside = strings.TrimSpace(inside)
			}
			if inside == "" {
				return nil, fmt.Errorf("empty placeholder %s at position %d", s.open+s.close, i)
			}
			fields := strings.Split(inside, "|")
			if !name.MatchString(fields[0]) {
				return nil, fmt.Errorf("%s is not a placeholder name: use letters and digits", s.show(inside))
			}
			var mods []modifier
			for _, f := range fields[1:] {
				m, err := parseModifier(f, s.show(inside))
				if err != nil {
					return nil, err
				}
				mods = append(mods, m)
			}
			flush()
			parts = append(parts, part{text: fields[0], isPlaceholder: true, mods: mods})
			i += len(s.open) + end + len(s.close)
		case s.escClose != "" && strings.HasPrefix(rest, s.close):
			return nil, fmt.Errorf("unmatched %s at position %d: write %s for a literal brace", s.close, i, s.escClose)
		default:
			lit.WriteByte(text[i])
			i++
		}
	}
	flush()
	return parts, nil
}
