package config

import (
	"embed"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

//go:embed unsupported
var unsupportedFiles embed.FS

// unsupported holds the settings without effect and their defaults. What has no meaning in Gopher is not listed and passes silently.
// Those are all in server.properties, the files of Paper have none.
var unsupported = struct{ properties, laterProperties *yaml.Node }{
	properties:      table("properties"),
	laterProperties: table("later-properties"), // before 26.4, which brought them
}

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

// lookForUnsupported notes the settings of server.properties that differ from their defaults and do nothing.
func (c *Config) lookForUnsupported(root, table *yaml.Node) {
	entries(table, func(name string, usual *yaml.Node) {
		if actual := child(root, name); actual != nil && !same(actual.Value, usual.Value) {
			c.ignored = append(c.ignored, name)
		}
	})
}

// reportUnsupported names them in one line.
func (c *Config) reportUnsupported() {
	if len(c.ignored) > 0 {
		c.warnf("These changed settings have no effect in Gopher: %s in %s", strings.Join(c.ignored, ", "), c.opt.PropertiesFile)
	}
}

func same(actual, usual string) bool {
	a, errA := strconv.ParseFloat(actual, 64)
	b, errB := strconv.ParseFloat(usual, 64)
	return errA == nil && errB == nil && a == b || strings.EqualFold(actual, usual)
}
