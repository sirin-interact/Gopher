package config

import (
	"errors"
	"slices"

	"go.yaml.in/yaml/v3"
)

// silentProperties are in the files of the game and mean nothing here.
var silentProperties = []setting{
	{"debug", false}, {"enable-jmx-monitoring", false}, {"enforce-secure-profile", true}, {"max-tick-time", 60000},
	{"text-filtering-config", ""}, {"text-filtering-version", 0}, {"use-native-transport", true},
}

// newProperties came with 26.4.
var newProperties = []string{"allowed-connection-ids", "enable-legacy-status", "key-rotation-period-seconds", "status-contact-details"}

// withUnsupported adds the settings without effect, so that whoever edits the file finds all of them.
func withUnsupported(known []setting, table *yaml.Node) []setting {
	var add func(prefix string, table *yaml.Node)
	add = func(prefix string, table *yaml.Node) {
		entries(table, func(name string, n *yaml.Node) {
			if n.Kind == yaml.MappingNode && len(n.Content) > 0 && n.Tag != whole {
				add(prefix+name+".", n)
				return
			}
			n = plainNode(n)
			known = append(known, setting{prefix + name, n})
		})
	}
	add("", table)
	return known
}

// plainNode takes the marks of the tables away.
func plainNode(n *yaml.Node) *yaml.Node {
	clean := *n
	if clean.Tag == whole || clean.Tag == together {
		clean.Tag = ""
	}
	if clean.Kind == yaml.ScalarNode {
		clean.Line, clean.Column = 0, 0
	}
	return &clean
}

const (
	aboutBukkit = "# These settings come from Bukkit. The other files are spigot.yml, config/paper-global.yml and config/paper-world-defaults.yml.\n\n"
	aboutSpigot = "# These settings come from Spigot. A world gets settings of its own under world-settings, next to default.\n\n"

	commandsFile = "# aliases are commands that run others. $1 stands for the first word behind them, and $1- for all of them.\n\n" +
		"command-block-overrides: []\nignore-vanilla-permissions: false\naliases:\n  icanhasbukkit:\n  - version $1-\n"

	spigotVersion = 12 // of spigot.yml
	paperVersion  = 31 // of both files of Paper before 26.4
)

// createOld makes the files that Paper has before 26.4, where bukkit.yml and spigot.yml count.
func (c *Config) createOld(world []setting) error {
	bukkit, spigot := []setting{{"aliases", "now-in-commands.yml"}}, []setting{}
	var paperGlobal, paperWorld []setting
	reverse := func(names map[string]string) map[string]string {
		old := map[string]string{}
		for was, now := range names {
			old[now] = was
		}
		return old
	}
	share := func(s setting, bukkitNames, spigotNames, former map[string]string, prefix string, rest *[]setting) {
		if old := bukkitNames[s.key]; old != "" {
			bukkit = append(bukkit, setting{old, oldValue(old, s.value)})
		} else if old := spigotNames[s.key]; old != "" {
			spigot = append(spigot, setting{prefix + old, oldValue(old, s.value)})
		} else if old := former[s.key]; old != "" {
			*rest = append(*rest, setting{old, s.value})
		} else {
			*rest = append(*rest, s)
		}
	}
	formerly, formerlyInWorlds := reverse(formerGlobal), reverse(formerWorld)
	for _, s := range withUnsupported(slices.Clone(c.global.known), unsupported.global) {
		if s.key == "misc.enable-nether" {
			s.value = c.Nether
		}
		share(s, bukkitGlobal, spigotGlobal, formerly, "", &paperGlobal)
	}
	const everywhere = "world-settings.default."
	for _, s := range withUnsupported(world, unsupported.world) {
		if s.key != structureSeeds && s.key != featureSeeds { // which are a part of the game that every version has other values for
			share(s, bukkitWorld, spigotWorlds, formerlyInWorlds, everywhere, &paperWorld)
		}
	}
	for _, s := range withUnsupported(nil, unsupported.spigotWorld) {
		spigot = append(spigot, setting{everywhere + s.key, s.value})
	}
	spigot = append(spigot, setting{spigotGlobal[unknownCommand], oldMessages[spigotGlobal[unknownCommand]]})
	spigot = append(spigot, setting{coreOrders, usualCoreOrders})
	err := errors.Join(
		c.createSettings(c.opt.BukkitFile, aboutBukkit, "", 0, bukkit),
		c.createSettings(c.opt.SpigotFile, aboutSpigot, "config-version", spigotVersion, spigot),
		c.createCommands(),
	)
	if !c.before119 {
		err = errors.Join(err, c.create(c.paperFile("paper-global.yml"), paperVersion, paperGlobal),
			c.create(c.paperFile("paper-world-defaults.yml"), paperVersion, paperWorld))
	}
	if !atLeast(c.opt.Version, "26.1") {
		err = errors.Join(err, createFile(c.path(c.PermissionsFile), ""), createFile(c.path(helpFile), "# Topics for /help that plugins do not bring themselves.\n{}\n"))
	}
	return err
}

func (c *Config) createCommands() error { return createFile(c.path(c.opt.CommandsFile), commandsFile) }

// oldValue is a default in the form that it had in spigot.yml.
func oldValue(name string, value any) any {
	if message := oldMessages[name]; message != "" {
		return message
	}
	switch name {
	case "commands.tab-complete": // how many letters a player has to type
		return 0
	case "seed-slime":
		return usualSlimes
	}
	return value
}
