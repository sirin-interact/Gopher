package cli

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type option struct {
	names  string // separated by spaces
	value  string // placeholder of the value, empty for a switch
	help   string
	apply  func(l *Line, value string) error
	unused string // why the option has no effect
}

const meaningless = "has no meaning in Gopher"

var options = []option{
	{names: "--port --server-port -p", value: "port", help: "listen on this port", apply: property("server-port", number(0, 65535))},
	{names: "--host --server-ip -h", value: "address", help: "listen on this address only", apply: property("server-ip", nil)},
	{names: "--max-players --size -s", value: "number", help: "how many players may join", apply: property("max-players", number(0, 1<<31-1))},
	{names: "--online-mode -o", value: "true|false", help: "check that players own the game", apply: property("online-mode", boolean)},
	{names: "--world --level-name -w", value: "name", help: "name of the world", apply: property("level-name", present)},
	{names: "--minecraft", value: "version", help: "Minecraft version to run, normally the one that saved the world",
		apply: text(func(l *Line) *string { return &l.Minecraft })},
	{names: "--universe --world-container --world-dir -W", value: "folder", help: "folder that contains the world",
		apply: text(func(l *Line) *string { return &l.WorldContainer })},
	{names: "--plugins -P", value: "folder", help: "plugin folder, normally plugins", apply: text(func(l *Line) *string { return &l.Plugins })},
	{names: "--add-plugin --add-extra-plugin-jar", value: "jar", help: "load one more plugin, may be repeated",
		apply: list(func(l *Line) *[]string { return &l.ExtraPlugins })},
	{names: "--add-plugin-dir --add-extra-plugin-dir", value: "folder", help: "load the plugins of one more folder, may be repeated",
		apply: list(func(l *Line) *[]string { return &l.ExtraPluginDirs })},
	{names: "--no-plugins", help: "start without any plugin", apply: on(func(l *Line) *bool { return &l.NoPlugins })},
	{names: "--config -c", value: "file", help: "use this file instead of server.properties",
		apply: text(func(l *Line) *string { return &l.PropertiesFile })},
	{names: "--bukkit-settings -b", value: "file", help: "use this file instead of bukkit.yml",
		apply: text(func(l *Line) *string { return &l.BukkitFile })},
	{names: "--spigot-settings -S", value: "file", help: "use this file instead of spigot.yml",
		apply: text(func(l *Line) *string { return &l.SpigotFile })},
	{names: "--commands-settings -C", value: "file", help: "use this file instead of commands.yml",
		apply: text(func(l *Line) *string { return &l.CommandsFile })},
	{names: "--paper-dir --paper-settings-directory", value: "folder", help: "folder of paper-global.yml, normally config",
		apply: text(func(l *Line) *string { return &l.PaperDir })},
	{names: "--paper --paper-settings", value: "file", help: "use this file instead of paper.yml, which only servers up to 1.18 have",
		apply: text(func(l *Line) *string { return &l.PaperFile })},
	{names: "--no-backup", help: "do not copy an existing world before the first change to it", apply: on(func(l *Line) *bool { return &l.NoBackup })},
	{names: "--safeMode", help: "start without the datapacks of the world", apply: on(func(l *Line) *bool { return &l.SafeMode })},
	{names: "--forceUpgrade", help: "convert all chunks of older versions before the server starts", apply: on(func(l *Line) *bool { return &l.ConvertAll })},
	{names: "--eraseCache", help: "with --forceUpgrade, compute light and height maps of all chunks anew", apply: on(func(l *Line) *bool { return &l.EraseCache })},
	{names: "--recreateRegionFiles", help: "with --forceUpgrade, write all chunks into new files, which can be smaller",
		apply: on(func(l *Line) *bool { return &l.Rewrite })},
	{names: "--bonusChest", help: "put a chest with a few things near the spawn of a new world", apply: on(func(l *Line) *bool { return &l.BonusChest })},
	{names: "--initSettings", help: "write missing configuration files and exit", apply: on(func(l *Line) *bool { return &l.InitSettings })},
	{names: "--java", value: "path", help: "Java executable or home", apply: text(func(l *Line) *string { return &l.Java })},
	{names: "--roma", help: "run plugins without Java's own virtual machine (experimental)", apply: on(func(l *Line) *bool { return &l.Roma })},
	{names: "--keep-heap", help: "never lower the plugin heap set by -Xmx", apply: on(func(l *Line) *bool { return &l.KeepHeap })},
	{names: "--offline", help: "never download anything", apply: on(func(l *Line) *bool { return &l.Offline })},
	{names: "--nogui", help: "accepted, there is no window", apply: func(*Line, string) error { return nil }},
	{names: "--noconsole", help: "do not read commands from the console", apply: on(func(l *Line) *bool { return &l.NoConsole })},
	{names: "--nojline", help: "read plain lines, without editing", apply: on(func(l *Line) *bool { return &l.NoEditor })},
	{names: "--pidFile", value: "file", help: "write the process id to this file", apply: text(func(l *Line) *string { return &l.PIDFile })},
	{names: "--version -v", help: "show the version", apply: action(Version)},
	{names: "--help -?", help: "show this help", apply: action(Help)},

	{names: "--server-name", value: "name", unused: meaningless},
	{names: "--serverId", value: "id", unused: meaningless},
	{names: "--jfrProfile", unused: meaningless},
	{names: "--demo", unused: meaningless},
	{names: "--export-config-docs", value: "folder", unused: meaningless},
}

// find also knows long names with a single dash, such as -nogui.
func find(name string) *option {
	i := slices.IndexFunc(options, func(o option) bool {
		names := strings.Fields(o.names)
		return slices.Contains(names, name) || slices.Contains(names, "-"+name)
	})
	if i < 0 {
		return nil
	}
	return &options[i]
}

const usage = `Usage: gopher [options]               start the server in this folder
       gopher provision [version...]  prepare game data without starting
       gopher update [version]        replace this program by the newest or the named release of Gopher
       gopher version

A start line written for Paper works as it is: gopher java -Xmx4G -jar paper.jar nogui
Options of the JVM, such as -Xmx4G, apply to the plugins.

`

// Usage is the text of --help.
func Usage() string {
	var b strings.Builder
	b.WriteString(usage)
	for _, o := range options {
		if o.unused != "" {
			continue
		}
		names := strings.ReplaceAll(o.names, " ", ", ")
		if o.value != "" {
			names += " <" + o.value + ">"
		}
		fmt.Fprintf(&b, "  %s\n        %s\n", names, o.help)
	}
	return b.String()
}

func text(field func(*Line) *string) func(*Line, string) error {
	return func(l *Line, value string) error {
		*field(l) = value
		return present(value)
	}
}

func list(field func(*Line) *[]string) func(*Line, string) error {
	return func(l *Line, value string) error {
		f := field(l)
		*f = append(*f, value)
		return present(value)
	}
}

func on(field func(*Line) *bool) func(*Line, string) error {
	return func(l *Line, _ string) error {
		*field(l) = true
		return nil
	}
}

func action(a Action) func(*Line, string) error {
	return func(l *Line, _ string) error {
		l.Action = a
		return nil
	}
}

func property(key string, check func(string) error) func(*Line, string) error {
	return func(l *Line, value string) error {
		l.Properties[key] = value
		if check == nil {
			return nil
		}
		return check(value)
	}
}

func present(value string) error {
	if value == "" {
		return errors.New("the value is empty")
	}
	return nil
}

func boolean(value string) error {
	if !strings.EqualFold(value, "true") && !strings.EqualFold(value, "false") {
		return fmt.Errorf("%q is neither true nor false", value)
	}
	return nil
}

func number(low, high int) func(string) error {
	return func(value string) error {
		if n, err := strconv.Atoi(value); err != nil || n < low || n > high {
			return fmt.Errorf("%q is not a number from %d to %d", value, low, high)
		}
		return nil
	}
}
