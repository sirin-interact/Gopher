package config

import (
	"embed"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

//go:embed unsupported
var unsupportedFiles embed.FS

// unsupported holds the settings without effect and their defaults. What has no meaning in Gopher is not listed and passes silently.
var unsupported = struct{ properties, global, world, bukkit, spigot, spigotWorld, commands *yaml.Node }{
	properties:  table("properties"),
	global:      table("global"),
	world:       table("world"),
	bukkit:      table("bukkit"),
	spigot:      table("spigot"),
	spigotWorld: table("spigot-world"),
	commands:    table("commands"),
}

// whole marks a mapping whose names are free, so that it is compared as one value.
const whole = "!whole"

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

func (c *Config) reportUnsupported(file, prefix string, root, table *yaml.Node) {
	if changed := appendChanged(nil, prefix, root, table); len(changed) > 0 {
		c.warnf("%s: these changed settings have no effect yet: %s", file, strings.Join(changed, ", "))
	}
}

func appendChanged(changed []string, prefix string, root, table *yaml.Node) []string {
	entries(table, func(name string, usual *yaml.Node) {
		actual := child(root, name)
		switch {
		case actual == nil:
		case usual.Kind == yaml.MappingNode && len(usual.Content) > 0 && usual.Tag != whole:
			changed = appendChanged(changed, prefix+name+".", actual, usual)
		case !same(actual, usual):
			name = prefix + name
			if actual.Kind == yaml.ScalarNode && len(actual.Value) <= 60 && !strings.Contains(name, "password") {
				name += "=" + actual.Value
			}
			changed = append(changed, name)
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
