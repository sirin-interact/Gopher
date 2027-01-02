package config

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"go.yaml.in/yaml/v3"
)

const newest = "26.4.1"

type messages struct{ info, warn []string }

func (m *messages) Infof(format string, args ...any) {
	m.info = append(m.info, fmt.Sprintf(format, args...))
}
func (m *messages) Warnf(format string, args ...any) {
	m.warn = append(m.warn, fmt.Sprintf(format, args...))
}

// files stands for a server folder.
type files map[string]string

func (f files) read(path string) ([]byte, error) {
	content, ok := f[filepath.ToSlash(path)]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return []byte(content), nil
}

func (f files) load(t testing.TB) (*Config, *messages) {
	t.Helper()
	log := &messages{}
	c, err := load(Options{Version: newest, Log: log}, f.read)
	if err != nil {
		t.Fatal(err)
	}
	return c, log
}

func world(t testing.TB, c *Config, name string, files ...string) World {
	t.Helper()
	w, err := c.World(name, files...)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

const (
	globalPath = "config/paper-global.yml"
	worldPath  = "config/paper-world-defaults.yml"
)

// everything is all that other packages see of a configuration.
type everything struct {
	Properties
	Global
	World
}

func seen(t testing.TB, c *Config) everything {
	return everything{c.Properties, c.Global, world(t, c, "world")}
}

func nested(key, value string) string {
	var b strings.Builder
	names := strings.Split(key, ".")
	for i, name := range names {
		fmt.Fprintf(&b, "%s%s:", strings.Repeat("  ", i), name)
		if i < len(names)-1 {
			b.WriteByte('\n')
		}
	}
	return b.String() + " " + value + "\n"
}

// one loads a folder in which a single setting differs from a minimal configuration.
func one(t *testing.T, file, key, value string) (everything, *messages) {
	t.Helper()
	properties := "white-list=true\nresource-pack=https://example.org/a.zip\nresource-pack-sha1=" + strings.Repeat("a", 40) + "\n"
	global, worlds := "_version: 32\n", "_version: 33\n"
	folder := files{}
	switch file {
	case "server.properties":
		properties += key + "=" + value + "\n"
	case "global":
		if key != "proxies.velocity.secret" && strings.HasPrefix(key, "proxies.velocity.") {
			value += "\n    secret: word"
		}
		global += nested(key, value)
	case "world":
		worlds += nested(key, value)
	default:
		global = "_version: 31\n"
		folder[file+".yml"] = nested(key, value)
	}
	folder["server.properties"], folder[globalPath], folder[worldPath] = properties, global, worlds
	c, log := folder.load(t)
	return seen(t, c), log
}

func TestEveryKeyIsTreatedByItsClass(t *testing.T) {
	list, err := os.ReadFile("testdata/keys.txt")
	if err != nil {
		t.Fatal(err)
	}
	usual, log := one(t, "server.properties", "white-list", "true")
	if len(log.warn) > 0 {
		t.Fatalf("the defaults warn: %q", log.warn)
	}
	count := map[string]int{}
	for line := range strings.Lines(string(list)) {
		words := strings.SplitN(strings.TrimSpace(line), " ", 4)
		class, file, key, value := words[0], words[1], words[2], words[3]
		count[class]++
		got, log := one(t, file, key, value)
		if len(log.warn) > 0 {
			t.Errorf("%s %s=%s warns: %q", file, key, value, log.warn)
		}
		if secret := strings.HasPrefix(key, "proxies.velocity.") && class == "honoured"; secret && key != "proxies.velocity.secret" {
			got.Velocity.Secret = ""
		}
		if changed := !reflect.DeepEqual(got, usual); changed != (class == "honoured") {
			t.Errorf("%s %s=%s: is listed as %s, but changed the result: %v", file, key, value, class, changed)
		}
	}
	if count["honoured"] != 466 || count["silent"] != 58 {
		t.Errorf("unexpected number of keys: %v", count)
	}
	n := 0
	entries(unsupported.properties, func(key string, _ *yaml.Node) {
		n++
		got, log := one(t, "server.properties", key, "417")
		if len(log.warn) != 1 || !strings.Contains(log.warn[0], " "+key+" in server.properties") {
			t.Errorf("%s=417: want one warning with the key, got %q", key, log.warn)
		}
		if !reflect.DeepEqual(got, usual) {
			t.Errorf("%s has an effect but is listed as unsupported", key)
		}
	})
	if n != 3 {
		t.Errorf("%d settings have no effect", n)
	}
}

func TestLimitsOfTexts(t *testing.T) {
	c, log := files{"server.properties": "white-list=false\n", globalPath: "item-validation: {book: {author: 1, page: 2, title: 3}, display-name: 4, lore-line: 5}\n"}.load(t)
	if want := (item.TextLimits{Author: 1, Page: 2, Title: 3, Name: 4, Line: 5}); c.Texts != want || len(log.warn) != 0 {
		t.Errorf("got %+v, want %+v, %q", c.Texts, want, log.warn)
	}
	c, log = files{"server.properties": "white-list=false\n", globalPath: "item-validation: {lore-line: -1}\n"}.load(t)
	if want := item.UsualTexts; c.Texts.Line != 1 || c.Texts.Name != want.Name || len(log.warn) != 1 {
		t.Errorf("a negative length: %+v, %q", c.Texts, log.warn)
	}
}

func TestWarningsThatAreSwitchedOff(t *testing.T) {
	const ms = time.Millisecond
	for _, x := range []struct {
		key, value   string
		after, every time.Duration
	}{
		{"timeout-seconds", "60", 10000 * ms, 5000 * ms}, {"early-warning-delay", "20000", 20000 * ms, 5000 * ms}, {"early-warning-every", "1000", 10000 * ms, 1000 * ms},
		{"early-warning-delay", "-1", -1, 0}, {"early-warning-delay", "50", 2000 * ms, 5000 * ms}, {"early-warning-every", "0", -1, 0},
	} {
		if got, log := one(t, "global", "watchdog."+x.key, x.value); got.WarnAfter != x.after || got.WarnEvery != x.every || got.Timeout != time.Minute || len(log.warn) != 0 {
			t.Errorf("%s %s: after %v, every %v, %q", x.key, x.value, got.WarnAfter, got.WarnEvery, log.warn)
		}
	}
	for value, quiet := range map[string]bool{"true": false, "false": true} {
		if got, log := one(t, "bukkit", "settings.warn-on-overload", value); got.QuietOverload != quiet || len(log.warn) != 0 {
			t.Errorf("warn-on-overload %s: %v, %q", value, got.QuietOverload, log.warn)
		}
	}
}

func TestFormerNames(t *testing.T) {
	got, log := one(t, "global", "commands.time-command-affects-all-worlds", "true")
	if len(log.warn) != 0 || !got.SharedTime {
		t.Errorf("%q", log.warn)
	}
	if got, log = one(t, "world", "entities.behavior.nerf-pigmen-from-nether-portals", "true"); len(log.warn) != 0 || !got.Behavior.NerfPortalPiglins {
		t.Errorf("%q", log.warn)
	}
	c, _ := files{globalPath: "misc: {strict-advancement-dimension-check: true}\nadvancements: {strict-dimension-check: false}\n"}.load(t)
	if c.StrictAdvancements {
		t.Error("the former name wins")
	}
}

func TestUnsupportedDefaultsAreSilent(t *testing.T) {
	if _, log := (files{"server.properties": "white-list=false\nenable-jmx-monitoring=False\ntext-filtering-config=\ntext-filtering-version=0.0\n"}).load(t); len(log.warn) > 0 {
		t.Errorf("got %q", log.warn)
	}
}

// The new files were written by Paper's own converter from the old ones, in which every setting has a value of its own.
func TestOldFilesMeanTheSameAsConvertedOnes(t *testing.T) {
	read := func(name string) string {
		data, err := os.ReadFile("testdata/converted/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	old, _ := files{"bukkit.yml": read("bukkit.yml"), "spigot.yml": read("spigot.yml")}.load(t)
	converted, _ := files{globalPath: read("paper-global.yml"), worldPath: read("paper-world-defaults.yml")}.load(t)
	got, want := seen(t, old), seen(t, converted)
	got.FreeCommands = want.FreeCommands // the converter forgets that the list is empty
	got.Unknown = want.Unknown           // and has no place for this and the next one
	got.QuietOverload = want.QuietOverload
	if !reflect.DeepEqual(got, want) {
		t.Errorf("old files:\n%+v\nconverted files:\n%+v", got.Global, want.Global)
		t.Errorf("old files:\n%+v\nconverted files:\n%+v", got.World, want.World)
	}
	if usual, _ := (files{}).load(t); reflect.DeepEqual(seen(t, usual), seen(t, old)) {
		t.Error("the old files have no effect")
	}
}

func TestPrecedence(t *testing.T) {
	bukkit := "settings: {allow-end: false}\nspawn-limits: {monsters: 71, animals: 12, axolotls: 9}\nticks-per: {autosave: 7000}\n" +
		"worlds: {lobby: {generator: Old}, plots: {generator: Plots}}\n"
	spigot := "world-settings:\n  default: {view-distance: 7, simulation-distance: 8, item-despawn-rate: 6500}\n  world: {mob-spawn-range: 4}\n"
	global := "_version: 30\nmisc: {enable-end: true}\nworld-generators: {lobby: {generator: New}}\n"
	worlds := "_version: 31\nchunks: {auto-save-interval: default, view-distance: default}\n" +
		"entities: {spawning: {mob-spawn-range: 6, item-despawn-rate: 5000, spawn-limits: {monster: -1, creature: default, axolotls: 8}}}\n"
	folder := files{
		"server.properties": "white-list=false\nview-distance=12\nallow-nether=false\n",
		"bukkit.yml":        bukkit, "spigot.yml": spigot, globalPath: global, worldPath: worlds,
	}
	c, _ := folder.load(t)
	w := world(t, c, "world")
	for name, check := range map[string]bool{
		"a value of the new file wins":                 c.End && w.Spawning.Limits["axolotls"] == 8 && w.ItemDespawnTicks == 5000,
		"a missing value comes from the old file":      c.AutoSaveInterval == 7000 && w.SimulationDistance == 8,
		"a reference to bukkit.yml is followed":        w.AutoSaveInterval == 7000 && w.Spawning.Limits["monster"] == 71 && w.Spawning.Limits["creature"] == 12,
		"the server decides when the new file says so": w.ViewDistance == 12,
		"spigot.yml sets a single world":               w.Spawning.Range == 4 && world(t, c, "other").Spawning.Range == 6,
		"generators of both files are known":           c.Generators["lobby"].Generator == "New" && c.Generators["plots"].Generator == "Plots",
		"allow-nether counts until Paper has moved it": !c.Nether,
	} {
		if !check {
			t.Errorf("%s: got %+v and %+v", name, c.Global, w)
		}
	}

	folder[globalPath] = "_version: 32\n"
	c, log := folder.load(t)
	w = world(t, c, "world")
	if !c.End || !c.Nether || w.Spawning.Limits["monster"] != 70 || w.Spawning.Range != 6 || len(c.Generators) != 0 {
		t.Errorf("converted folder still uses the old files: %+v %+v", c.Global, w)
	}
	if len(log.info) != 1 || !strings.Contains(log.info[0], "bukkit.yml") {
		t.Errorf("got %q, want a line that the old files are not used", log.info)
	}
}

func TestWorldFiles(t *testing.T) {
	const place, former = "world/dimensions/minecraft/overworld/paper-world.yml", "world/paper-world.yml"
	folder := files{
		"server.properties": "white-list=false\n",
		worldPath:           "chunks: {view-distance: 6, simulation-distance: 5}\n",
		former:              "chunks: {view-distance: 3}\nenvironment: {fix-missing-tree-snow: maybe}\n",
	}
	c, log := folder.load(t)
	if w := world(t, c, "world", place, former); w.ViewDistance != 3 || w.SimulationDistance != 5 {
		t.Errorf("former place: got %+v", w)
	}
	if len(log.warn) != 1 || !strings.Contains(log.warn[0], former+": environment.fix-missing-tree-snow") {
		t.Errorf("got %q", log.warn)
	}
	folder[place] = "chunks: {view-distance: 4}\n"
	if w := world(t, c, "world", place, former); w.ViewDistance != 4 || w.SimulationDistance != 5 {
		t.Errorf("both places: got %+v", w)
	}
	folder[place] = "chunks: [\n"
	if _, err := c.World("world", place); err == nil || !strings.Contains(err.Error(), "paper-world.yml") {
		t.Errorf("got %v", err)
	}
}

func TestMissingFilesGiveDefaults(t *testing.T) {
	c, log := files{}.load(t)
	w := world(t, c, "world", "world/paper-world.yml")
	if c.Port != 25565 || !c.OnlineMode || c.MaxPlayers != 20 || c.ViewDistance != 10 || c.LevelName != "world" || c.Seed != nil || c.ResourcePack != nil ||
		c.CompressionLevel != -1 || !c.Save.Players || !c.Nether || c.UpdateFolder != "update" || c.WorldContainer != "." || c.MinimumAPI != "" ||
		w.ViewDistance != 10 || w.Spawning.Limits["monster"] != 70 || w.Spawning.MaxLight.Set || w.NetherCeilingDamage.Set {
		t.Errorf("got %+v and %+v", c, w)
	}
	if c.Address() != ":25565" || c.UserCacheFile != "usercache.json" {
		t.Errorf("got %s and %s", c.Address(), c.UserCacheFile)
	}
	if len(log.warn) != 1 || !strings.Contains(log.warn[0], "white-list=false") {
		t.Errorf("got %q, want only the hint about the whitelist", log.warn)
	}
}

func TestWhitelistDefaultFollowsTheVersion(t *testing.T) {
	folder := files{"server.properties": "motd=x\n"}
	for version, on := range map[string]bool{"1.21.11": false, "26.1.2": false, "26.2": false, "26.3": true, "26.4.1": true} {
		log := &messages{}
		c, err := load(Options{Version: version, Log: log}, folder.read)
		if err != nil {
			t.Fatal(err)
		}
		if c.Whitelist != on || (len(log.warn) == 1) != on {
			t.Errorf("%s: whitelist %v, warnings %q", version, c.Whitelist, log.warn)
		}
	}
}

func TestCommandLineWins(t *testing.T) {
	folder := files{
		"/srv/settings/server.txt":    "server-port=1\nlevel-name=a\nwhite-list=false\n",
		"/srv/other/paper-global.yml": "misc: {world-container: x}\n",
		"/srv/b.yml":                  "settings: {allow-end: false}\n",
		"/srv/s.yml":                  "settings: {sample-count: 3}\n",
		"/srv/c.yml":                  "aliases: {a: [b, c $1-]}\n",
	}
	c, err := load(Options{
		Dir: "/srv", Version: newest, Log: &messages{}, Universe: "worlds", Properties: map[string]string{"server-port": "2"},
		PropertiesFile: "settings/server.txt", BukkitFile: "b.yml", SpigotFile: "s.yml", CommandsFile: "c.yml", PaperDir: "other",
	}, folder.read)
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != 2 || c.LevelName != "a" || c.WorldContainer != "worlds" || c.End || c.StatusSample != 3 ||
		filepath.ToSlash(c.UserCacheFile) != "/srv/worlds/usercache.json" || !reflect.DeepEqual(c.Aliases, map[string][]string{"a": {"b", "c $1-"}}) {
		t.Errorf("got %+v", c)
	}
}

func TestVelocityNeedsItsSecret(t *testing.T) {
	folder := files{globalPath: "_version: 32\nproxies: {velocity: {enabled: true, secret: ''}}\n"}
	if _, err := load(Options{Version: newest, Log: &messages{}}, folder.read); err == nil || !strings.Contains(err.Error(), "proxies.velocity.secret") {
		t.Errorf("got %v", err)
	}
	t.Setenv(velocitySecret, "from the container")
	if c, _ := folder.load(t); c.Velocity.Secret != "from the container" {
		t.Errorf("got %+v", c.Velocity)
	}
}

func TestBrokenFilesStopTheStart(t *testing.T) {
	for _, name := range []string{globalPath, worldPath, "bukkit.yml", "spigot.yml", "commands.yml"} {
		for _, content := range []string{"a: b: c\n", "\tx: 1\n", "- a\n", "word\n"} {
			_, err := load(Options{Version: newest, Log: &messages{}}, files{name: content}.read)
			if err == nil || !strings.Contains(filepath.ToSlash(err.Error()), name) {
				t.Errorf("%s with %q: got %v", name, content, err)
			}
		}
		files{name: ""}.load(t)
		files{name: "# nothing\n"}.load(t)
	}
}

func TestFilesInOtherEncodings(t *testing.T) {
	const korean = "# \xbc\xad\xb9\xf6 \xbc\xb3\xc1\xa4\n"
	c, log := files{
		"server.properties": "white-list=false\n", "bukkit.yml": korean + "settings: {allow-end: false}\n",
		"spigot.yml": "\xff\xfes\x00:\x00 \x001\x00",
	}.load(t)
	if c.End || len(log.warn) != 1 || !strings.Contains(log.warn[0], "bukkit.yml is not saved as UTF-8") {
		t.Errorf("got %+v, %q", c.Global, log.warn)
	}
}

func TestUnusableValuesAreNamed(t *testing.T) {
	c, log := files{
		"server.properties": "white-list=no\nmax-players=many\nview-distance=99\nserver-port=25570 \ndifficulty=3\ngamemode=ADVENTURE\npvp=false\nspawn-monsters=true\n",
		globalPath:          "misc: {enable-end: maybe, compression-level: [1]}\nmessages: {kick: {whitelist: '<gradient:red:blue>No'}}\n",
		worldPath:           "hunger: {swim-multiplier: .nan}\nanticheat: {anti-xray: {hidden-blocks: stone}}\nfixes: {max-tnt-per-tick: 1.5}\n",
	}.load(t)
	w := world(t, c, "world")
	if c.Whitelist || c.MaxPlayers != 20 || c.ViewDistance != 32 || c.Port != 25570 || c.Difficulty != 3 || c.Gamemode != 2 || !c.End ||
		c.CompressionLevel != -1 || w.Hunger.Swim != 0.01 || len(w.AntiXray.Hidden) != 23 || w.MaxTNTPerTick != 100 {
		t.Errorf("got %+v and %+v", c, w)
	}
	for _, want := range []string{
		`white-list: "no" is neither true nor false and counts as false`, `max-players: "many" is not a number`, "view-distance: 99 is outside",
		"pvp=false has no effect", `misc.enable-end: "maybe"`, "misc.compression-level", "messages.kick.whitelist is shown without <gradient>",
		"hunger.swim-multiplier", "anticheat.anti-xray.hidden-blocks", `fixes.max-tnt-per-tick: "1.5" is not a whole number`,
	} {
		n := 0
		for _, line := range log.warn {
			if strings.Contains(line, want) {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%d warnings contain %q in %q", n, want, log.warn)
		}
	}
	if len(log.warn) != 10 {
		t.Errorf("got %d warnings: %q", len(log.warn), log.warn)
	}
}

func TestPropertiesValues(t *testing.T) {
	c, _ := files{"server.properties": `white-list=false
level-seed=Gopher
level-type=largeBiomes
generate-structures=false
generator-settings={"biome"\:"minecraft\:desert"}
motd=\u00A7aGr\u00FC\u00DFe\n\uD55C\uAE00 한글
server-ip=::1
resource-pack=https://example.org/a.zip
resource-pack-prompt={"text":"Take it","bold":true,"extra":["now"]}
player-idle-timeout=5
`}.load(t)
	if c.Structures || c.GeneratorSettings != `{"biome":"minecraft:desert"}` {
		t.Errorf("structures %v, settings %q", c.Structures, c.GeneratorSettings)
	}
	if *c.Seed != 2138620333 || c.LevelType != "minecraft:large_biomes" || c.MOTD.Value != "§aGrüße\n한글 한글" || c.Address() != "[::1]:25565" || c.IdleTimeout.Minutes() != 5 {
		t.Errorf("got %+v, seed %d", c.Properties, *c.Seed)
	}
	if id := fmt.Sprintf("%x", c.ResourcePack.ID); id != "8a24f92243d03a45b3fa2a8e4598fc0e" {
		t.Errorf("got pack id %s", id)
	}
	want := nbt.NewCompound().Put("text", "Take it").PutBool("bold", true).
		Put("extra", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("text", "now")))
	if c.ResourcePack.SHA1 != "" || !nbt.Equal(c.ResourcePack.Prompt.Value, want) {
		t.Errorf("got %+v", c.ResourcePack)
	}
}

func TestOutdatedMessagesNameTheVersion(t *testing.T) {
	c, _ := files{globalPath: "_version: 32\nmessages: {kick: {outdated-client: 'Use %s', outdated-server: '<lang:multiplayer.disconnect.outdated_server>'}}\n"}.load(t)
	if c.Kick.OutdatedClient.Value != "Use 26.4.1" || c.Kick.OutdatedServer != (text.Text{}) {
		t.Errorf("got %+v", c.Kick)
	}
	c, _ = files{"spigot.yml": "messages: {outdated-client: 'Outdated client! Please use {0}', outdated-server: 'Still {0}'}\n"}.load(t)
	if c.Kick.OutdatedClient != (text.Text{}) || c.Kick.OutdatedServer.Value != "Still 26.4.1" {
		t.Errorf("got %+v", c.Kick)
	}
}

func FuzzYAML(f *testing.F) {
	f.Add("a: &a [*a]\nb: *a\n", "aliases: {a: [b]}\n")
	f.Add("x: &x {<<: *x}\nmisc: *x\nadvancements: *x\n", "")
	f.Add("proxies: {velocity: {enabled: true}}\n", "aliases: &a {b: *a}\n")
	f.Fuzz(func(t *testing.T, paper, commands string) {
		folder := files{globalPath: paper, worldPath: paper, "bukkit.yml": paper, "spigot.yml": paper, "commands.yml": commands, "permissions.yml": paper}
		c, err := load(Options{Version: newest, Log: &messages{}}, folder.read)
		if err != nil {
			return
		}
		_, _ = c.World("world")
		_, _ = c.Permissions()
	})
}

func TestSpigotWorldsGiveWayToPaperWorlds(t *testing.T) {
	const place = "world/paper-world.yml"
	folder := files{
		"spigot.yml": "world-settings:\n  default: {mob-spawn-range: 5}\n  world: {mob-spawn-range: 4, arrow-despawn-rate: 777}\n",
		worldPath:    "entities: {spawning: {mob-spawn-range: 6}}\n",
		place:        "entities: {spawning: {mob-spawn-range: 2}}\n",
	}
	c, _ := folder.load(t)
	if w := world(t, c, "world", place); w.Spawning.Range != 2 || w.ArrowDespawnTicks != 777 {
		t.Errorf("got range %d and despawn rate %d", w.Spawning.Range, w.ArrowDespawnTicks)
	}
	if w := world(t, c, "world"); w.Spawning.Range != 4 {
		t.Errorf("without its own Paper file: got range %d", w.Spawning.Range)
	}
}

func TestEmptyMessagesStayEmpty(t *testing.T) {
	for _, folder := range []files{
		{globalPath: "_version: 32\nmessages: {no-permission: '', kick: {whitelist: ''}}\n"},
		{"spigot.yml": "messages: {whitelist: ''}\n", globalPath: "messages: {no-permission: ''}\n"},
	} {
		c, _ := folder.load(t)
		if c.NoPermission != "" || c.Kick.Whitelist.Value != "" {
			t.Errorf("got %+v and %+v", c.NoPermission, c.Kick.Whitelist)
		}
	}
}

func TestNegativeSpawnIntervalsMeanTheUsualOnes(t *testing.T) {
	c, _ := files{"server.properties": "white-list=false\n", "bukkit.yml": "ticks-per: {monster-spawns: -1, animal-spawns: -1, water-spawns: 0}\n"}.load(t)
	if got := world(t, c, "world").Spawning.Ticks; got["monster"] != 1 || got["creature"] != 400 || got["water_creature"] != 0 {
		t.Errorf("got %v", got)
	}
}

func TestSpacesBelongToNamesAndPasswords(t *testing.T) {
	c, _ := files{"server.properties": "white-list=false\nlevel-name=my world \nrcon.password=a b \nserver-ip=127.0.0.1 \nmax-players=5 \nonline-mode=false \n"}.load(t)
	if c.LevelName != "my world " || c.RCON.Password != "a b " || c.Host != "127.0.0.1" || c.MaxPlayers != 5 || c.OnlineMode {
		t.Errorf("got %+v", c.Properties)
	}
}

func TestLevelTypeMustBeAName(t *testing.T) {
	c, log := files{"server.properties": "white-list=false\nlevel-type=my flat\n"}.load(t)
	if c.LevelType != "minecraft:normal" || len(log.warn) != 1 || !strings.Contains(log.warn[0], "level-type") {
		t.Errorf("got %q, %q", c.LevelType, log.warn)
	}
}

func TestCommandSettings(t *testing.T) {
	c, log := files{"server.properties": "white-list=false\n", "commands.yml": "command-block-overrides: [say]\nignore-vanilla-permissions: true\naliases: {a: [b]}\n"}.load(t)
	if len(c.Aliases) != 1 || len(c.VanillaOrders) != 1 || c.VanillaOrders[0] != "say" || !c.FlatOperators || len(log.warn) != 0 {
		t.Errorf("got %v, %q", c.Aliases, log.warn)
	}
}

func TestCommandsOfTheGameBeforePlugins(t *testing.T) {
	c, _ := files{"server.properties": "white-list=false\n", "spigot.yml": "commands: {replace-commands: [give]}\n"}.load(t)
	if !slices.Equal(c.CoreOrders, []string{"give"}) {
		t.Errorf("got %q", c.CoreOrders)
	}
	if c, _ = (files{"server.properties": "white-list=false\n", "spigot.yml": "commands: {}\n"}).load(t); !slices.Contains(c.CoreOrders, "tellraw") {
		t.Errorf("got %q", c.CoreOrders)
	}
}

func TestPropertiesOutsideUTF8(t *testing.T) {
	c, log := files{"server.properties": "white-list=false\nmotd=caf\xe9\n"}.load(t)
	if c.MOTD.Value != "café" || len(log.warn) != 1 || !strings.Contains(log.warn[0], "UTF-8") {
		t.Errorf("got %v, %q", c.MOTD, log.warn)
	}
}

func TestWorldsShareOneWarning(t *testing.T) {
	c, log := files{"server.properties": "white-list=false\n", worldPath: "fixes: {max-tnt-per-tick: many}\n"}.load(t)
	for _, name := range []string{"world", "world_nether", "world_the_end"} {
		world(t, c, name)
	}
	if len(log.warn) != 1 {
		t.Errorf("got %q", log.warn)
	}
}

func TestEmptyOldTextsStayEmpty(t *testing.T) {
	c, _ := files{"bukkit.yml": "settings: {update-folder: '', shutdown-message: ''}\n", "spigot.yml": "messages: {restart: ''}\n"}.load(t)
	if c.UpdateFolder != "" || c.Kick.Restart.Value != "" || c.Kick.Shutdown.Value != "" {
		t.Errorf("got %q, %+v and %+v", c.UpdateFolder, c.Kick.Restart, c.Kick.Shutdown)
	}
}

// Before 26.4 a negative number stood for the value of bukkit.yml, since then it turns spawning off.
func TestNegativeSpawnLimits(t *testing.T) {
	for version, want := range map[string]int{"32": 71, "33": 0} {
		c, _ := files{
			"bukkit.yml": "spawn-limits: {monsters: 71}\nticks-per: {monster-spawns: 3}\n",
			worldPath:    "_version: " + version + "\nentities: {spawning: {spawn-limits: {monster: -1}, ticks-per-spawn: {monster: -1}}}\n",
		}.load(t)
		if got := world(t, c, "world").Spawning; got.Limits["monster"] != want || got.Ticks["monster"] != 3 {
			t.Errorf("version %s: got %v and %v", version, got.Limits, got.Ticks)
		}
	}
}

func TestSyntaxErrorsDoNotShowSecrets(t *testing.T) {
	folder := files{globalPath: "proxies: {velocity: {enabled: true, secret: *hidden}}\n"}
	_, err := load(Options{Version: newest, Log: &messages{}}, folder.read)
	if err == nil || strings.Contains(err.Error(), "hidden") || !strings.Contains(err.Error(), "quotes") {
		t.Errorf("got %v", err)
	}
}

func TestSearchesStaySmall(t *testing.T) {
	c, log := files{
		"server.properties": "white-list=false\n",
		worldPath:           "environment: {portal-create-radius: 2000000000}\nentities: {behavior: {merge-radius: {item: 1.0e+9, experience: 1.0e+9}}}\n",
	}.load(t)
	if w := world(t, c, "world"); w.PortalCreateRadius != 128 || w.ItemMergeRadius != 128 || w.OrbMergeRadius != 128 || len(log.warn) != 1 {
		t.Errorf("got %d, %v and %v, %q", w.PortalCreateRadius, w.ItemMergeRadius, w.OrbMergeRadius, log.warn)
	}
}

func TestReplyToUnknownCommands(t *testing.T) {
	for line, want := range map[string]*Reply{
		`Unknown command. Type "/help" for help.`: nil, `&cWhat?`: {Codes: "§cWhat?"}, "": {},
	} {
		c, log := files{"server.properties": "white-list=false\n", "spigot.yml": "messages:\n  unknown-command: '" + line + "'\n"}.load(t)
		if (c.Unknown == nil) != (want == nil) || want != nil && c.Unknown.Codes != want.Codes || len(log.warn) != 0 {
			t.Errorf("%q: got %+v, %q", line, c.Unknown, log.warn)
		}
	}
}

func TestChangesWithoutEffectAreNamedOnce(t *testing.T) {
	_, log := files{"server.properties": "white-list=false\nenable-jmx-monitoring=true\ntext-filtering-version=2\n"}.load(t)
	if want := "These changed settings have no effect in Gopher: enable-jmx-monitoring, text-filtering-version in server.properties"; len(log.warn) != 1 || log.warn[0] != want {
		t.Errorf("got %q", log.warn)
	}
}

func TestBelowZeroForEachWorld(t *testing.T) {
	const name = "below-zero-generation-in-existing-chunks"
	for _, c := range []struct {
		folder     files
		world, end bool
	}{
		{files{}, true, true}, {files{globalPath: "misc: {" + name + ": false}\n"}, false, false},
		{files{"spigot.yml": "world-settings: {default: {" + name + ": false}, world_the_end: {" + name + ": true}}\n"}, false, true},
	} {
		loaded, _ := c.folder.load(t)
		if got := [2]bool{world(t, loaded, "world").BelowZero, world(t, loaded, "world_the_end").BelowZero}; got != [2]bool{c.world, c.end} {
			t.Errorf("%v: got %v", c.folder, got)
		}
	}
}

func TestHelpNeedsPlugins(t *testing.T) {
	for content, want := range map[string]string{
		"# nothing but comments\n": "", "ignore-plugins: [All]\ngeneral-topics: {Rules: {}}\n": "ignore-plugins, general-topics in help.yml", "a: b: c\n": "help.yml: ",
	} {
		c, log := files{"server.properties": "white-list=false\n", "help.yml": content}.load(t)
		if len(log.warn) > 0 {
			t.Errorf("%q: got %q although there may be plugins", content, log.warn)
		}
		c.WithoutPlugins()
		if want == "" && len(log.warn) > 0 || want != "" && (len(log.warn) != 1 || !strings.Contains(log.warn[0], want)) {
			t.Errorf("%q: got %q", content, log.warn)
		}
	}
}

func TestAddressOfRCON(t *testing.T) {
	for properties, want := range map[string]string{
		"": "", "server-ip=10.0.0.1\n": "10.0.0.1", "server-ip=10.0.0.1\nrcon.ip=127.0.0.1 \n": "127.0.0.1", "rcon.ip=127.0.0.1\n": "127.0.0.1", "server-ip=::1\nrcon.ip=\n": "::1",
	} {
		if c, _ := (files{"server.properties": properties}).load(t); c.RCON.Host != want {
			t.Errorf("%q: RCON listens on %q, want %q", properties, c.RCON.Host, want)
		}
	}
}

func TestSocketFile(t *testing.T) {
	const properties = "server-ip=unix:/run/mc.sock\n"
	c, _ := files{"server.properties": properties, "spigot.yml": "settings:\n  bungeecord: true\n"}.load(t)
	if c.Address() != "unix:/run/mc.sock" || c.RCON.Host != "127.0.0.1" || c.Query.Host != "127.0.0.1" {
		t.Errorf("%q, %+v, %+v", c.Address(), c.RCON, c.Query)
	}
	if _, err := load(Options{Version: newest, Log: &messages{}}, files{"server.properties": properties}.read); err == nil {
		t.Error("everybody has the same address")
	}
}

func TestPacketRules(t *testing.T) {
	place := PacketRule{5, 4 * time.Second, true}
	for written, want := range map[string]map[string]PacketRule{
		"": {"minecraft:place_recipe": place}, "packet-limiter: {overrides: {}}\n": {},
		"packet-limiter: {overrides: {ServerboundPlaceRecipePacket: {action: DROP, interval: 4.0, max-packet-rate: 5.0}, minecraft:swing: {interval: 1, max-packet-rate: 2}, minecraft:chat: {action: DROP}}}\n": {
			"minecraft:place_recipe": place, "minecraft:swing": {2, time.Second, false}},
	} {
		c, log := files{"server.properties": "white-list=false\n", globalPath: "_version: 32\n" + written}.load(t)
		if !reflect.DeepEqual(c.PacketLimit.Own, want) || len(log.warn) > 0 {
			t.Errorf("%q: got %v, %q", written, c.PacketLimit.Own, log.warn)
		}
	}
}
