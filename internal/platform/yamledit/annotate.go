package yamledit

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

// Note explains a value written on a line of a file, counted from 1.
type Note struct {
	Line        int
	Value, Text string
}

// Annotate writes each note as a comment by the field its line is in: at the
// end of a line in a one-line field, joined with "; " when a line has two, and,
// in a block scalar, where a comment would be part of the text, as a line
// "# <value>: <text>" above the line that opens the block, at its indent, once
// for each note in order.
func Annotate(src []byte, notes []Note) ([]byte, error) {
	if len(notes) == 0 {
		return src, nil
	}
	lines := bytes.SplitAfter(src, []byte("\n"))
	openers, err := blockOpeners(src)
	if err != nil {
		return nil, invalidYAML(src, err)
	}
	opener := map[int]int{} // a line of a block scalar's text: the line that opens it
	for _, o := range openers {
		for l := range blockLines(lines, o) {
			opener[l] = o
		}
	}
	above := map[int][]string{}
	after := map[int][]string{}
	for _, n := range notes {
		if o, ok := opener[n.Line]; ok {
			c := n.Value + ": " + n.Text
			if !slices.Contains(above[o], c) {
				above[o] = append(above[o], c)
			}
			continue
		}
		after[n.Line] = append(after[n.Line], n.Text)
	}
	var out bytes.Buffer
	for i, line := range lines {
		l := i + 1
		indent := line[:len(line)-len(bytes.TrimLeft(line, " "))]
		for _, c := range above[l] {
			out.Write(indent)
			out.WriteString("# " + c + "\n")
		}
		if texts := after[l]; len(texts) > 0 {
			body, end := splitEnd(line)
			out.Write(body)
			out.WriteString(" # " + strings.Join(texts, "; "))
			out.Write(end)
			continue
		}
		out.Write(line)
	}
	return out.Bytes(), nil
}

// blockOpeners are the lines that open the block scalars of every document of
// src: a mapping value's key line, or a list item's own.
func blockOpeners(src []byte) ([]int, error) {
	var out []int
	var walk func(n *yaml.Node)
	isBlock := func(n *yaml.Node) bool {
		return n.Kind == yaml.ScalarNode && n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0
	}
	walk = func(n *yaml.Node) {
		if n.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(n.Content); i += 2 {
				k, v := n.Content[i], n.Content[i+1]
				if isBlock(v) {
					out = append(out, k.Line)
				}
				walk(v)
			}
			return
		}
		for _, c := range n.Content {
			if isBlock(c) {
				out = append(out, c.Line)
			}
			walk(c)
		}
	}
	dec := yaml.NewDecoder(bytes.NewReader(src))
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		walk(&doc)
	}
}

// blockLines are the lines of the text of the block scalar opened on line o:
// those after it, blank ones included, up to the first that is indented less
// than its first line of text.
func blockLines(lines [][]byte, o int) func(yield func(int) bool) {
	return func(yield func(int) bool) {
		indent := -1
		for i := o; i < len(lines); i++ { // lines[o] is the line after o
			body, _ := splitEnd(lines[i])
			text := bytes.TrimLeft(body, " ")
			if len(text) == 0 {
				if !yield(i + 1) {
					return
				}
				continue
			}
			n := len(body) - len(text)
			if indent < 0 {
				indent = n
			}
			if n < indent || n == 0 {
				return
			}
			if !yield(i + 1) {
				return
			}
		}
	}
}

// splitEnd is a line and its line ending, "\n", "\r\n" or none.
func splitEnd(line []byte) (body, end []byte) {
	body = bytes.TrimRight(line, "\r\n")
	return body, line[len(body):]
}
