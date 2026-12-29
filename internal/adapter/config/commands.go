package config

import (
	"strings"

	"go.yaml.in/yaml/v3"
)

// coreOrders is a setting of spigot.yml.
const coreOrders = "commands.replace-commands"

var usualCoreOrders = []string{"setblock", "summon", "testforblock", "tellraw"}

func (c *Config) loadCommands() error {
	root, err := c.yaml(c.opt.CommandsFile)
	if err != nil {
		return err
	}
	flags := settings{layers: []layer{{file: c.opt.CommandsFile, root: root}}, warnf: c.warnf}
	c.FlatOperators = flags.flag("ignore-vanilla-permissions", false)
	c.VanillaOrders = nil
	if list := child(root, "command-block-overrides"); list != nil {
		c.VanillaOrders = words(list)
	}
	c.Aliases = map[string][]string{}
	entries(child(root, "aliases"), func(name string, n *yaml.Node) {
		if commands := words(n); len(commands) > 0 {
			c.Aliases[name] = commands
		}
	})
	return nil
}

// words reads a list, or a single value as a list of one.
func words(n *yaml.Node) []string {
	switch n.Kind {
	case yaml.ScalarNode:
		return []string{n.Value}
	case yaml.SequenceNode:
		var out []string
		for _, item := range n.Content {
			if item = resolve(item); item.Kind == yaml.ScalarNode && !isNull(item) {
				out = append(out, item.Value)
			}
		}
		return out
	}
	return nil
}

// Permission is one entry of permissions.yml.
type Permission struct {
	Name        string
	Description string
	Default     Default
	Children    map[string]bool // false takes the permission away
}

// Default says who has a permission that nobody granted.
type Default uint8

const (
	Operators Default = iota
	NotOperators
	Everybody
	Nobody
)

var defaults = map[string]Default{
	"op": Operators, "isop": Operators, "operator": Operators, "isoperator": Operators, "admin": Operators, "isadmin": Operators,
	"!op": NotOperators, "notop": NotOperators, "!operator": NotOperators, "notoperator": NotOperators, "!admin": NotOperators, "notadmin": NotOperators,
	"true": Everybody, "false": Nobody,
}

// Permissions reads the permissions file. Permissions that are described inside their parent are listed on their own too.
func (c *Config) Permissions() ([]Permission, error) {
	root, err := c.yaml(c.PermissionsFile)
	if err != nil {
		return nil, err
	}
	return c.permissions(nil, root, Operators, 0), nil
}

func (c *Config) permissions(out []Permission, n *yaml.Node, inherited Default, depth int) []Permission {
	if depth > maxMergeDepth {
		return out
	}
	entries(n, func(name string, n *yaml.Node) {
		p := Permission{Name: name, Default: inherited, Children: map[string]bool{}}
		if v := child(n, "description"); v != nil {
			p.Description = v.Value
		}
		if v := child(n, "default"); v != nil {
			known := false
			if p.Default, known = defaults[strings.ToLower(v.Value)]; !known {
				c.warnf("%s: %s: %q is not a default, so only operators have this permission", c.PermissionsFile, name, v.Value)
			}
		}
		children := child(n, "children")
		if children != nil {
			for _, name := range words(children) {
				p.Children[name] = true
			}
		}
		out = append(out, p)
		entries(children, func(name string, n *yaml.Node) {
			p.Children[name] = n.Kind != yaml.ScalarNode || strings.EqualFold(n.Value, "true")
			if n.Kind == yaml.MappingNode {
				out = c.permissions(out, &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{scalar(name), n}}, p.Default, depth+1)
			}
		})
	})
	return out
}
