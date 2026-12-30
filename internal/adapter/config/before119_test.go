package config

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

const paper118 = `config-version: 28
settings:
  velocity-support: {enabled: true, online-mode: true, secret: hidden}
  max-joins-per-tick: 7
  enable-player-collisions: false
  packet-limiter: {kick-message: '&cSent too many packets', limits: {all: {interval: 3.0, max-packet-rate: 900.0}}}
messages:
  no-permission: '&cNo &lway <you>'
  kick: {authentication-servers-down: '', flying-player: Flying is not enabled on this server, connection-throttle: '&eslow'}
world-settings:
  default:
    anti-xray: {enabled: true, engine-mode: 2, max-block-height: 80, hidden-blocks: [gold_ore, chest]}
    max-entity-collisions: 3
    disable-thunder: true
    falling-block-height-nerf: 0
    non-player-arrow-despawn-rate: -1
    spawn-limits: {monster: 33, creature: -1}
    slime-spawn-height: {swamp-biome: {maximum: 71.0, minimum: 51.0}}
    lootables: {auto-replenish: true, refresh-min: 5h}
    fishing-time-range: {MinimumTicks: 11, MaximumTicks: 22}
  world_nether:
    anti-xray: {enabled: false}
    max-entity-collisions: 5
`

func TestSettingsFromBefore119(t *testing.T) {
	usual, _ := files{}.load(t)
	c, log := files{"paper.yml": paper118, "bukkit.yml": "spawn-limits:\n  monsters: 44\n  animals: 9\n"}.load(t)
	if !c.Velocity.Enabled || c.Velocity.Secret != "hidden" || c.JoinsPerTick != 7 || c.PlayerCollisions ||
		c.PacketLimit.Rate != 900 || c.PacketLimit.Interval != 3*time.Second || c.NoPermission != `<red>No <bold>way \<you>` {
		t.Errorf("the server has %+v", c.Global)
	}
	if !reflect.DeepEqual(c.PacketLimit.Message, usual.PacketLimit.Message) || !reflect.DeepEqual(c.Kick.AuthenticationDown, usual.Kick.AuthenticationDown) || !reflect.DeepEqual(c.Kick.FlyingPlayer, usual.Kick.FlyingPlayer) ||
		reflect.DeepEqual(c.Kick.ConnectionThrottle, usual.Kick.ConnectionThrottle) {
		t.Errorf("the messages are %+v", c.Kick)
	}
	w, hell, plain := world(t, c, "world"), world(t, c, "world_nether"), world(t, usual, "world")
	if !w.AntiXray.Enabled || w.AntiXray.MaxHeight != 80 || w.MaxEntityCollisions != 3 || w.Thunder || !w.Refills.Enabled || w.Refills.Least != 5*time.Hour {
		t.Errorf("the world has %+v", w)
	}
	if hell.AntiXray.Enabled || hell.MaxEntityCollisions != 5 || hell.Thunder {
		t.Errorf("the nether has %+v", hell)
	}
	if w.FallingHeight != plain.FallingHeight || w.Arrows != plain.Arrows || w.Spawning.Limits["creature"] != 9 || w.Spawning.Limits["monster"] != 33 {
		t.Error("what stood for the usual value has replaced it")
	}
	if !slices.ContainsFunc(log.warn, func(line string) bool { return strings.Contains(line, "paper.yml is from Minecraft 1.18") }) {
		t.Errorf("nobody tells where the settings belong: %q", log.warn)
	}
	for _, path := range []string{globalPath, worldPath} { // Paper has taken them over
		c, _ := files{"paper.yml": paper118, path: "_version: 29\n"}.load(t)
		if c.Velocity.Enabled || world(t, c, "world").AntiXray.Enabled {
			t.Errorf("paper.yml counts besides %s", path)
		}
	}
}

func TestSettingsOfForks(t *testing.T) {
	_, log := files{"purpur.yml": "config-version: 40\n", "config/leaf-global.yml": "", "leaves.yml": "x: [broken"}.load(t)
	for _, name := range []string{"purpur.yml has settings that only Purpur knows", "config/leaf-global.yml", "leaves.yml"} {
		if !slices.ContainsFunc(log.warn, func(line string) bool { return strings.Contains(line, name) }) {
			t.Errorf("nobody says that %s in %q", name, log.warn)
		}
	}
	if _, log := (files{"server.properties": "white-list=false\n"}).load(t); len(log.warn) != 0 {
		t.Errorf("without any such file: %q", log.warn)
	}
}

// TestEveryNameFromBefore119 gives all settings of paper.yml that have a new name another value.
func TestEveryNameFromBefore119(t *testing.T) {
	usual, _ := files{}.load(t)
	list, err := os.ReadFile("testdata/keys.txt")
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]string{"duplicate-uuid-resolver": "delete", "treasure-maps-find-already-discovered.loot-tables": "true"}
	for line := range strings.Lines(string(list)) {
		if words := strings.SplitN(strings.TrimSpace(line), " ", 4); words[0] == "honoured" {
			if old := map[string]map[string]string{"global": oldGlobal, "world": oldWorlds}[words[1]][words[2]]; old != "" && values[old] == "" {
				values[old] = words[3]
			}
		}
	}
	for prefix, names := range map[string]map[string]string{"": oldGlobal, "world-settings.default.": oldWorlds} {
		for now, old := range names {
			value := values[old]
			if value == "" {
				t.Errorf("no value for %s", now)
				continue
			}
			if strings.HasPrefix(old, "settings.velocity-support.") {
				continue
			}
			c, log := files{"paper.yml": nested(prefix+old, value)}.load(t)
			if got, want := seen(t, c), seen(t, usual); reflect.DeepEqual(got, want) {
				t.Errorf("%s: %s changes nothing", old, value)
			}
			if len(log.warn) > 2 { // about the file and the whitelist
				t.Errorf("%s: %s warns: %q", old, value, log.warn)
			}
		}
	}
}
