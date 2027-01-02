package main

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/config"
	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/app/game"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestEverySettingIsUsed: what the configuration offers to other packages must reach one of them.
func TestEverySettingIsUsed(t *testing.T) {
	var source strings.Builder
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		content, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		source.Write(content)
	}
	// Whole parts go on to other packages, or a method of the configuration uses the field.
	whole := []string{"AntiXray", "Hidden", "Tracking", "Wires", "TabLimit", "RecipeLimit", "Properties", "Global", "Port", "Host"}
	var visit func(path string, x reflect.Type)
	visit = func(path string, x reflect.Type) {
		for i := range x.NumField() {
			f := x.Field(i)
			if !f.IsExported() || slices.Contains(whole, f.Name) && !f.Anonymous {
				continue
			}
			if own := f.Type.Kind() == reflect.Struct && strings.HasSuffix(f.Type.PkgPath(), "adapter/config"); f.Anonymous || own && f.Type != reflect.TypeFor[config.Int]() {
				visit(path+f.Name+".", f.Type)
				continue
			}
			if !regexp.MustCompile(`\.` + f.Name + `\b`).MatchString(source.String()) {
				t.Errorf("%s%s is read from the files, but nothing uses it", path, f.Name)
			}
		}
	}
	visit("", reflect.TypeFor[config.Config]())
	visit("World.", reflect.TypeFor[config.World]())
}

// oldestAndNewest runs a test for the first and the last version.
func oldestAndNewest(t *testing.T, test func(*testing.T, *kit)) {
	all := provision.Versions()
	for _, version := range []string{all[0], all[len(all)-1]} {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			test(t, endToEnd(t, version))
		})
	}
}

// expelled wants that a bot loses its connection for a reason.
func (r *running) expelled(b bot, limit time.Duration, why string) {
	r.Helper()
	select {
	case <-b.Done():
	case <-time.After(limit):
		r.Fatalf("%s is still there", b.Name())
	}
	var kicked *client.Kicked
	if err := b.Err(); !errors.As(err, &kicked) || !strings.Contains(kicked.Reason, why) {
		r.Errorf("%s lost the connection with %v, want %s", b.Name(), err, why)
	}
}

// TestSettingsOfPlayers follows the settings that owners change most from their file into the game.
func TestSettingsOfPlayers(t *testing.T) { oldestAndNewest(t, testSettingsOfPlayers) }

func testSettingsOfPlayers(t *testing.T, k *kit) {
	dir := k.folder(t, "text-filtering-version=1\nspawn-protection=5\nplayer-idle-timeout=1\nhide-online-players=true\nmax-world-size=40\ngamemode=creative\nenable-query=true\n")
	script, mark := "again.sh", filepath.Join(dir, "again")
	content := "#!/bin/sh\necho again > again\n"
	if runtime.GOOS == "windows" {
		script, content = "again.bat", "@echo again> \""+mark+"\"\r\n@exit\r\n"
	}
	for name, text := range map[string]string{
		script: content,
		"spigot.yml": "settings:\n  restart-script: ./" + script + "\nmessages:\n  restart: Back in a minute\n  unknown-command: '&cWhat is that?'\ncommands:\n  spam-exclusions: [/me]\n  enable-spam-exclusions: true\n" +
			"world-settings:\n  default:\n    item-despawn-rate: 100\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	r := k.start(t, dir)
	if want := "These changed settings have no effect in Gopher: text-filtering-version in server.properties\n"; !strings.Contains(r.output(), want) {
		t.Errorf("the server does not name the settings without effect")
	}
	r.command("gamerule minecraft:spawn_mobs false")
	r.command("setworldspawn 0 -60 0")
	sleeper := r.join(client.Options{Name: "Sleeper"})
	idle := time.Now()

	alice, bob := r.join(client.Options{Name: "Alice"}), r.join(client.Options{Name: "Bob"})
	if s := r.status(); len(s.Players.Sample) != 0 || s.Players.Online != 3 {
		t.Errorf("the server list shows %+v", s.Players)
	}
	near, far := geom.BlockPos{X: 5, Y: -61, Z: 2}, geom.BlockPos{X: 6, Y: -61, Z: 2}
	for _, b := range []bot{alice, bob} {
		r.command("minecraft:tp " + b.Name() + " 7.5 -60 3.5")
		b.arrives(geom.Vec3{X: 7.5, Y: -60, Z: 3.5})
		b.must("take a stone", b.Give(0, "minecraft:stone", 10))
		b.must("hold it", b.Hold(0))
	}
	if err := alice.Dig(soon(t), near, geom.Up); err != nil {
		t.Errorf("without operators the spawn is closed: %v", err)
	}
	alice.runs("nonsense")
	alice.hears("What is that?")
	r.command("op Bob")
	r.says("Made Bob a server operator")
	r.command("setblock 5 -61 2 minecraft:dirt")
	alice.seesBlock(near, "minecraft:dirt")
	if err := alice.Dig(soon(t), near, geom.Up); err == nil {
		t.Error("Alice digs near the spawn")
	}
	if _, err := alice.Place(soon(t), near, geom.Up); err == nil {
		t.Error("Alice builds near the spawn")
	}
	if _, err := bob.Place(soon(t), near, geom.Up); err != nil {
		t.Errorf("an operator cannot build near the spawn: %v", err)
	}
	if _, err := alice.Place(soon(t), far, geom.Up); err != nil {
		t.Errorf("Alice cannot build outside of the protection: %v", err)
	}

	r.command("minecraft:tp Alice 38.5 -60 0.5")
	alice.arrives(geom.Vec3{X: 38.5, Y: -60, Z: 0.5})
	if err := alice.Dig(soon(t), geom.BlockPos{X: 39, Y: -61, Z: 0}, geom.Up); err != nil {
		t.Errorf("Alice cannot dig at the end of the world: %v", err)
	}
	if err := alice.Dig(soon(t), geom.BlockPos{X: 40, Y: -61, Z: 0}, geom.Up); err == nil {
		t.Error("Alice digs behind the end of the world")
	}

	r.command("summon minecraft:item 30 -60 5 {Item:{id:\"minecraft:stone\",count:1},PickupDelay:32767}")
	alice.until("the item", func() bool { return len(alice.near("minecraft:item")) > 0 })
	alice.until("that it vanishes after five seconds", func() bool { return len(alice.near("minecraft:item")) == 0 })

	r.command("gamemode survival Alice")
	alice.until("the end of creative mode", func() bool { return !alice.Creative() })
	hover := alice.Hover(soon(t), geom.Vec3{X: 32.5, Y: -55, Z: 0.5})
	r.expelled(alice, patience, "multiplayer.disconnect.flying")
	if hover != nil && alice.Err() == nil {
		t.Error(hover)
	}
	alice = r.join(client.Options{Name: "Alice"})
	for range 20 {
		_ = alice.Command("me waves")
	}
	alice.hears("waves")
	alice.must("stay", alice.Err())
	for range 14 {
		_ = alice.Chat("spam")
	}
	r.expelled(alice, patience, "disconnect.spam")

	r.expelled(sleeper, time.Until(idle.Add(time.Minute+patience)), "multiplayer.disconnect.idling")
	if stayed := time.Since(idle); stayed < 55*time.Second {
		t.Errorf("kicked after %v", stayed)
	}
	r.command("restart")
	r.expelled(bob, patience, "Back in a minute")
	r.wantEnd(0)
	for end := time.Now().Add(patience); ; time.Sleep(50 * time.Millisecond) {
		if _, err := os.Stat(mark); err == nil {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the script for a restart does not run")
		}
	}
}

// TestMessagesWithPlugins: plugins refuse and miss commands before the server does, and have to use the same words.
func TestMessagesWithPlugins(t *testing.T) {
	jar := testPlugin(t, "plain")
	oldestAndNewest(t, func(t *testing.T, k *kit) {
		dir := k.pluginFolder(t, "spawn-protection=5\n", jar)
		for name, text := range map[string]string{
			"bukkit.yml":              "settings:\n  deprecated-verbose: true\n",
			"spigot.yml":              "messages:\n  unknown-command: '&cWhat is that?'\n",
			"config/paper-global.yml": "messages:\n  no-permission: <red>Not for you\n",
			"help.yml":                "general-topics:\n  Rules:\n    shortText: What we want\n    fullText: Be nice to everybody\n",
			"commands.yml":            "aliases:\n  wave:\n  - me waves at $1\n",
			"permissions.yml":         "guests:\n  default: true\n  children: {gopher.secret: false}\n",
		} {
			path := filepath.Join(dir, name)
			if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o644)); err != nil {
				t.Fatal(err)
			}
		}
		r := k.start(t, dir)
		if !strings.Contains(r.output(), "CHECK warnings=ON") {
			t.Error("plugins do not hear that the owner wants warnings of what is deprecated")
		}
		r.command("setworldspawn 0 -60 0")
		alice, bob := r.join(client.Options{Name: "Alice"}), r.join(client.Options{Name: "Bob"})
		alice.runs("nonsense")
		alice.hears("What is that?")
		alice.runs("secret") // which she may not know of
		alice.hears("What is that?")
		alice.runs("help Rules")
		alice.hears("Be nice to everybody")
		alice.runs("wave Bob")
		alice.hears("waves at Bob")
		r.command("op Bob")
		r.says("Made Bob a server operator")
		for _, b := range []bot{alice, bob} {
			r.command("gamemode creative " + b.Name())
			r.command("minecraft:tp " + b.Name() + " 3.5 -60 3.5")
			b.arrives(geom.Vec3{X: 3.5, Y: -60, Z: 3.5})
			b.until("creative mode", b.Creative)
		}
		if err := alice.Dig(soon(t), geom.BlockPos{X: 2, Y: -61, Z: 2}, geom.Up); err == nil {
			t.Error("Alice digs near the spawn")
		}
		if err := bob.Dig(soon(t), geom.BlockPos{X: 2, Y: -61, Z: 2}, geom.Up); err != nil {
			t.Errorf("an operator cannot dig near the spawn: %v", err)
		}
		r.command("stop") // the log is not clean, a handler of this plugin fails on purpose
		r.wantEnd(0)
	})
}

func load(t *testing.T, files map[string]string) *config.Config {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(content), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	logger, _ := collect(t)
	c, err := config.Load(config.Options{Dir: dir, Version: "26.4.1", Log: logger})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestUsualSettingsAreThoseOfTheGame(t *testing.T) {
	c := load(t, nil)
	w, err := c.World("world")
	if err != nil {
		t.Fatal(err)
	}
	beings, usual := beingsOf(&w, c, nether), entities.Usual()
	if beings.MergeOrbs > 0 || len(beings.ItemLives) > 0 || beings.Ceiling != nil {
		t.Errorf("got %+v", beings)
	}
	for name, g := range beings.Groups {
		if g.Stay >= 0 || g.Gone >= 0 || name == "creature" && g.Every != 400 {
			t.Errorf("%s: got %+v", name, g)
		}
	}
	if d := beings.Dozes; d[entities.Monsters] != (entities.Doze{Beyond: 32, Every: 400, For: 100, Most: 8}) || d[entities.Raiders].Beyond != 64 || d[entities.Things].Beyond != 16 ||
		!beings.Tireless || !beings.Fearful || beings.Unseen {
		t.Errorf("got %+v", beings)
	}
	beings.Dozes, beings.Tireless, beings.Fearful = usual.Dozes, false, false
	beings.Breakers, beings.CreativeRest, beings.Phantoms.Fair = nil, false, false // Paper names the difficulties of the game, and spares players in creative mode and those who have slept
	beings.MergeOrbs, beings.Groups = 0, nil
	if !reflect.DeepEqual(beings, usual) {
		t.Errorf("beings: got %+v, want %+v", beings, usual)
	}
	standing, always := blocksOf(&w, c), blocks.Usual()
	if always.MostTNT, always.PatientBees = 100, true; !reflect.DeepEqual(standing, always) {
		t.Errorf("blocks: got %+v, want %+v", standing, always)
	}
	if rate, interval := packetLimit(c); rate != 500 || interval != 7*time.Second {
		t.Errorf("got %v packets in %v", rate, interval)
	}
}

func TestHiddenItems(t *testing.T) {
	if hiddenItems(load(t, nil)) != nil {
		t.Error("items are hidden although nobody wants it")
	}
	c := load(t, map[string]string{"config/paper-global.yml": "anticheat: {obfuscation: {items: {enable-item-obfuscation: true, all-models: {sanitize-count: false}, model-overrides: {minecraft:elytra: {}, a:b.c: {also-obfuscate: [glider]}}}}}\n"})
	want := &game.HiddenItems{All: item.Hidden{More: []string{}, Less: []string{"minecraft:lodestone_tracker"}}, Models: map[string]item.Hidden{
		"minecraft:elytra": {More: []string{}, Less: []string{"minecraft:damage"}, Count: true}, "a:b.c": {More: []string{"glider"}, Less: []string{}, Count: true}}}
	if got := hiddenItems(c); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestSettingsOfWorlds(t *testing.T) {
	c := load(t, map[string]string{
		"server.properties": "rate-limit=100\n",
		"config/paper-world-defaults.yml": "entities: {behavior: {allow-spider-world-border-climbing: false, door-breaking-difficulty: {zombie: [], husk: [easy, Hard]}, zombies-target-turtle-eggs: false, mobs-can-always-pick-up-loot: {skeletons: true}, " +
			"piglins-guard-chests: false, pillager-patrols: {disable: true}}, spawning: {portal-zombified-piglins: {nerf: true}}}\nmisc: {max-leash-distance: 30}\nchunks: {entity-per-chunk-save-limit: {arrow: 8, snowball: -1}}\nfixes: {tnt-entity-height-nerf: 90}\nlootables: {auto-replenish: true, refresh-min: 1h, refresh-max: 1d12h, restrict-player-reloot-time: 90}\n",
		"config/paper-global.yml": "block-updates: {disable-noteblock-updates: true}\nmisc: {use-dimension-type-for-custom-spawners: true}\n",
		"bukkit.yml":              "spawn-limits: {monsters: 20}\nticks-per: {monster-spawns: 5}\n",
		"spigot.yml": "settings: {attribute: {maxHealth: {max: 5000}}}\n" +
			"world-settings: {default: {entity-activation-range: {animals: 5, tick-inactive-villagers: false, villagers-work-immunity-for: 0, ignore-spectators: true, " +
			"wake-up-inactive: {animals-max-per-tick: 3}}, nerf-spawner-mobs: true, enable-zombie-pigmen-portal-spawns: false, zombie-aggressive-towards-villager: false, hanging-tick-frequency: 5, mob-spawn-range: 4, growth: {sapling-modifier: 50, glowberry-modifier: 300, wheat-modifier: 100}, trident-despawn-rate: 7, arrow-despawn-rate: 9}}\n",
	})
	w, err := c.World("world")
	if err != nil {
		t.Fatal(err)
	}
	w.NetherCeilingDamage, w.OwnDespawnTicks = config.Int{Value: 128, Set: true}, config.OwnTimes{Enabled: true, Ticks: map[string]int{"dirt": 5}}
	b := beingsOf(&w, c, nether)
	if g := b.Groups["monster"]; g.Limit != 20 || g.Every != 5 || b.SpawnReach != 4 || b.TridentLife != 7 || b.MobArrows != 9 || *b.Ceiling != 128 || b.ItemLives["minecraft:dirt"] != 5 {
		t.Errorf("got %+v", b)
	}
	if d := b.Dozes[entities.Animals]; d != (entities.Doze{Beyond: 5, Every: 1200, For: 100, Most: 3}) || b.Tireless || !b.Unseen {
		t.Errorf("got %+v", b)
	}
	if want := map[key.Key]int32{"minecraft:arrow": 8}; !b.DullCaged || !b.DullLeaked || !blocksOf(&w, c).TightPortals || !b.MildZombies || b.Lead != 30 || b.HangingCheck != 5 || !b.SlickBorder || !maps.Equal(b.Saved, want) {
		t.Errorf("got %+v", b)
	}
	if want := map[key.Key]uint8{"minecraft:zombie": 0, "minecraft:husk": 1<<1 | 1<<3, "minecraft:zombie_villager": 1 << 3, "minecraft:zombified_piglin": 1 << 3, "minecraft:vindicator": 1<<2 | 1<<3}; !maps.Equal(b.Breakers, want) ||
		!b.EggsLast || !b.BonesTake || b.ZombiesTake || !b.PiglinsShare || !b.NoPatrols || !b.CreativeRest {
		t.Errorf("got %+v", b)
	}
	if got := frozen(c); !slices.Equal(got, []string{"NoteBlock"}) || !w.TreasureMaps || *blocksOf(&w, c).TNTCeiling != 90 {
		t.Errorf("got %q, %+v", got, blocksOf(&w, c))
	}
	if want := (loot.Refills{On: true, Most: -1, Least: 3600_000, Latest: 36 * 3600_000, AgainAfter: 90_000}); b.Refills != want || blocksOf(&w, c).Refills != want {
		t.Errorf("got %+v", b.Refills)
	}
	if beingsOf(&w, c, overworld).Ceiling != nil {
		t.Error("the overworld has a ceiling")
	}
	if got, want := blocksOf(&w, c).Growth, map[key.Key]int{blocks.AnySapling: 50, blocks.CaveFruit: 300}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	for name := range w.Growth {
		if len(plants[name]) == 0 {
			t.Errorf("no block grows by %s", name)
		}
	}
	if rate, interval := packetLimit(c); rate != 100 || interval != time.Second {
		t.Errorf("got %v packets in %v", rate, interval)
	}
	d := &registry.Data{Attributes: []registry.Attribute{{Max: 1024}}, Reg: map[key.Key]*registry.Registry{
		"minecraft:attribute": {Keys: []key.Key{"minecraft:max_health"}, ByKey: map[key.Key]registry.ID{"minecraft:max_health": 0}},
	}}
	if unknown := raiseLimits(d, c.Highest); len(unknown) != 0 || d.Attributes[0].Max != 5000 {
		t.Errorf("got %+v, unknown %v", d.Attributes, unknown)
	}
}

// TestReachOfSpawns: a short simulation distance leaves no chunk out that runs, whatever its distance, and no setting covers the whole world.
func TestReachOfSpawns(t *testing.T) {
	c := load(t, map[string]string{})
	w, err := c.World("world")
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		runs, reach int
		want        int32
	}{{4, 8, 8}, {4, 3, 3}, {10, 8, 8}, {10, 1 << 30, 10}, {2, 1 << 30, 8}} {
		w.SimulationDistance, w.Spawning.Range = x.runs, x.reach
		if got := beingsOf(&w, c, overworld).SpawnReach; got != x.want {
			t.Errorf("%d chunks run, mob-spawn-range %d: beings appear within %d chunks, want %d", x.runs, x.reach, got, x.want)
		}
	}
}

func TestTimesOfVisitors(t *testing.T) {
	c := load(t, map[string]string{"config/paper-world-defaults.yml": "entities:\n  behavior:\n    phantoms-spawn-attempt-min-seconds: 1\n    phantoms-spawn-attempt-max-seconds: 2\n    player-insomnia-start-ticks: 3\n" +
		"    pillager-patrols: {spawn-chance: 0.4, spawn-delay: {per-player: true, ticks: 5}, start: {day: 6, per-player: true}}\n" +
		"  spawning:\n    wandering-trader: {spawn-chance-failure-increment: 7, spawn-chance-max: 8, spawn-chance-min: 1, spawn-day-length: 9, spawn-minute-length: 10}\n"})
	w, err := c.World("world")
	if err != nil {
		t.Fatal(err)
	}
	b := beingsOf(&w, c, overworld)
	if want := (entities.PhantomTimes{Least: 1, Most: 2, Awake: 3, Fair: true}); b.Phantoms != want {
		t.Errorf("got %+v", b.Phantoms)
	}
	if want := (entities.PatrolTimes{Every: 5, Odds: 0.4, Day: 6, Apart: true, Lived: true}); b.Patrols != want {
		t.Errorf("got %+v", b.Patrols)
	}
	if want := (entities.TraderTimes{Minute: 10, Every: 9, First: 1, More: 7, Most: 8}); b.Traders != want {
		t.Errorf("got %+v", b.Traders)
	}
}
