package game

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

func TestRulesOfEveryVersion(t *testing.T) {
	inHaste(t, 4, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		who := a.person()
		at := block.At(a.at())
		place := func(dx, dy, dz int32) string { return fmt.Sprintf("%d %d %d", at.X+dx, at.Y+dy, at.Z+dz) }
		rule := func(name string, on any) {
			t.Helper()
			r.must(fmt.Sprintf("gamerule minecraft:%s %v", name, on))
		}
		level := func() (name key.Key) {
			r.do(func() { name = r.entities.Level(who.body.Entity).Dim.Key })
			return name
		}

		// Arrows and pots.
		pot := geom.BlockPos{X: at.X + 4, Y: at.Y, Z: at.Z}
		shoot := func() bool {
			r.must("setblock " + place(4, 0, 0) + " minecraft:decorated_pot")
			r.must(fmt.Sprintf("summon minecraft:arrow %v %v %v {Motion:[0.0,-1.0,0.0]}", float64(pot.X)+0.5, pot.Y+3, float64(pot.Z)+0.5))
			a.wait(20)
			r.must("kill @e[type=arrow]")
			return r.data.BlockOf(r.block(pot)).Key == "minecraft:decorated_pot"
		}
		if shoot() {
			t.Error("an arrow does not break a pot")
		}
		rule("projectiles_can_break_blocks", false)
		if !shoot() {
			t.Error("an arrow breaks a pot although the rule forbids it")
		}

		// Moves that are too quick.
		leap := func() bool {
			from := a.at()
			a.push(in.Move{Pos: geom.Vec3{X: from.X, Y: from.Y + 12, Z: from.Z}, HasPos: true}, in.TickEnd{})
			a.settle()
			now := a.at()
			r.must("tp Alice " + place(0, 0, 0))
			a.settle()
			a.confirm()
			return now.Y > from.Y+10
		}
		if leap() {
			t.Error("a leap of 12 blocks is allowed")
		}
		rule("player_movement_check", false)
		if !leap() {
			t.Error("the check of movements cannot be switched off")
		}

		// The end of the world is heard everywhere.
		r.do(func() {
			r.loud(r.main().level, "SOUND_END_PORTAL_SPAWN", geom.BlockPos{X: at.X + 1000, Y: at.Y, Z: at.Z})
		})
		if a.settle(); !has(a, func(m *out.WorldEvent) bool { return m.Global && m.Pos.X == at.X+loudReach }) {
			t.Error("nobody hears the end portal from far away")
		}

		// The nether.
		rule("allow_entering_nether_using_portals", false)
		rule("players_nether_portal_default_delay", 5)
		r.must("fill " + place(2, 0, 2) + " " + place(5, 4, 2) + " minecraft:obsidian")
		r.must("fill " + place(3, 1, 2) + " " + place(4, 3, 2) + " minecraft:nether_portal")
		into := func() { r.must(fmt.Sprintf("tp Alice %d.0 %d %d.5", at.X+4, at.Y+1, at.Z+2)); a.settle(); a.confirm() }
		into()
		if a.wait(40); level() != overworld {
			t.Error("a player goes into the nether although the rule forbids it")
		}
		rule("allow_entering_nether_using_portals", true)
		r.must("tp Alice " + place(0, 0, 0))
		a.settle()
		a.confirm()
		a.wait(30)
		into()
		r.until("the nether", func() bool { return level() == theNether })
		a.confirm()
		r.must("execute in minecraft:overworld run tp Alice " + place(0, 0, 0))
		a.settle()
		a.confirm()

		// Spectators.
		rule("spectators_generate_chunks", false)
		r.must("gamemode spectator Alice")
		far := func() (there bool) {
			r.do(func() { there = r.main().level.Blocks.Column(geom.ChunkPos{X: at.X>>4 + 5, Z: at.Z >> 4}) != nil })
			return there
		}
		if far() {
			t.Fatal("the land is there already")
		}
		a.push(in.Move{Pos: geom.Vec3{X: float64(at.X) + 40, Y: float64(at.Y) + 5, Z: float64(at.Z)}, HasPos: true}, in.TickEnd{})
		a.wait(60)
		if a.at().X < float64(at.X)+39 {
			t.Fatalf("the spectator is at %v", a.at())
		}
		if far() {
			t.Error("a spectator makes new land although the rule forbids it")
		}
		rule("spectators_generate_chunks", true)
		r.until("new land", far)
	})
}

func TestScreenOfTheRulesInEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		shown := func() (values map[key.Key]string) {
			for _, m := range a.read() {
				if m, ok := m.(*out.Rules); ok {
					values = map[key.Key]string{}
					for _, one := range m.Values {
						values[one.Name] = one.Value
					}
				}
			}
			return values
		}
		change := in.SetRules{Rules: []in.Rule{{Name: "minecraft:keep_inventory", Value: "true"}, {Name: "minecraft:random_tick_speed", Value: "7"},
			{Name: "minecraft:pvp", Value: "7"}, {Name: "minecraft:nonsense", Value: "true"}, {Name: "minecraft:respawn_radius", Value: "2 run op Alice"}}}
		a.push(in.WantRules{}, change)
		if a.settle(); shown() != nil || !strings.Contains(r.run("gamerule keep_inventory"), "false") {
			t.Error("everybody may read and change the rules")
		}
		r.must("op Alice")
		a.push(in.WantRules{})
		if a.settle(); shown()["minecraft:keep_inventory"] != "false" || shown()["minecraft:random_tick_speed"] == "" {
			t.Errorf("the rules are %v", shown())
		}
		a.push(change)
		if a.settle(); shown()["minecraft:keep_inventory"] != "true" || shown()["minecraft:random_tick_speed"] != "7" || shown()["minecraft:pvp"] != "true" {
			t.Errorf("then the rules are %v", shown())
		}
	})
}
