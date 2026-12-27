package config

import (
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

const maxMergeDepth = 8

// parseYAML takes an empty file for an empty mapping.
func parseYAML(data []byte) (*yaml.Node, error) {
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil {
		if strings.Contains(err.Error(), "unknown anchor") { // the original text shows the value, which may be a secret
			return nil, errors.New("a value that starts with * must be in quotes")
		}
		return nil, err
	}
	if document.Kind != yaml.DocumentNode || isNull(document.Content[0]) {
		return &yaml.Node{Kind: yaml.MappingNode}, nil
	}
	root := resolve(document.Content[0])
	if root.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("line %d: expected settings in the form \"name: value\"", root.Line)
	}
	return root, nil
}

func resolve(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

func isNull(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.Tag == "!!null" }

// child returns the value of a key or nil. As in Bukkit the last of several equal keys wins.
func child(n *yaml.Node, key string) *yaml.Node { return childAt(n, key, 0) }

func childAt(n *yaml.Node, key string, depth int) *yaml.Node {
	n = resolve(n)
	if n == nil || n.Kind != yaml.MappingNode || depth > maxMergeDepth {
		return nil
	}
	for i := len(n.Content) - 2; i >= 0; i -= 2 {
		if n.Content[i].Value == key && n.Content[i].Kind == yaml.ScalarNode {
			if value := resolve(n.Content[i+1]); !isNull(value) {
				return value
			}
			return nil
		}
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Tag != "!!merge" {
			continue
		}
		merged := []*yaml.Node{n.Content[i+1]}
		if list := resolve(n.Content[i+1]); list.Kind == yaml.SequenceNode {
			merged = list.Content
		}
		for _, m := range merged {
			if value := childAt(m, key, depth+1); value != nil {
				return value
			}
		}
	}
	return nil
}

// at follows a path of names that are joined by dots.
func at(n *yaml.Node, path string) *yaml.Node {
	for name := range strings.SplitSeq(path, ".") {
		n = child(n, name)
	}
	return n
}

// entries calls f for every name and value of a mapping.
func entries(n *yaml.Node, f func(name string, value *yaml.Node)) {
	n = resolve(n)
	if n == nil || n.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if value := resolve(n.Content[i+1]); n.Content[i].Kind == yaml.ScalarNode && n.Content[i].Tag != "!!merge" && !isNull(value) {
			f(n.Content[i].Value, value)
		}
	}
}
