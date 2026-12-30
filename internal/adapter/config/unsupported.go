package config

import (
	"embed"
	"maps"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

//go:embed unsupported
var unsupportedFiles embed.FS

// unsupported holds the settings without effect and their defaults. What has no meaning in Gopher is not listed and passes silently.
var unsupported = struct{ properties, laterProperties, global, world, spigotWorld *yaml.Node }{
	properties:      table("properties"),
	laterProperties: table("later-properties"), // before 26.4, which brought them
	global:          table("global"),
	world:           table("world"),
	spigotWorld:     table("spigot-world"),
}

// whole marks a mapping whose names are free, so that it is compared as one value.
const whole = "!whole"

// together marks a mapping in which nothing has an effect, so that many changes in it are named once.
const (
	together = "!together"
	mostOwn  = 2
)

func table(name string) *yaml.Node {
	data, err := unsupportedFiles.ReadFile("unsupported/" + name + ".yml")
	if err != nil {
		panic(err)
	}
	root, err := parseYAML(data)
	if err != nil {
		panic(err)
	}
	return root
}

// ignored are the settings of one file that differ from their defaults and do nothing.
type ignored struct {
	file  string
	names []string
}

func (c *Config) lookForUnsupported(file, prefix string, root, table *yaml.Node, names map[string]string) {
	changed := appendChanged(nil, prefix, root, table)
	for _, old := range slices.Sorted(maps.Keys(names)) {
		actual, usual := at(root, old), at(table, names[old])
		if actual != nil && usual != nil && at(root, names[old]) == nil && !same(actual, usual) {
			changed = append(changed, old)
		}
	}
	if n := len(c.ignored); n > 0 && c.ignored[n-1].file == file {
		c.ignored[n-1].names = append(c.ignored[n-1].names, changed...)
	} else if len(changed) > 0 {
		c.ignored = append(c.ignored, ignored{file, changed})
	}
}

// reportUnsupported says in one line what was found since the last call.
func (c *Config) reportUnsupported() {
	if len(c.ignored) == 0 {
		return
	}
	parts := make([]string, len(c.ignored))
	for i, x := range c.ignored {
		parts[i] = strings.Join(x.names, ", ") + " in " + x.file
	}
	c.ignored = nil
	c.warnf("These changed settings have no effect in Gopher: %s", strings.Join(parts, "; "))
}

func appendChanged(changed []string, prefix string, root, table *yaml.Node) []string {
	entries(table, func(name string, usual *yaml.Node) {
		actual := child(root, name)
		switch {
		case actual == nil:
		case usual.Kind == yaml.MappingNode && len(usual.Content) > 0 && usual.Tag != whole:
			inside := appendChanged(nil, prefix+name+".", actual, usual)
			if usual.Tag == together && len(inside) > mostOwn {
				inside = []string{prefix + name + ".*"}
			}
			changed = append(changed, inside...)
		case !same(actual, usual):
			changed = append(changed, prefix+name)
		}
	})
	return changed
}

// same ends where the two differ, so it walks no further than the default.
func same(actual, usual *yaml.Node) bool {
	actual = resolve(actual)
	if actual.Kind != usual.Kind || len(actual.Content) != len(usual.Content) {
		return false
	}
	switch usual.Kind {
	case yaml.ScalarNode:
		if actual.Value == usual.Value {
			return true
		}
		a, errA := strconv.ParseFloat(actual.Value, 64)
		b, errB := strconv.ParseFloat(usual.Value, 64)
		return errA == nil && errB == nil && a == b || strings.EqualFold(actual.Value, usual.Value)
	case yaml.MappingNode:
		equal := true
		entries(usual, func(name string, value *yaml.Node) {
			other := child(actual, name)
			equal = equal && other != nil && same(other, value)
		})
		return equal
	}
	return slices.EqualFunc(actual.Content, usual.Content, same)
}
