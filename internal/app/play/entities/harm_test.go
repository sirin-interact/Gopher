package entities

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// harms keeps what every hit was, and who gave effects.
type harms struct {
	Quiet
	refuses bool
	asked   []float32 // the damage before anybody has agreed
	got     []Harm
	givers  []*entity.Entity
}

func (h *harms) Hurting(_ *entity.Entity, x *Hit) bool {
	h.asked = append(h.asked, x.Amount)
	x.Done = func(x Harm) { h.got = append(h.got, x) }
	return !h.refuses
}

func (h *harms) Afflicting(_ *entity.Entity, _, now Effect, x Affliction, replace bool) (bool, bool) {
	if now.Ticks != 0 {
		h.givers = append(h.givers, x.By)
	}
	return replace, true
}

// The numbers were seen on the official server.
func TestHarm(t *testing.T) {
	d, h := entitytest.New(), &harms{}
	d.Tags[damageTypes]["minecraft:is_freezing"] = []registry.ID{d.ID(damageTypes, "minecraft:starve")}
	d.Tags[damageTypes]["minecraft:damages_helmet"] = []registry.ID{d.ID(damageTypes, "minecraft:cactus")}
	d.Tags[entityTypes]["minecraft:freeze_hurts_extra_types"] = []registry.ID{d.ID(entityTypes, "minecraft:zombie")}
	b := newLabWith(t, d, func(e *Env) { e.Listener = h })
	for _, c := range []struct {
		about string
		kind  key.Key
		dress func(*Living)
		hits  []float32
		want  []Harm
	}{
		{"a plain hit", mobAttack, func(*Living) {}, []float32{10}, []Harm{{Dealt: 10, Taken: 10}}},
		{"a hit without damage", mobAttack, func(*Living) {}, []float32{0}, []Harm{{}}},
		{"on armor", mobAttack, func(l *Living) { l.Gear[Chest] = b.stack("iron_chestplate", 1) }, []float32{10}, []Harm{{Dealt: 10, Taken: 10}}},
		{"on absorption", mobAttack, func(l *Living) { l.Absorption = 4 }, []float32{10}, []Harm{{Dealt: 10, Taken: 10}}},
		{"on little health", mobAttack, func(l *Living) { l.Health = 4 }, []float32{10}, []Harm{{Dealt: 10, Taken: 10}}},
		{"cold", "minecraft:starve", func(*Living) {}, []float32{2}, []Harm{{Dealt: 2, Taken: 10}}},
		{"on a helmet", "minecraft:cactus", func(l *Living) { l.Gear[Head] = b.stack("stone", 1) }, []float32{10}, []Harm{{Dealt: 10, Taken: 7.5}}},
		{"a weaker one afterwards", mobAttack, func(*Living) {}, []float32{10, 6, 10}, []Harm{{Dealt: 10, Taken: 10}}},
		{"a harder one afterwards", mobAttack, func(*Living) {}, []float32{10, 16}, []Harm{{Dealt: 10, Taken: 10}, {Dealt: 16, Taken: 16}}},
	} {
		e, m := b.put("zombie", 0.5, 64, 0.5)
		c.dress(&m.Living)
		h.got = nil
		for _, amount := range c.hits {
			b.Hurt(e, b.Damage(c.kind), amount)
		}
		equal(t, c.about, fmt.Sprint(h.got), fmt.Sprint(c.want))
	}
}

func TestHarmBehindAShield(t *testing.T) {
	h := &harms{}
	b := newMeadow(t, func(e *Env) { e.Listener = h })
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	front, _ := b.put("zombie", 0.5, 64, 2)
	behind, _ := b.put("zombie", 0.5, 64, -1)
	b.LivingStill(front, behind)
	p.Inventory.Set(inventorySlots[OffHand], b.stack("shield", 1))
	b.UseItem(p, true)
	b.pass(6)
	hit := func(about string, by *entity.Entity, kind key.Key, want Harm) {
		t.Helper()
		p.pause, h.got = 0, nil
		b.Hurt(p.Entity, Source{Type: b.Damage(kind).Type, By: by}, 4)
		equal(t, about, fmt.Sprint(h.got), fmt.Sprint([]Harm{want}))
	}
	hit("from the front", front, mobAttack, Harm{Dealt: 4, Blocked: true})
	hit("from behind", behind, mobAttack, Harm{Dealt: 4, Taken: 4})
	hit("magic", nil, "minecraft:magic", Harm{Dealt: 4, Taken: 4})
	b.rules.difficulty = hard
	hit("on hard", behind, mobAttack, Harm{Dealt: 6, Taken: 6})
}

// Who gives an effect: whoever has thrown or shot something, or the thing itself without anybody, and always the cloud.
func TestGiversOfEffects(t *testing.T) {
	h := &harms{}
	b := newMeadow(t, func(e *Env) { e.Listener = h })
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	zombie, _ := b.put("zombie", 8.5, 64, 0.5)
	b.LivingStill(zombie)
	for _, c := range []struct {
		about, kind string
		by          *entity.Entity
		want        string
	}{
		{"a bottle of a zombie", "splash_potion", zombie, "zombie"}, {"its own bottle", "splash_potion", p.Entity, "player"},
		{"a bottle of nobody", "splash_potion", nil, "splash_potion"},
		{"a cloud of a zombie", "lingering_potion", zombie, "area_effect_cloud"}, {"a cloud of nobody", "lingering_potion", nil, "area_effect_cloud"},
		{"an arrow of a zombie", "arrow", zombie, "zombie"}, {"an arrow of nobody", "arrow", nil, "arrow"},
	} {
		p.pause, h.givers = 0, nil // or the second arrow falls through it
		shot := Shot{Kind: b.Types.ID(key.MC(c.kind)), Item: b.potion("tipped_arrow", "swiftness"), By: c.by, At: geom.Vec3{X: 0.5, Y: 67, Z: 0.5}, Way: geom.Vec3{Y: -1}, Force: 1}
		if strings.HasSuffix(c.kind, "potion") {
			shot.Item, shot.At.X = b.potion(c.kind, "swiftness"), 1.5 // beside it
		}
		b.Shoot(b.level, shot)
		b.until(c.about, 60, func() bool { return len(p.Effects()) > 0 })
		if len(h.givers) == 0 || h.givers[0] == nil || b.data.Entities[h.givers[0].Type].Key != key.MC(c.want) {
			t.Errorf("%s comes from %v, want %s", c.about, h.givers, c.want)
		}
		for _, e := range b.of("area_effect_cloud") {
			b.exit(e, entity.Killed)
		}
		b.ClearEffects(p.Entity, ByUnknown)
	}
	h.givers = nil
	skull := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:fireball"), At: geom.Vec3{X: 5, Y: 70, Z: 5}, Way: geom.Vec3{Y: 1}, Force: 1}) // it is no kind of the test data
	withers(b.Entities, skull, skull.Logic.(*Projectile), p.Entity)
	equal(t, "a skull of nobody", len(h.givers) == 1 && h.givers[0] == skull, true)
}

// Whom a wind charge pushes falls only below the place where it was, whoever has shot it.
func TestWindBreaksFalls(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		step := func(y float64) { b.Walk(p, geom.Vec3{X: 0.5, Y: y, Z: 0.5}, y == math.Trunc(y)) }
		for _, c := range []struct {
			by      string
			waits   int
			down, y float64 // where the player lands, and what that costs
			again   float64 // what one more jump costs
		}{
			{"wind_charge", 0, 64, 0, 5}, {"wind_charge", blastLasts - 1, 64, 0, 5}, {"wind_charge", blastLasts, 64, 5, 5}, {"wind_charge", 0, 62, 0, 0}, {"wind_charge", 0, 59, 2, 5},
			{"breeze_wind_charge", 0, 64, 5, 5}, {"tnt", 0, 64, 5, 5}, {"", 0, 64, 5, 5},
		} {
			jump := func(from, to float64) (cost float64) {
				p.Health, p.pause = 20, 0
				step(from + 0.5)
				step(from + 8.5)
				step(to + 0.5)
				step(to)
				return 20 - float64(p.Health)
			}
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
			step(64)
			var by *entity.Entity
			if c.by != "" {
				by = b.Types.New(1<<20, entity.UUID{1}, b.Types.ID(key.Key("minecraft:"+c.by)))
			}
			b.BlownBy(p, by)
			b.pass(c.waits)
			step(64)
			first := jump(64, c.down)
			if second := jump(c.down, c.down); first != c.y || second != c.again {
				t.Errorf("%q, %d ticks on the ground, down to %v: hurt by %v and %v, want %v and %v", c.by, c.waits, c.down, first, second, c.y, c.again)
			}
		}
	}, "cow")
}

// Since 26.2 every explosion is remembered. In 1.21.11 those of beings and in 26.1.2 only a wind charge, until a landing at its
// height or far below, or a report from the ground after a while.
func TestBlownBy(t *testing.T) {
	for _, protocol := range []int32{windOnly - 1, windOnly, EveryBlast} {
		d, old := entitytest.New(), protocol < EveryBlast
		d.Version.Protocol = protocol
		b := newLabWith(t, d, nil)
		b.blocks.Fill(-8, 63, -8, 8, 63, 8, "grass_block")
		b.rules.off["minecraft:fall_damage"] = true
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		wind, ball := b.Types.New(1<<20, entity.UUID{1}, b.Types.ID("minecraft:wind_charge")), b.Types.New(1<<20+1, entity.UUID{2}, b.Types.ID("minecraft:fireball"))
		step := func(y float64) {
			to, ground := geom.Vec3{X: 0.5, Y: y, Z: 0.5}, y <= 64 && y != 62
			if strolls, _ := b.Stroll(p, to, p.Body.Rot); !ground || !strolls { // as in the game
				b.Walk(p, to, ground)
			}
		}
		for _, c := range []struct {
			about         string
			by            *entity.Entity
			later         func()
			before, since bool // whether it is still known
		}{
			{"a fireball", ball, func() {}, protocol < windOnly, true},
			{"a block", nil, func() {}, false, true},
			{"a wind charge", wind, func() {}, true, true},
			{"a fireball after it", wind, func() { b.BlownBy(p, ball) }, protocol < windOnly, true},
			{"a moment on the ground", wind, func() { b.pass(blastLasts - 1); step(64) }, true, true},
			{"a while on the ground", wind, func() { b.pass(blastLasts); step(64) }, false, true},
			{"a while in the air", wind, func() { step(70); b.pass(blastLasts); step(69) }, true, true},
			{"a landing at its height", wind, func() { step(65); step(64) }, false, true},
			{"a landing below", wind, func() { step(62); step(60.5) }, true, true},
			{"a landing far below", wind, func() { step(62); step(60) }, false, true},
			{"the next life", wind, func() {
				b.Kill(p.Entity)
				b.Respawn(p, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
			}, false, false},
		} {
			step(64)
			b.BlownBy(p, c.by)
			c.later()
			if want := old && c.before || !old && c.since; (p.Blown != nil) != want {
				t.Errorf("protocol %d, %s: remembered as %+v", protocol, c.about, p.Blown)
			}
		}
	}
}

// The official 26.4.1 pushes players with snowballs that do no damage, and lets a shield stop them. No version before does.
func TestSnowballsAtPlayers(t *testing.T) {
	plays := func(t *testing.T, b *lab, works bool) {
		h := &harms{}
		b.env.Listener = h
		b.rules.difficulty = peaceful
		uses := int64(0)
		b.env.Count = func(_ *entity.Entity, _, name key.Key, n int64) {
			if name == "minecraft:shield" || name == "minecraft:damage_blocked_by_shield" {
				uses += n
			}
		}
		p, c := b.join("Anna", 0.5, 64, 0.5)
		p.Inventory.Set(inventorySlots[OffHand], b.stack("shield", 1))
		for _, x := range []struct {
			kind, item     string
			raised, behind bool
			works          bool
		}{
			{"snowball", "snowball", false, false, true}, {"snowball", "snowball", true, false, true}, {"snowball", "snowball", true, true, true},
			{"snowball", "egg", false, false, false}, {"ender_pearl", "ender_pearl", false, false, false},
			{"egg", "snowball", false, false, false}, {"egg", "egg", true, false, false}, // last, because chicks may hatch and stand in the way
		} {
			about := fmt.Sprintf("%s of %s, shield %v, from behind %v", x.kind, x.item, x.raised, x.behind)
			b.StopUsing(p)
			if x.raised {
				equal(t, about+" is raised", b.UseItem(p, true), true)
				b.pass(6)
			}
			p.pause, h.got, c.got = 0, nil, nil
			shot := Shot{Kind: b.Types.ID(key.MC(x.kind)), Item: b.stack(x.item, 1), At: geom.Vec3{X: 0.5, Y: 65, Z: 3.5}, Way: geom.Vec3{Z: -1}, Force: 1}
			if x.behind {
				shot.At.Z, shot.Way.Z = -2.5, 1
			}
			ball := b.Shoot(b.level, shot)
			b.until(about, 20, func() bool { return ball.Removed != entity.Alive })
			blocked, want := x.raised && !x.behind, "[]"
			if works && x.works {
				want = fmt.Sprint([]Harm{{Blocked: blocked}})
			}
			equal(t, about, fmt.Sprint(h.got), want)
			_, pushed := last[*out.EntityVelocity](c.got)
			equal(t, about+" pushes", pushed, works && x.works && !blocked)
		}
		equal(t, "health", p.Health, 20)
		equal(t, "damage of the shield", b.env.Items.Damage(p.Inventory.Get(inventorySlots[OffHand])), 0)
		equal(t, "uses of the shield", uses, 0)
	}
	for _, works := range []bool{false, true} {
		d := entitytest.New()
		if works {
			d.Tags[itemTypes]["minecraft:knocks_back_players_even_with_zero_damage"] = []registry.ID{d.ID(itemTypes, "minecraft:snowball")}
		}
		plays(t, newLabWith(t, d, nil), works)
	}
	for _, version := range versions {
		t.Run(version, func(t *testing.T) { plays(t, newPackLab(t, version, &testSky{}), version == "26.4.1") })
	}
}

// Plugins are asked about such a hit, too, which has no damage, and whoever refuses it keeps the player from being pushed.
func TestRefusedSnowball(t *testing.T) {
	d, h := entitytest.New(), &harms{}
	d.Tags[itemTypes]["minecraft:knocks_back_players_even_with_zero_damage"] = []registry.ID{d.ID(itemTypes, "minecraft:snowball")}
	b := newLabWith(t, d, func(e *Env) { e.Listener = h })
	p, c := b.join("Anna", 0.5, 64, 0.5)
	for _, h.refuses = range []bool{false, true} {
		about, want := fmt.Sprintf("refused %v", h.refuses), "[{0 0 false}]"
		if h.refuses {
			want = "[]"
		}
		p.pause, h.asked, h.got, c.got = 0, nil, nil, nil
		ball := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:snowball"), Item: b.stack("snowball", 1), At: geom.Vec3{X: 0.5, Y: 65, Z: 3.5}, Way: geom.Vec3{Z: -1}, Force: 1})
		b.until(about, 20, func() bool { return ball.Removed != entity.Alive })
		equal(t, about+", asked", fmt.Sprint(h.asked), "[0]")
		equal(t, about+", told", fmt.Sprint(h.got), want)
		_, pushed := last[*out.EntityVelocity](c.got)
		equal(t, about+", pushed", pushed, !h.refuses)
	}
}

// On Paper 1.21.11 and 26.4.1 arrows that a plugin sets on fire light whom they hit.
func TestPluginsLightArrows(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	arrow := b.Shoot(b.level, Shot{Kind: b.known.arrow, At: geom.Vec3{X: 0.5, Y: 65.2, Z: 3.5}, Way: geom.Vec3{Z: -1}, Force: 1})
	equal(t, "it is lit", [2]any{SetFire(arrow, 100), Fire(arrow)}, [2]any{true, int32(100)})
	b.pass(1)
	equal(t, "it looks so", arrow.Flag(b.known.flags, flagBurning), true)
	b.pass(4)
	equal(t, "Anna burns", p.Fire > 80, true)
}

// On Paper 1.21.11 and 26.4.1 zombies that attack for a plugin do what their swords do.
func TestPluginsLetMobsHit(t *testing.T) {
	b, _ := newSpellLab(t, "26.4.1")
	zombie, z := b.put("zombie", 1.5, 64, 0.5)
	cow, m := b.put("cow", 0.5, 64, 0.5)
	z.Gear[MainHand] = b.spelledWith("diamond_sword", map[string]int32{"fire_aspect": 2})
	m.SetBase(b.known.maxHealth, 100)
	m.Health = 100
	b.LetHit(zombie, cow)
	equal(t, "the cow burns and is hurt", [2]any{m.Fire, m.Health < 100}, [2]any{int32(160), true})
}

// In the official 1.21.11 and 26.4.1 a burning arrow sets on fire whom it hurts, also by 0, and nobody else.
func TestWhomBurningArrowsKindle(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	shield := func(p *Player) {
		p.Inventory.Set(inventorySlots[OffHand], b.stack("shield", 1))
		b.UseItem(p, true)
		b.pass(6)
	}
	for name, x := range map[string]struct {
		before func(p *Player)
		pierce int8
		burns  bool
	}{
		"bare": {func(*Player) {}, 0, true}, "behind a shield": {shield, 0, false}, "behind a shield that is pierced": {shield, 1, true},
		"after a stronger hit": {func(p *Player) { p.pause, p.lastHurt = 20, 19 }, 0, false}, "without damage": {func(p *Player) { b.afflict(p.Entity, "resistance", 4, 100) }, 0, true},
		"invulnerable": {func(p *Player) { p.Invulnerable = true }, 0, false},
	} {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		x.before(p)
		arrow := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:arrow"), At: geom.Vec3{X: 0.5, Y: 65.2, Z: 3.5}, Way: geom.Vec3{Z: -1}, Force: 1, Fire: 1000, Pierce: x.pierce})
		for range 5 {
			if x.pierce == 0 && arrow.Removed != entity.Alive {
				break
			}
			b.pass(1)
		}
		equal(t, name+": burns", p.Fire > 80, x.burns)
		b.Leave(p)
		if arrow.Removed == entity.Alive {
			b.exit(arrow, entity.Discarded)
		}
	}
}
