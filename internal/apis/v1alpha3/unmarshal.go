package v1alpha3

import (
	"bytes"
	"errors"

	"go.yaml.in/yaml/v4"
)

// UnmarshalYAML reads a string as a one-element command and a list as it is.
func (c *Command) UnmarshalYAML(node *yaml.Node) error {
	switch node.Kind {
	case yaml.ScalarNode:
		*c = Command{node.Value}
		return nil
	case yaml.SequenceNode:
		cmd := make(Command, 0, len(node.Content))
		for _, n := range node.Content {
			if n.Kind != yaml.ScalarNode {
				return errors.New("run must be a string or a list of strings")
			}
			cmd = append(cmd, n.Value)
		}
		*c = cmd
		return nil
	}
	return errors.New("run must be a string or a list of strings")
}

// UnmarshalYAML reads a string as a value of one string, and a list of strings as
// it is.
func (v *Value) UnmarshalYAML(node *yaml.Node) error {
	const want = "a with value must be a string or a list of strings"
	switch node.Kind {
	case yaml.ScalarNode:
		*v = Value{node.Value}
		return nil
	case yaml.SequenceNode:
		items := make(Value, 0, len(node.Content))
		for _, n := range node.Content {
			if n.Kind != yaml.ScalarNode {
				return errors.New(want)
			}
			items = append(items, n.Value)
		}
		*v = items
		return nil
	}
	return errors.New(want)
}

// UnmarshalYAML reads a string as one branch, and a mapping as a branch for each
// stage.
func (b *Branch) UnmarshalYAML(node *yaml.Node) error {
	switch node.Kind {
	case yaml.ScalarNode:
		*b = Branch{Name: node.Value}
		return nil
	case yaml.MappingNode:
		var stages map[string]string
		if err := node.Decode(&stages); err != nil {
			return errors.New("branch must be a string or a map of stage to branch")
		}
		*b = Branch{Stages: stages}
		return nil
	}
	return errors.New("branch must be a string or a map of stage to branch")
}

// UnmarshalYAML reads a mapping as one block of branches, and a list as a list of
// them. A block with a field it does not have is an error, as it is anywhere else.
func (b *Branches) UnmarshalYAML(node *yaml.Node) error {
	switch node.Kind {
	case yaml.MappingNode:
		block, err := decodeStrict[BranchBlock](node)
		if err != nil {
			return err
		}
		*b = Branches{block}
		return nil
	case yaml.SequenceNode:
		blocks := make(Branches, 0, len(node.Content))
		for _, n := range node.Content {
			if n.Kind != yaml.MappingNode {
				return errors.New("a block of branches must be a mapping of layout, stages, branch and lines")
			}
			block, err := decodeStrict[BranchBlock](n)
			if err != nil {
				return err
			}
			blocks = append(blocks, block)
		}
		*b = blocks
		return nil
	}
	return errors.New("branches must be a block or a list of blocks")
}

// UnmarshalYAML reads a line id alone as a line with no branch written, and a
// mapping as a line and its branch.
func (l *BranchLine) UnmarshalYAML(node *yaml.Node) error {
	switch node.Kind {
	case yaml.ScalarNode:
		*l = BranchLine{Line: node.Value}
		return nil
	case yaml.MappingNode:
		line, err := decodeStrict[branchLineFields](node)
		if err != nil {
			return err
		}
		*l = BranchLine(line)
		return nil
	}
	return errors.New("a line must be a line id or a mapping of line and branch")
}

// branchLineFields is a BranchLine without its own decoding, so decoding one does
// not call itself.
type branchLineFields BranchLine

// decodeStrict reads a mapping into T, refusing a field T does not have. A node
// decodes without the decoder's strictness, so it is written out and read again
// with it.
func decodeStrict[T any](node *yaml.Node) (T, error) {
	var out T
	text, err := yaml.Marshal(node)
	if err != nil {
		return out, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(text))
	dec.KnownFields(true)
	if err := dec.Decode(&out); err != nil {
		return out, err
	}
	return out, nil
}

// UnmarshalYAML reads a mapping as one location and a list as a list of them. A
// location with a field it does not have is an error, as it is anywhere else.
func (l *Locations) UnmarshalYAML(node *yaml.Node) error {
	switch node.Kind {
	case yaml.MappingNode:
		at, err := decodeLocation(node)
		if err != nil {
			return err
		}
		*l = Locations{at}
		return nil
	case yaml.SequenceNode:
		locations := make(Locations, 0, len(node.Content))
		for _, n := range node.Content {
			at, err := decodeLocation(n)
			if err != nil {
				return err
			}
			locations = append(locations, at)
		}
		*l = locations
		return nil
	}
	return errors.New("at must be a location or a list of locations")
}

// decodeLocation reads one location, refusing a field it does not have. A node
// decodes without the decoder's strictness, so it is written out and read again
// with it.
func decodeLocation(node *yaml.Node) (At, error) {
	if node.Kind != yaml.MappingNode {
		return At{}, errors.New("a location must be a mapping of file, key, format and lines")
	}
	return decodeStrict[At](node)
}

// UnmarshalYAML reads managedBy as one team id or a list of them.
func (m *ManagedBy) UnmarshalYAML(node *yaml.Node) error {
	switch node.Kind {
	case yaml.ScalarNode:
		*m = ManagedBy{node.Value}
		return nil
	case yaml.SequenceNode:
		ids := make(ManagedBy, 0, len(node.Content))
		for _, n := range node.Content {
			if n.Kind != yaml.ScalarNode {
				return errors.New("managedBy must be a team id or a list of team ids")
			}
			ids = append(ids, n.Value)
		}
		*m = ids
		return nil
	}
	return errors.New("managedBy must be a team id or a list of team ids")
}
