package game

import (
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
)

func TestMobsOnTheLocatorBar(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		r.must(`summon minecraft:pig 8.5 4.0 2.5 {NoAI:1b,attributes:[{id:"minecraft:waypoint_transmit_range",base:1000.0}]}`)
		r.must(`summon minecraft:cow 6.5 4.0 2.5 {NoAI:1b}`)
		pig, cow := r.of("minecraft:pig")[0], r.of("minecraft:cow")[0]
		shows := func(e *entity.Entity, op uint8, color int32) func() bool {
			return func() bool {
				return has(a, func(m *out.Waypoint) bool { return m.ID == e.UUID && m.Op == op && (op == 1 || m.Color == color) })
			}
		}
		r.until("the pig on the bar", shows(pig, 0, -1))
		if shows(cow, 0, -1)() {
			t.Error("a cow without a range is on the bar")
		}
		r.must("waypoint modify @e[type=pig,limit=1] color hex 00FF10")
		r.until("the color of the pig", shows(pig, 0, 0x00FF10))
		lists := func(when, want string) {
			t.Helper()
			if said := r.run("waypoint list"); !strings.HasSuffix(strings.TrimSpace(said), want) {
				t.Errorf("%s: %q, want %q", when, said, want)
			}
		}
		lists("with a pig", ": Alice, Pig")
		r.must("waypoint modify @e[type=cow,limit=1] color red")
		lists("with a painted cow", ": Alice, Pig, Cow")
		r.must("attribute Alice minecraft:waypoint_receive_range base set 0")
		lists("who sees nobody", ": Pig, Cow")
		r.must("attribute Alice minecraft:waypoint_receive_range base reset")
		r.must("gamerule locator_bar false")
		r.until("an empty bar", shows(pig, 1, 0))
		lists("without locator bars", ": Alice, Pig, Cow")
		r.must(`data merge entity @e[type=pig,limit=1] {attributes:[{id:"minecraft:waypoint_transmit_range",base:0.0}]}`)
		lists("a pig that lost its range", ": Alice, Cow")
	})
}

func TestSpectatorsLookIntoVehicles(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		r.must("gamemode spectator Alice")
		r.must(`execute at Alice run summon minecraft:chest_minecart ~1 ~ ~2 {LootTable:"minecraft:chests/simple_dungeon"}`)
		r.must("execute at Alice run summon minecraft:hopper_minecart ~-1 ~ ~2")
		a.settle()
		a.push(in.Interact{Entity: int32(r.of("minecraft:chest_minecart")[0].ID)})
		a.settle()
		if opens := has(a, func(*out.OpenScreen) bool { return true }); opens || !a.hears("container.spectatorCantOpen") {
			t.Errorf("a minecart with new loot: window %v", opens)
		}
		a.push(in.Interact{Entity: int32(r.of("minecraft:hopper_minecart")[0].ID)})
		a.settle()
		if title := plain(last[*out.OpenScreen](a).Title); !strings.Contains(title, "hopper") {
			t.Errorf("the window is %s", title)
		}
	})
}
