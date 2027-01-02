package entities

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// woolenGround hears what no wool muffles.
type woolenGround struct {
	listeningGround
	data *registry.Data
}

func (g *woolenGround) Noise(l *tick.Level, what noise.Event, at geom.Vec3, by *entity.Entity, on registry.State) {
	if !g.data.Tagged("minecraft:block", "minecraft:dampens_vibrations", g.data.States[on].Block) {
		g.listeningGround.Noise(l, what, at, by, on)
	}
}

func inTheWool(t *testing.T, test func(t *testing.T, b *lab, ground *woolenGround)) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		ground := &woolenGround{data: b.data}
		b.SetFeeling(ground)
		test(t, b, ground)
	})
}

func TestCarpetsMuffleSteps(t *testing.T) {
	inTheWool(t, func(t *testing.T, b *lab, ground *woolenGround) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, c := range []struct {
			block string
			high  float64
			heard bool
		}{{"air", 0, true}, {"white_carpet", 0.0625, false}, {"moss_carpet", 0.0625, true}, {"snow[layers=1]", 0, true}, {"white_wool", 1, false}, {"stone", 1, true}} {
			b.blocks.Fill(-2, 64, -2, 14, 64, 2, c.block)
			walk := func(up float64, ground bool) {
				edit(p.Entity, func(b *entity.Body) { b.Pos.Y, b.OnGround = 64+c.high+up, ground })
				b.pass(1)
			}
			edit(p.Entity, func(b *entity.Body) { b.Pos.X = 0.5 })
			walk(0, true)
			walk(0, true)
			ground.heard = nil
			for range 20 {
				edit(p.Entity, func(b *entity.Body) { b.Pos.X += 0.25 })
				walk(0, true)
			}
			equal(t, "steps on "+c.block, slices.Contains(ground.heard, noise.Step), c.heard)
			ground.heard = nil
			walk(1, false)
			walk(0.2, false)
			walk(0, true)
			equal(t, "a landing on "+c.block, slices.Contains(ground.heard, noise.HitGround), c.heard)
		}
	})
}

func TestNobodyStepsWhereItIsSent(t *testing.T) {
	inTheWool(t, func(t *testing.T, b *lab, ground *woolenGround) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		cow, m := b.put("cow", 0.5, 64, 2.5)
		m.Dull = true
		b.blocks.Fill(0, 64, 4, 14, 64, 4, "rail[shape=east_west]")
		cart := b.launch("minecart", 0.5, 64.0625, 4.5)
		for _, e := range []*entity.Entity{p.Entity, cow, cart} {
			b.pass(2)
			ground.heard = nil
			for i := range 6 {
				at := e.Body.Pos
				at.X = 6.5 - 6*float64(i%2)
				b.Move(e, Place{Level: b.level, Pos: at, Rot: e.Body.Rot})
				b.pass(2)
			}
			equal(t, fmt.Sprintf("steps of a %s", b.Types.Info(e.Type).Key), slices.Contains(ground.heard, noise.Step), false)
		}
	})
}

func TestVesselsAreHeard(t *testing.T) {
	inTheWool(t, func(t *testing.T, b *lab, ground *woolenGround) {
		b.blocks.Fill(0, 64, 0, 14, 64, 0, "rail[shape=east_west]")
		b.blocks.Fill(0, 63, 2, 14, 63, 2, "white_wool")
		b.blocks.Fill(0, 64, 2, 14, 64, 2, "rail[shape=east_west]")
		b.blocks.Fill(0, 61, 4, 14, 61, 8, "stone")
		b.blocks.Fill(0, 62, 4, 14, 63, 8, "water")
		for _, c := range []struct {
			what, kind string
			y, z, pace float64
			rider      bool
			want       []noise.Event
		}{
			{"a minecart", "minecart", 64.0625, 0.5, 0.3, false, []noise.Event{noise.Step}}, {"a minecart with a rider", "minecart", 64.0625, 0.5, 0.3, true, []noise.Event{noise.Step}},
			{"one that stands", "minecart", 64.0625, 0.5, 0, false, nil}, {"one above wool", "minecart", 64.0625, 2.5, 0.3, false, nil}, {"one in the air", "minecart", 80, -5.5, 0.3, false, nil},
			{"a boat", "oak_boat", 63.6, 6.5, 0.3, false, []noise.Event{noise.Swim}}, {"a boat that lies still", "oak_boat", 63.6, 6.5, 0, false, nil}, {"a boat on land", "oak_boat", 64, -3.5, 0.3, false, nil},
		} {
			e := b.launch(c.kind, 2.5, c.y, c.z)
			if c.rider {
				p, _ := b.join("Anna", 2.5, 64, c.z)
				equal(t, c.what+", rides", b.Mount(p.Entity, e), true)
			}
			b.pass(5)
			ground.heard = nil
			for range 10 {
				b.SetVelocity(e, geom.Vec3{X: c.pace})
				b.pass(1)
			}
			heard := slices.DeleteFunc(slices.Clone(ground.heard), func(x noise.Event) bool { return x != noise.Step && x != noise.Swim })
			equal(t, c.what, slices.Equal(slices.Compact(heard), c.want), true)
			b.exit(e, entity.Discarded)
			for _, p := range b.byClass("Player") {
				b.exit(p, entity.Quit)
			}
		}
	})
}

func TestRowedBoatsAreHeard(t *testing.T) {
	inTheWool(t, func(t *testing.T, b *lab, ground *woolenGround) {
		b.blocks.Fill(4, 61, -2, 20, 61, 2, "stone")
		b.blocks.Fill(4, 62, -2, 20, 63, 2, "water")
		p, _ := b.join("Anna", -2.5, 64, 0.5)
		e := b.launch("oak_boat", -2.5, 64, 0.5)
		equal(t, "gets in", b.Mount(p.Entity, e), true)
		b.pass(5)
		for _, c := range []struct {
			what string
			y    float64
			want []noise.Event
		}{{"on land", 64, nil}, {"into the water", 63.6, []noise.Event{noise.Splash, noise.Swim}}, {"above the water", 64.6, nil}} {
			ground.heard = nil
			for range 40 {
				equal(t, "rows "+c.what, b.Drive(p, geom.Vec3{X: e.Body.Pos.X + 0.2, Y: c.y, Z: 0.5}, geom.Rot{}, true), true)
				b.pass(1)
			}
			equal(t, "noises "+c.what, fmt.Sprint(slices.Compact(ground.heard)), fmt.Sprint(c.want))
		}
	})
}

func TestLandingsOnSlimeBounce(t *testing.T) {
	inTheWool(t, func(t *testing.T, b *lab, ground *woolenGround) {
		bounces := noise.HitGround
		if b.data.Version.Data > version263 {
			bounces = noise.Bounce
		}
		p, _ := b.join("Anna", 0.5, 66, 0.5)
		for _, c := range []struct {
			block string
			want  noise.Event
		}{{"stone", noise.HitGround}, {"honey_block", noise.HitGround}, {"slime_block", bounces}, {"red_bed", bounces}, {"shelf_mushroom", bounces}} {
			if b.data.ID(blocks, key.MC(c.block)) == registry.None {
				continue
			}
			b.blocks.Fill(-2, 63, -2, 2, 63, 2, c.block)
			e, _ := b.put("cow", 0.5, 67, 0.5)
			ground.heard = nil
			b.until("it lands on "+c.block, 60, func() bool { return len(ground.heard) > 0 })
			equal(t, "lands on "+c.block, ground.heard[0], c.want)
			b.exit(e, entity.Discarded)
			for _, sneaks := range []bool{false, true} {
				b.SetSneaking(p, sneaks)
				for _, up := range []float64{2, 2, 1, 0} {
					ground.heard = nil
					edit(p.Entity, func(b *entity.Body) { b.Pos, b.OnGround = geom.Vec3{X: 0.5, Y: 64 + up, Z: 0.5}, up == 0 })
					b.pass(1)
				}
				want := c.want
				if sneaks {
					want = noise.HitGround
				}
				equal(t, fmt.Sprintf("a player lands on %s, sneaks: %t", c.block, sneaks), slices.Equal(ground.heard, []noise.Event{want}), true)
			}
		}
	})
}

// The numbers of bounces were counted on the official server, 3.3125 blocks above the mushroom. Items bounce in silence.
func TestBouncesOnShelfMushroomsAreHeard(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		if b.data.ID(blocks, "minecraft:shelf_mushroom") == registry.None {
			t.Skip("no shelf mushrooms")
		}
		at, high := geom.BlockPos{Y: 63}, 63.6875+3.3125
		heard := func() int {
			list := b.soundsOf("block.shelf_mushroom.bounce")
			for _, m := range list {
				equal(t, "the sound", [...]any{m.At, m.Source, m.Volume, m.Pitch}, [...]any{block.Middle(at), sourceBlocks, float32(1), float32(1)})
			}
			b.audience.near = nil
			return len(list)
		}
		falls := func(ground, kind string, want int) {
			t.Helper()
			b.blocks.Fill(-2, 63, -2, 2, 63, 2, ground)
			var e *entity.Entity
			switch kind {
			case "item":
				e = b.drop("stone", 1, 0.5, high, 0.5)
			case "armor_stand":
				e, _ = b.stand(t, geom.Vec3{X: 0.5, Y: high, Z: 0.5})
			case "minecart", "oak_boat":
				e = b.launch(kind, 0.5, high, 0.5)
			default:
				e, _ = b.put(kind, 0.5, high, 0.5)
			}
			b.audience.near = nil
			b.pass(110)
			equal(t, "bounces of "+kind+" heard on "+ground, heard(), want)
			b.exit(e, entity.Discarded)
		}
		for kind, want := range map[string]int{"cow": 6, "armor_stand": 6, "minecart": 2, "oak_boat": 5, "item": 0} {
			falls("shelf_mushroom", kind, want)
		}
		falls("slime_block", "cow", 0)
		b.blocks.Fill(-2, 63, -2, 2, 63, 2, "shelf_mushroom")
		p, _ := b.join("Anna", 0.5, 66, 0.5)
		for _, c := range []struct {
			way    []float64 // the heights above the mushroom that its client tells
			sneaks bool
			want   int
		}{
			{[]float64{1, 0.9216, 0.7664, 0, 0}, false, 1},
			{[]float64{1, 0.9216, 0.7664, 0, 0}, true, 0},
			{[]float64{0.0784, 0}, false, 0},
			{[]float64{0.15, 0.0716, 0}, false, 0},
			{[]float64{0.165, 0.0866, 0}, false, 1},
		} {
			b.SetSneaking(p, c.sneaks)
			for _, up := range c.way {
				b.Walk(p, geom.Vec3{X: 0.5, Y: 63.6875 + up, Z: 0.5}, up == 0)
				b.pass(1)
			}
			equal(t, fmt.Sprintf("bounces of a player heard, by %v, sneaks: %t", c.way, c.sneaks), heard(), c.want)
		}
		p.Abilities.Flying = true
		b.Walk(p, geom.Vec3{X: 0.5, Y: 64.6875, Z: 0.5}, false)
		b.Walk(p, geom.Vec3{X: 0.5, Y: 63.6875, Z: 0.5}, true)
		equal(t, "bounces of a player that flies heard", heard(), 0)

		p.Abilities.Flying = false
		b.hold(p, "fishing_rod", 1)
		b.Look(p.Entity, geom.Rot{Pitch: 90})
		b.UseItem(p, false)
		b.pass(40)
		equal(t, "bounces of a bobber heard", heard(), 1)
	})
}

func TestWhoIsToBlameForAMount(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		for _, c := range []struct {
			kind, saddle, hand string
			blames             bool
		}{{"minecart", "", "", false}, {"oak_boat", "", "", true}, {"pig", "", "", false}, {"pig", "saddle", "", false}, {"pig", "saddle", "carrot_on_a_stick", true}} {
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			var e *entity.Entity
			if c.kind == "pig" {
				e, _ = b.put(c.kind, 0.5, 64, 0.5)
			} else {
				e = b.launch(c.kind, 0.5, 64, 0.5)
			}
			if c.saddle != "" {
				e.Logic.(*Mob).Gear[Saddle] = b.stack(c.saddle, 1)
			}
			if c.hand != "" {
				b.hold(p, c.hand, 1)
			}
			equal(t, "mounts", b.Mount(p.Entity, e), true)
			equal(t, fmt.Sprintf("blames who rides %s with %q and %q", c.kind, c.saddle, c.hand), b.PlayerBehind(e) == p.ID, c.blames)
			b.exit(e, entity.Discarded)
			b.exit(p.Entity, entity.Quit)
		}
	})
}

// TestStepsAreCounted: the first step takes 1.67 blocks and each further one as many, also after time has stood still.
func TestStepsAreCounted(t *testing.T) {
	inTheWool(t, func(t *testing.T, b *lab, ground *woolenGround) {
		b.pass(1)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.pass(2)
		var at []int
		for i := range 60 {
			edit(p.Entity, func(b *entity.Body) { b.Pos.X += 0.1 })
			if i == 20 {
				b.clock += 50 // the clock of the server goes on while the world is frozen
			}
			was := len(ground.heard)
			if b.pass(1); len(ground.heard) > was {
				at = append(at, i+1)
			}
		}
		equal(t, "tenths of a block at which one hears a step", fmt.Sprint(at), "[17 34 51]")
	})
}

// Measured with a sensor three blocks beside them.
func TestShortFallsAreHeard(t *testing.T) {
	inTheWool(t, func(t *testing.T, b *lab, ground *woolenGround) {
		for _, high := range []float64{0, 0.01, 0.05, 0.3} {
			e, _ := b.put("cow", 0.5, 64+high, 0.5)
			ground.heard = nil
			b.pass(20)
			equal(t, fmt.Sprintf("a cow %g above the ground is heard", high), slices.Contains(ground.heard, noise.HitGround), high > 0)
			b.exit(e, entity.Discarded)
		}
		b.blocks.Fill(0, 64, 8, 0, 64, 8, "rail")
		for _, c := range []struct {
			kind string
			high float64
			z    float64
			want bool
		}{{"minecart", 0.3, 4.5, true}, {"chest_minecart", 1, 4.5, true}, {"oak_boat", 1, 4.5, false}, {"minecart", 0.5, 8.5, false}} {
			e := b.launch(c.kind, 0.5, 64+c.high, c.z)
			ground.heard = nil
			b.pass(20)
			equal(t, fmt.Sprintf("a %s %g above the ground at %g is heard", c.kind, c.high, c.z), slices.Contains(ground.heard, noise.HitGround), c.want)
			b.exit(e, entity.Discarded)
		}
		b.blocks.Fill(0, 64, 4, 0, 64, 4, "white_carpet")
		e := b.DropItem(b.level, geom.Vec3{X: 0.5, Y: 64.0625, Z: 4.5}, geom.Vec3{}, b.stack("stone", 1), 1000)
		b.pass(40)
		b.blocks.Fill(0, 64, 4, 0, 64, 4, "air")
		ground.heard = nil
		b.pass(20)
		equal(t, "an item is heard whose carpet is taken away", slices.Contains(ground.heard, noise.HitGround), true)
		b.exit(e, entity.Discarded)
	})
}

// Measured: no landing is heard under water, none after a teleport and none of who gets off.
func TestQuietLandings(t *testing.T) {
	inTheWool(t, func(t *testing.T, b *lab, ground *woolenGround) {
		quiet := func(what string, e *entity.Entity, change func()) {
			b.pass(3)
			change()
			ground.heard = nil
			b.pass(80)
			equal(t, what+" is on the ground", e.Body.OnGround && e.Body.Pos.Y == 64, true)
			equal(t, what+" is heard", slices.Contains(ground.heard, noise.HitGround), false)
			b.exit(e, entity.Discarded)
		}
		nothing := func() {}
		b.blocks.Fill(-1, 64, 11, 1, 66, 13, "glass")
		b.blocks.Fill(0, 64, 12, 0, 66, 12, "water")
		husk, _ := b.put("husk", 0.5, 65.2, 12.5)
		quiet("a husk in water", husk, nothing)
		stand := b.deepStand(0.5, 12.5)
		quiet("an armor stand in water", stand, func() { b.Move(stand, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 65.2, Z: 12.5}}) })
		quiet("a minecart in water", b.launch("minecart", 0.5, 65.2, 12.5), nothing)
		b.blocks.Put(0, 64, 4, "stone")
		cow, _ := b.put("cow", 0.5, 65, 4.5)
		quiet("a cow that is sent down", cow, func() { b.Move(cow, Place{Level: b.level, Pos: geom.Vec3{X: 2.5, Y: 64, Z: 4.5}}) })
		horse, _ := b.put("horse", 8.5, 64, 4.5)
		rider, _ := b.put("husk", 8.5, 64, 4.5)
		b.Ride(rider, horse)
		quiet("who gets off a horse", rider, func() { b.Dismount(rider) })
		b.exit(horse, entity.Discarded)
	})
}

// TestThingsAreHeard when they come down.
func TestThingsAreHeard(t *testing.T) {
	inTheWool(t, func(t *testing.T, b *lab, ground *woolenGround) {
		b.blocks.Fill(4, 61, -2, 20, 61, 2, "stone")
		b.blocks.Fill(4, 62, -2, 20, 63, 2, "water")
		falls := func(what string, e *entity.Entity, want noise.Event) {
			b.pass(1)
			ground.heard = nil
			b.pass(40)
			n := 0
			for _, x := range ground.heard {
				if x == want {
					n++
				}
			}
			equal(t, what+" is heard", n > 0, true)
			b.exit(e, entity.Discarded)
		}
		at := geom.Vec3{X: 0.5, Y: 66, Z: 0.5}
		falls("an item", b.DropItem(b.level, at, geom.Vec3{}, b.stack("stone", 1), 1000), noise.HitGround)
		b.Award(b.level, at, 1)
		falls("an orb", b.byClass("ExperienceOrb")[0], noise.HitGround)
		falls("a boat in the water", b.launch("oak_boat", 10.5, 66, 0.5), noise.Splash)
	})
}
