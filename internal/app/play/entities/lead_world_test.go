package entities

import (
	"math"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// ledLab has a cow without a will on a lead that Anna holds, and a nether that looks like the world.
func ledLab(t *testing.T) (b *lab, p *Player, cow *entity.Entity, to func(level int, x float64) Place) {
	b = newMeadow(t, nil)
	b.addLevel("minecraft:the_nether", 1)
	p, _ = b.join("Anna", 0.5, 64, 0.5)
	cow, m := b.put("cow", 3.5, 64, 0.5)
	m.Still = true
	equal(t, "led", b.Lead(cow, p.Entity), true)
	b.pass(2)
	return b, p, cow, func(level int, x float64) Place {
		return Place{Level: b.rooms[level].Level, Pos: geom.Vec3{X: x, Y: 64, Z: 0.5}}
	}
}

func (b *lab) leadsIn(level int) (n int) {
	for e := range b.rooms[level].ents.All() {
		if b.data.Entities[e.Type].Key == key.MC("item") {
			n++
		}
	}
	return n
}

func TestLeadsWaitForHoldersInOtherWorlds(t *testing.T) {
	for back, holds := range map[float64]bool{0.5: true, 24.5: false} {
		b, p, cow, to := ledLab(t)
		b.Move(p.Entity, to(1, 0.5))
		b.pass(2 * leadWaits)
		equal(t, "leads on the ground while she is away", b.leadsIn(0)+b.leadsIn(1), 0)
		equal(t, "holder while she is away", b.HolderOf(cow), p.Entity)
		equal(t, "holder that the cow goes to", b.rooms[0].leadOf(cow).holder, nil)
		b.rules.off = map[key.Key]bool{"minecraft:entity_drops": true}
		b.Move(p.Entity, to(0, back))
		b.pass(2)
		equal(t, "held again", b.HolderOf(cow) == p.Entity, holds)
		equal(t, "on the ground", b.leadsIn(0) == 1, !holds)
	}
}

// A cow strolls around the place where its holder was, and as far as it likes once the lead is gone.
func TestCowsStayWhereTheirHolderLeftThem(t *testing.T) {
	b, p, cow, to := ledLab(t)
	cow.Logic.(*Mob).Still = false
	b.Move(p.Entity, to(1, 0.5))
	for range 6000 {
		b.pass(1)
		if far := between(middle(blockAt(cow.Body.Pos)), middle(geom.BlockPos{Y: 64})); far >= leadHome*leadHome {
			t.Fatalf("the cow is %v blocks away", math.Sqrt(far))
		}
	}
}

// TestLeadsKnowWhereTheirHolderWas has a holder who goes in the tick in which it takes the lead.
func TestLeadsKnowWhereTheirHolderWas(t *testing.T) {
	b, p, cow, to := ledLab(t)
	b.Lead(cow, nil)
	b.setPlace(p.Entity, geom.Vec3{X: 6.5, Y: 64, Z: 0.5}, geom.Rot{})
	equal(t, "led", b.Lead(cow, p.Entity), true)
	b.Move(p.Entity, to(1, 30.5))
	b.pass(2)
	equal(t, "holder", b.HolderOf(cow), p.Entity)
	equal(t, "place where it was", b.rooms[0].leadOf(cow).end(), geom.BlockPos{X: 6, Y: 64})
}

func TestLeadsFallOnceNobodyCanHoldThem(t *testing.T) {
	for what, happens := range map[string]func(*lab, *Player){
		"leaves": func(b *lab, p *Player) { b.Leave(p) },
		"leaves from the nether": func(b *lab, p *Player) {
			b.Move(p.Entity, Place{Level: b.rooms[1].Level, Pos: p.Body.Pos})
			b.pass(1)
			b.Leave(p)
		},
		"becomes a spectator": func(b *lab, p *Player) { p.Mode = Spectator },
		"dies":                func(b *lab, p *Player) { b.Hurt(p.Entity, b.Damage("minecraft:generic_kill"), 1e9) },
	} {
		b, p, cow, _ := ledLab(t)
		happens(b, p)
		b.pass(1)
		equal(t, "leads on the ground when the holder "+what, b.leadsIn(0), 1)
		equal(t, "holder", b.HolderOf(cow), nil)
	}
}

func TestLeadsGoAlongToOtherWorlds(t *testing.T) {
	b, p, cow, to := ledLab(t)
	b.rules.off = map[key.Key]bool{"minecraft:entity_drops": true}
	cow = b.Move(cow, to(1, 3.5))
	b.pass(leadWaits - 10)
	equal(t, "leads on the ground at first", b.leadsIn(0)+b.leadsIn(1), 0)
	b.Move(p.Entity, to(1, 0.5))
	b.pass(2)
	equal(t, "holder who has followed", b.HolderOf(cow), p.Entity)
	cow = b.Move(cow, to(0, 3.5))
	b.pass(leadWaits + 10)
	equal(t, "leads where the cow is", b.leadsIn(0), 1)
	equal(t, "leads where it was", b.leadsIn(1), 0)
	if _, kept := cow.Extra.Get(savedLead); kept {
		t.Error("the cow still has its lead")
	}
}

// The same for a zombie that holds the lead, with and without one that comes after the cow.
func TestLeadsGoAlongWithoutThoseWhoHoldThem(t *testing.T) {
	for _, follows := range []bool{true, false} {
		b, _, cow, to := ledLab(t)
		b.rules.off = map[key.Key]bool{"minecraft:entity_drops": true}
		zombie, m := b.put("zombie", 0.5, 64, 0.5)
		m.Still = true
		equal(t, "led", b.Lead(cow, zombie), true)
		cow = b.Move(cow, to(1, 3.5))
		b.pass(leadWaits / 2)
		equal(t, "leads on the ground at first", b.leadsIn(0)+b.leadsIn(1), 0)
		if follows {
			zombie = b.Move(zombie, to(1, 0.5))
		}
		b.pass(leadWaits)
		equal(t, "held again", b.HolderOf(cow) == zombie, follows)
		equal(t, "leads on the ground", b.leadsIn(1) == 1, !follows)
	}
}

func TestFencesHoldLeadsInTheirWorldOnly(t *testing.T) {
	for x, tied := range map[float64]bool{3.5: true, 24.5: false} {
		b, _, cow, to := ledLab(t)
		b.rules.off = map[key.Key]bool{"minecraft:entity_drops": true}
		b.blocks.Fill(5, 64, 0, 5, 64, 0, "oak_fence")
		b.Lead(cow, b.knotAt(b.rooms[0], geom.BlockPos{X: 5, Y: 64}))
		b.pass(1)
		cow = b.Move(cow, to(1, x)) // where the same fence stands
		b.pass(2)
		equal(t, "tied to the fence in the nether", b.HolderOf(cow) != nil, tied)
		equal(t, "leads in the nether", b.leadsIn(1) == 1, !tied)
		equal(t, "leads in the world", b.leadsIn(0), 0)
		equal(t, "knots in the world", len(b.of("leash_knot")), 0)
	}
}

func TestSavedLeadsWithoutAFence(t *testing.T) {
	for _, drops := range []bool{true, false} {
		b := newMeadow(t, nil)
		b.rules.off = map[key.Key]bool{"minecraft:entity_drops": !drops}
		e := b.load(t, "cow", geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, "NoAI", int8(1), savedLead, []int32{4, 64, 0})
		b.pass(leadWaits - 10)
		equal(t, "leads on the ground", b.leadsIn(0), 0)
		b.pass(20)
		equal(t, "leads that fall", b.leadsIn(0) == 1, drops)
		_, kept := e.Extra.Get(savedLead)
		equal(t, "kept", kept, false)
	}
}

// TestSavedLeadsBreakWhereOthersDo has a lead of 11.985 blocks from middle to middle, which is 12.03 from feet to feet.
func TestSavedLeadsBreakWhereOthersDo(t *testing.T) {
	b := newMeadow(t, nil)
	b.blocks.Put(10, 70, 0, "oak_fence")
	e := b.load(t, "cow", geom.Vec3{X: 0.08, Y: 64, Z: 0.5}, "NoAI", int8(1), savedLead, []int32{10, 70, 0})
	b.pass(3)
	equal(t, "tied", b.HolderOf(e) != nil, true)
	equal(t, "leads on the ground", b.leadsIn(0), 0)
}

// TestWhoStrollsOnALead ties beings to a fence beside them. Those with a brain stay where they are.
func TestWhoStrollsOnALead(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 12.5, 64, 0.5)
		b.blocks.Put(2, 64, 0, "oak_fence")
		for _, kind := range []string{"armadillo", "goat", "camel", "sniffer", "frog", "hoglin", "zoglin", "cow", "pig"} {
			strolls := kind == "cow" || kind == "pig"
			e, m := b.put(kind, 0.5, 64, 0.5)
			if kind == "hoglin" {
				netherExileOf(m).Immune = true
			}
			b.pass(2)
			b.Lead(e, b.knotAt(b.rooms[0], geom.BlockPos{X: 2, Y: 64}))
			way := 0
			for range 3000 {
				if b.pass(1); len(m.mind.way) > int(m.mind.at) && !m.mind.heels || e.Body.Pos.Y > 65 {
					way++
				}
			}
			equal(t, "a "+kind+" strolls on a lead", way > 0, strolls)
			b.exit(e, entity.Discarded)
			b.pass(2)
		}
	})
}

// TestPluginsMeddleWhileAKnotGoes has plugins that do something to a cow, or to who gets its lead, while they hear that its old knot goes.
func TestPluginsMeddleWhileAKnotGoes(t *testing.T) {
	for what, c := range map[string]struct {
		does  func(b *lab, cow *entity.Entity, p *Player)
		holds bool
	}{
		"do nothing": {func(*lab, *entity.Entity, *Player) {}, true},
		"untie it":   {func(b *lab, cow *entity.Entity, _ *Player) { b.Lead(cow, nil) }, false},
		"remove it":  {func(b *lab, cow *entity.Entity, _ *Player) { b.Vanish(cow) }, false},
		"send it away": {func(b *lab, cow *entity.Entity, _ *Player) {
			b.Move(cow, Place{Level: b.rooms[1].Level, Pos: cow.Body.Pos})
		}, false},
		"kick the player": {func(b *lab, _ *entity.Entity, p *Player) { b.Leave(p) }, false},
	} {
		for how, takes := range map[string]func(b *lab, cow, knot *entity.Entity, p *Player){
			"a click":  func(b *lab, _, knot *entity.Entity, p *Player) { b.Interact(p, knot, Touch{}) },
			"a plugin": func(b *lab, cow, _ *entity.Entity, p *Player) { b.Lead(cow, p.Entity) },
		} {
			b, p, cow, _ := ledLab(t)
			b.blocks.Put(2, 64, 2, "oak_fence")
			knot := b.knotAt(b.rooms[0], geom.BlockPos{X: 2, Y: 64, Z: 2})
			equal(t, "tied", b.Lead(cow, knot), true)
			heard := false
			b.env.Listener = &usher{going: func(e *entity.Entity) { heard = e == knot; c.does(b, cow, p) }}
			takes(b, cow, knot, p)
			b.pass(2)
			when := " after " + how + " while plugins " + what
			equal(t, "the knot is gone"+when, heard && !alive(knot), true)
			equal(t, "she holds the lead"+when, b.HolderOf(cow) == p.Entity, c.holds)
			equal(t, "leads in the world"+when, len(b.rooms[0].tied), map[bool]int{true: 1}[c.holds])
		}
	}
}

// TestKnotsWithoutALeadStay as long as their fence, and those that had one go with it.
func TestKnotsWithoutALeadStay(t *testing.T) {
	b, _, cow, _ := ledLab(t)
	b.blocks.Put(2, 64, 2, "oak_fence")
	knot := b.knotAt(b.rooms[0], geom.BlockPos{X: 2, Y: 64, Z: 2})
	b.pass(4 * looksEvery)
	equal(t, "one that nobody has used is there", alive(knot), true)
	b.Lead(cow, knot)
	b.pass(2)
	b.Lead(cow, nil)
	b.pass(2)
	equal(t, "one that has lost its lead is there", alive(knot), false)
	knot = b.knotAt(b.rooms[0], geom.BlockPos{X: 2, Y: 64, Z: 2})
	b.blocks.Put(2, 64, 2, "air")
	b.pass(looksEvery)
	equal(t, "one without its fence is there at first", alive(knot), true)
	b.pass(1)
	equal(t, "one without its fence is there", alive(knot), false)
}

// TestPluginsKeepKnotsWithoutAFence by refusing what they hear when its fence is gone.
func TestPluginsKeepKnotsWithoutAFence(t *testing.T) {
	b, _, _, _ := ledLab(t)
	c := &curator{forbids: true}
	b.env.Listener = c
	b.blocks.Put(2, 64, 2, "oak_fence")
	knot := b.knotAt(b.rooms[0], geom.BlockPos{X: 2, Y: 64, Z: 2})
	b.pass(1)
	equal(t, "what plugins hear beside a fence", len(c.said), 0)
	b.blocks.Put(2, 64, 2, "air")
	b.pass(looksEvery)
	equal(t, "what plugins hear without one", strings.Join(c.said, ", "), "unhang 3")
	equal(t, "is there when they refuse", alive(knot), true)
	c.forbids = false
	b.pass(looksEvery)
	equal(t, "is there when they do not", alive(knot), false)
}
