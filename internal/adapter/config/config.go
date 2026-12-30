// Package config reads the settings of an existing Paper folder in place, including bukkit.yml and spigot.yml while they still count.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

const (
	globalVersion = 32 // of paper-global.yml since it contains the settings of bukkit.yml and spigot.yml
	worldVersion  = 33
	netherVersion = 31 // since then it also has allow-nether of server.properties

	velocitySecret = "PAPER_VELOCITY_SECRET" // environment variable that Paper reads too
)

// Options say where the files are. Empty names stand for the usual ones.
type Options struct {
	Dir        string            // server folder
	Version    string            // of Minecraft, some defaults depend on it
	Properties map[string]string // from the command line, instead of server.properties
	Universe   string            // from the command line, instead of misc.world-container

	PropertiesFile, BukkitFile, SpigotFile, PaperFile, CommandsFile, PaperDir string

	Log Logger
}

type Logger interface {
	Infof(format string, args ...any)
	Warnf(format string, args ...any)
}

// Config holds what the server honours. Loading it names the changed settings that it does not honour.
type Config struct {
	Properties
	Global
	Aliases       map[string][]string // of commands.yml
	VanillaOrders []string            // commands of the game that command blocks run although a plugin has one of the same name, * for all
	FlatOperators bool                // only permissions decide about commands, not the levels of operators
	CoreOrders    []string            // commands of the game that hide those of plugins with the same name
	UserCacheFile string

	opt        Options
	read       func(path string) ([]byte, error)
	properties settings
	global     settings
	worlds     []layer
	perWorld   *yaml.Node // world-settings of a spigot.yml that is still in use

	oldPerWorld *yaml.Node // the same of paper.yml
	hasGlobal   bool
	hasOld      bool
	before119   bool // paper.yml counts, as long as the files that have replaced it do not exist
	ignored     []ignored
	warned      sync.Map // what was said about settings that several worlds share
}

// Load reads all files and writes none.
func Load(o Options) (*Config, error) { return load(o, os.ReadFile) }

func load(o Options, read func(path string) ([]byte, error)) (*Config, error) {
	for name, usual := range map[*string]string{
		&o.PropertiesFile: "server.properties", &o.BukkitFile: "bukkit.yml", &o.SpigotFile: "spigot.yml",
		&o.PaperFile: "paper.yml", &o.CommandsFile: "commands.yml", &o.PaperDir: "config",
	} {
		if *name == "" {
			*name = usual
		}
	}
	c := &Config{opt: o, read: read}
	if err := c.loadProperties(); err != nil {
		return nil, err
	}
	if err := c.loadPaper(); err != nil {
		return nil, err
	}
	if err := c.loadCommands(); err != nil {
		return nil, err
	}
	c.reportUnsupported()
	c.reportForks()
	return c, nil
}

const helpFile = "help.yml"

// WithoutPlugins names what an owner has written into the file for the help, which only the one with plugins reads. Its usual
// content are comments.
func (c *Config) WithoutPlugins() {
	root, err := c.yaml(helpFile)
	if err != nil {
		c.warnf("%v", err)
		return
	}
	var names []string
	entries(root, func(name string, _ *yaml.Node) { names = append(names, name) })
	if len(names) > 0 {
		c.warnf("Without plugins these settings have no effect in Gopher: %s in %s", strings.Join(names, ", "), helpFile)
	}
}

// warnf says everything once.
func (c *Config) warnf(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	if _, said := c.warned.LoadOrStore(line, true); !said {
		c.opt.Log.Warnf("%s", line)
	}
}

func (c *Config) path(name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(c.opt.Dir, name)
}

// yaml returns nil without an error when the file does not exist.
func (c *Config) yaml(name string) (*yaml.Node, error) {
	data, err := c.read(c.path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	root, err := parseYAML(data)
	if err != nil && !utf8.Valid(data) {
		c.warnf("%s is not saved as UTF-8, so its special letters are lost", name)
		root, err = parseYAML(bytes.ToValidUTF8(data, []byte("\ufffd")))
	}
	if err != nil {
		return nil, fmt.Errorf("config: %s: %w", name, err)
	}
	return root, nil
}

func (c *Config) loadProperties() error {
	data, err := c.read(c.path(c.opt.PropertiesFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("config: %w", err)
	}
	if !utf8.Valid(data) {
		c.warnf("%s is not saved as UTF-8 and is read as ISO 8859-1, which only suits western languages", c.opt.PropertiesFile)
	}
	file := layer{file: c.opt.PropertiesFile, root: parseProperties(data), flat: true}
	c.properties = settings{layers: []layer{file, {file: "command line", root: mapping(c.opt.Properties), flat: true}}, warnf: c.warnf}
	c.Properties = c.properties.server(c.opt.Version)
	c.lookForUnsupported(file.file, "", file.root, unsupported.properties, nil)
	if !atLeast(c.opt.Version, "26.4") {
		c.lookForUnsupported(file.file, "", file.root, unsupported.laterProperties, nil)
		c.OldStatus, c.Doors, c.Contact = true, nil, ""
	}
	c.reportRemoved(file.root)
	if child(file.root, "white-list") == nil && c.Whitelist {
		c.warnf("%s does not say whether the whitelist is on. Minecraft %s then turns it on, so only listed players can join. "+
			"Set white-list=false to let everybody in", file.file, c.opt.Version)
	}
	return nil
}

func mapping(values map[string]string) *yaml.Node {
	root := &yaml.Node{Kind: yaml.MappingNode}
	for key, value := range values {
		root.Content = append(root.Content, scalar(key), scalar(value))
	}
	return root
}

// reportRemoved names settings that Minecraft itself dropped, because the old value looks as if it still did something.
func (c *Config) reportRemoved(root *yaml.Node) {
	for _, r := range []struct{ key, was, rule string }{
		{"pvp", "true", "pvp"},
		{"spawn-monsters", "true", "spawn_monsters"},
		{"enable-command-block", "false", "command_blocks_work"},
	} {
		if v := child(root, r.key); v != nil && !strings.EqualFold(v.Value, r.was) {
			c.warnf("%s: %s=%s has no effect any more, on Paper neither. Use the game rule: gamerule %s %s",
				c.opt.PropertiesFile, r.key, v.Value, r.rule, v.Value)
		}
	}
}

func (c *Config) loadPaper() error {
	globalFile, worldFile := c.paperFile("paper-global.yml"), c.paperFile("paper-world-defaults.yml")
	global, err := c.yaml(globalFile)
	if err != nil {
		return err
	}
	worlds, err := c.yaml(worldFile)
	if err != nil {
		return err
	}
	bukkit, err := c.yaml(c.opt.BukkitFile)
	if err != nil {
		return err
	}
	spigot, err := c.yaml(c.opt.SpigotFile)
	if err != nil {
		return err
	}
	paper, err := c.beforePaper119(global, worlds)
	if err != nil {
		return err
	}
	c.hasGlobal, c.hasOld, c.before119 = global != nil, bukkit != nil || spigot != nil || paper != nil, paper != nil

	version := versionOf(global)
	if c.hasOld && version >= globalVersion {
		c.opt.Log.Infof("%s and %s are not used, because %s already contains their settings", c.opt.BukkitFile, c.opt.SpigotFile, globalFile)
		bukkit, spigot = nil, nil
	}
	var layers []layer
	if version < netherVersion {
		layers = append(layers, layer{file: c.opt.PropertiesFile, root: c.properties.layers[0].root, flat: true,
			keys: map[string]string{"misc.enable-nether": "allow-nether"}})
	}
	layers = append(layers,
		layer{file: c.opt.BukkitFile, root: bukkit, keys: bukkitGlobal, adapt: adaptOld, markup: section},
		layer{file: c.opt.SpigotFile, root: spigot, keys: spigotGlobal, adapt: adaptOld, markup: ampersand},
		layer{file: c.opt.PaperFile, root: paper, keys: oldGlobal, adapt: adaptPaper, markup: ampersand},
		layer{file: globalFile, root: global, former: formerGlobal},
	)
	given := map[string]string{}
	if c.opt.Universe != "" {
		given["misc.world-container"] = c.opt.Universe
	}
	if secret := os.Getenv(velocitySecret); secret != "" {
		given["proxies.velocity.secret"] = secret
	}
	layers = append(layers, layer{file: "command line", root: mapping(given), flat: true})
	c.global = settings{layers: layers, warnf: c.warnf}
	c.Global = c.global.global(c.opt.Version)
	c.Generators = generators(child(bukkit, "worlds"), child(global, "world-generators"))
	if c.Velocity.Enabled && c.Velocity.Secret == "" {
		return fmt.Errorf("config: %s: proxies.velocity.enabled is true but proxies.velocity.secret is empty, "+
			"so anyone could join under any name", globalFile)
	}
	if c.SocketFile() && !c.Velocity.Enabled && !c.BungeeCord.Enabled && !c.ProxyProtocol {
		return fmt.Errorf("config: %s: server-ip is a socket file, over which nobody has an address of his own. "+
			"Turn on what the proxy uses to tell it: proxies.velocity, proxies.bungee-cord or proxies.proxy-protocol in %s", c.opt.PropertiesFile, globalFile)
	}
	c.UserCacheFile = c.path("usercache.json")
	if c.opt.Universe != "" {
		c.UserCacheFile = filepath.Join(c.path(c.opt.Universe), "usercache.json")
	}

	c.perWorld, c.oldPerWorld = child(spigot, "world-settings"), child(paper, "world-settings")
	c.worlds = []layer{
		{file: globalFile, root: global, keys: map[string]string{belowZero: belowZero}},
		{file: c.opt.BukkitFile, root: bukkit, keys: bukkitWorld, adapt: intervals},
		spigotWorld(c.opt.SpigotFile, c.perWorld, "default"),
		c.oldWorld("default"),
		paperWorld(worldFile, worlds),
	}
	c.lookForUnsupported(globalFile, "", global, unsupported.global, formerGlobal)
	c.lookForUnsupported(worldFile, "", worlds, unsupported.world, formerWorld)
	if list := at(spigot, coreOrders); list != nil {
		c.CoreOrders = words(list)
	} else if spigot != nil || !atLeast(c.opt.Version, "26.4") {
		c.CoreOrders = slices.Clone(usualCoreOrders)
	}
	entries(c.perWorld, func(name string, world *yaml.Node) {
		c.lookForUnsupported(c.opt.SpigotFile, "world-settings."+name+".", world, unsupported.spigotWorld, nil)
	})
	return nil
}

func (c *Config) paperFile(name string) string {
	return filepath.ToSlash(filepath.Join(c.opt.PaperDir, name))
}

func versionOf(root *yaml.Node) int {
	v := child(root, "_version")
	if v == nil {
		return 0
	}
	n, err := strconv.Atoi(v.Value)
	if err != nil {
		return 0
	}
	return n
}

// World returns the settings of one world. files are the places of its paper-world.yml, the first one that exists is used.
func (c *Config) World(name string, files ...string) (World, error) {
	layers := append(slices.Clone(c.worlds), spigotWorld(c.opt.SpigotFile, c.perWorld, name), c.oldWorld(name))
	for _, file := range files {
		root, err := c.yaml(file)
		if err != nil {
			return World{}, err
		}
		if root != nil {
			layers = append(layers, paperWorld(file, root))
			c.lookForUnsupported(file, "", root, unsupported.world, formerWorld)
			c.reportUnsupported()
			break
		}
	}
	s := settings{layers: layers, warnf: c.warnf}
	return s.world(c.Properties), nil
}

// atLeast compares versions such as 1.21.11 and 26.3.
func atLeast(version, other string) bool {
	return slices.Compare(numbers(version), numbers(other)) >= 0
}

func numbers(version string) []int {
	var out []int
	for part := range strings.SplitSeq(version, ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			break
		}
		out = append(out, n)
	}
	return out
}
