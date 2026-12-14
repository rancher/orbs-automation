package yamledit

import (
	"bytes"
	"fmt"

	"go.yaml.in/yaml/v4"
)

// ListRemove takes value out of the list at key, a key of the top-level mapping of
// the first document of src, and says whether it was there. Only the line of that
// item goes: the rest of the file stays as it was. The last item taken out leaves
// the key with an empty list, written key: []. A value that is not in the list,
// and a key that is not there, return src unchanged.
func ListRemove(src []byte, key, value string) (out []byte, removed bool, err error) {
	keyNode, list, err := topLevelList(src, key)
	if err != nil || list == nil {
		return bytes.Clone(src), false, err
	}
	if list.Style&yaml.FlowStyle != 0 {
		if len(list.Content) == 0 {
			return bytes.Clone(src), false, nil
		}
		return nil, false, fmt.Errorf("%w: %q is a list written on one line", ErrUnsupported, key)
	}
	at := -1
	for i, item := range list.Content {
		if item.Kind == yaml.ScalarNode && item.Value == value {
			at = i
			break
		}
	}
	if at < 0 {
		return bytes.Clone(src), false, nil
	}
	item := list.Content[at]
	if at+1 < len(list.Content) && list.Content[at+1].Line != item.Line+1 {
		return nil, false, fmt.Errorf("%w: the item %q of %q spans lines", ErrUnsupported, value, key)
	}
	lines := bytes.SplitAfter(src, []byte("\n"))
	if len(list.Content) == 1 {
		keyLine := bytes.TrimRight(lines[keyNode.Line-1], " \t\r\n")
		lines[keyNode.Line-1] = append(append(bytes.Clone(keyLine), " []"...), lineEnd(lines[keyNode.Line-1])...)
	}
	lines = append(lines[:item.Line-1], lines[item.Line:]...)
	return bytes.Join(lines, nil), true, nil
}

// ListPrepend puts value first in the list at key, a key of the top-level mapping
// of the first document of src, as a line with the indentation of the item it goes
// before. A key that is not there is added at the end, with value as its one item,
// and an empty list (key: []) becomes one with value in it. A value already in the
// list returns src unchanged.
func ListPrepend(src []byte, key, value string) (out []byte, err error) {
	text, err := encode(value, 0)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnsupported, err)
	}
	keyNode, list, err := topLevelList(src, key)
	if err != nil {
		return nil, err
	}
	if list == nil {
		out = bytes.Clone(src)
		if len(out) > 0 && out[len(out)-1] != '\n' {
			out = append(out, '\n')
		}
		return append(out, key+":\n  - "+string(text)+"\n"...), nil
	}
	for _, item := range list.Content {
		if item.Kind == yaml.ScalarNode && item.Value == value {
			return bytes.Clone(src), nil
		}
	}
	lines := bytes.SplitAfter(src, []byte("\n"))
	if list.Style&yaml.FlowStyle != 0 {
		if len(list.Content) > 0 {
			return nil, fmt.Errorf("%w: %q is a list written on one line", ErrUnsupported, key)
		}
		line := lines[keyNode.Line-1]
		head := bytes.TrimRight(line, " \t\r\n")
		if !bytes.HasSuffix(head, []byte("[]")) {
			return nil, fmt.Errorf("%w: %q is an empty list not written as []", ErrUnsupported, key)
		}
		head = bytes.TrimRight(head[:len(head)-2], " \t")
		end := lineEnd(line)
		lines[keyNode.Line-1] = append(append(append(bytes.Clone(head), end...), "  - "+string(text)...), end...)
		return bytes.Join(lines, nil), nil
	}
	first := list.Content[0]
	start := offset(src, first.Line, 1)
	prefix := src[start:offset(src, first.Line, first.Column)] // the indentation and dash of the first item
	line := append(append(bytes.Clone(prefix), text...), lineEnd(lines[first.Line-1])...)
	out = make([]byte, 0, len(src)+len(line))
	out = append(out, src[:start]...)
	out = append(out, line...)
	return append(out, src[start:]...), nil
}

// topLevelList finds key in the top-level mapping of the first document of src:
// its key node and its value, which must be a list. Both are nil when the key is
// not there.
func topLevelList(src []byte, key string) (keyNode, list *yaml.Node, err error) {
	doc, _, err := parse(src)
	if err != nil {
		return nil, nil, err
	}
	if len(doc.Content) == 0 {
		return nil, nil, nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, nil, fmt.Errorf("%w: the document is not a mapping", ErrUnsupported)
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value != key {
			continue
		}
		if keyNode != nil {
			return nil, nil, fmt.Errorf("%w: %q", ErrAmbiguous, key)
		}
		keyNode, list = root.Content[i], root.Content[i+1]
	}
	if list != nil && list.Kind != yaml.SequenceNode {
		return nil, nil, fmt.Errorf("%w: %q is not a list", ErrUnsupported, key)
	}
	return keyNode, list, nil
}

// lineEnd is the end of a line: its \r\n or \n, or nothing for a last line with
// none.
func lineEnd(line []byte) []byte {
	switch {
	case bytes.HasSuffix(line, []byte("\r\n")):
		return []byte("\r\n")
	case bytes.HasSuffix(line, []byte("\n")):
		return []byte("\n")
	}
	return nil
}
