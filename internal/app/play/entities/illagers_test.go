package entities

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/race"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

var raiderNames = []string{"witch", "pillager", "vindicator", "evoker", "illusioner", "ravager"}

// inIllagerLabs runs a test in every version, at night on a meadow.
func inIllagerLabs(t *testing.T, test func(t *testing.T, b *lab)) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) { test(t, newPackLab(t, v, &testSky{darkness: night})) })
	}
}

func (b *lab) raidSlays(e *entity.Entity, by *Player) {
	LivingOf(e).pause = 0
	b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: by.Entity}, 1000)
}

// loadIllager puts a being of a file into the level.
func (b *lab) loadIllager(name string, at geom.Vec3, more ...any) (*entity.Entity, *Mob) {
	b.t.Helper()
	c := nbt.NewCompound().Put("id", "minecraft:"+name).Put("Pos", doubles(at))
	for i := 0; i < len(more); i += 2 {
		c.Put(more[i].(string), more[i+1])
	}
	e, err := b.Load(c)
	if err != nil {
		b.t.Fatal(err)
	}
	if err := b.Enter(e, b.level); err != nil {
		b.t.Fatal(err)
	}
	return e, e.Logic.(*Mob)
}

func (b *lab) raidWatcher(x, z float64) *Player {
	p, _ := b.join("Eve", x, 64, z)
	b.SetMode(p, Creative)
	return p
}

func TestRaidersOfEveryVersion(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p := b.raidWatcher(20.5, 0.5)
		fields := map[string][2]string{
			"witch": {"Witch", "DATA_USING_ITEM"}, "pillager": {"Pillager", "IS_CHARGING_CROSSBOW"}, "evoker": {"SpellcasterIllager", "DATA_SPELL_CASTING_ID"},
			"illusioner": {"SpellcasterIllager", "DATA_SPELL_CASTING_ID"}, "vex": {"Vex", "DATA_FLAGS_ID"},
		}
		for _, name := range append([]string{"vex"}, raiderNames...) {
			e := b.Spawn(b.level, b.Types.ID(key.MC(name)), geom.Vec3{X: 1.5, Y: 64, Z: 1.5}, Summoned)
			m := e.Logic.(*Mob)
			if m.kind == nil || len(m.kind.hunts) == 0 || m.Nature == nil {
				t.Fatalf("%s has no mind", name)
			}
			if f, ok := fields[name]; ok && b.Types.Of(e.Type, f[0], f[1]) == entity.NoSlot {
				t.Errorf("%s has no %s.%s", name, f[0], f[1])
			}
			for _, sound := range []string{"ambient", "hurt", "death"} {
				b.audience.near = nil
				b.call(e, sound)
				if x, ok := last[*out.Sound](b.audience.near); !ok || x.ID == registry.None || x.Source != sourceHostile {
					t.Errorf("sound %s of %s: %v", sound, name, x)
				}
			}
			b.again(e)
			b.pass(5)
			b.again(e)
			equal(t, name+" never appears by itself", m.kind.lurks, name != "witch" && name != "pillager")
			if x := RaiderOf(e); name != "vex" && !x.Joins {
				t.Errorf("%s joins no raid", name)
			}
			b.raidSlays(e, p)
			equal(t, name+" is dead", m.Dead(), true)
		}
		items, points := b.things()
		if items["minecraft:totem_of_undying"] != 1 || items["minecraft:saddle"] != 1 || items["minecraft:redstone"] < 4 || points < 5*5+10+20 {
			t.Errorf("the dead left %v and %d points", items, points)
		}
	})
}

func TestIllagersOnTheWire(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		c, err := codec.New(codec.Config{Table: codec.NewTable(), Data: b.data, Packets: b.data.Packets})
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range append([]string{"vex"}, raiderNames...) {
			e, m := b.put(name, 0.5, 64, 0.5)
			switch x := m.Nature.(type) {
			case *Witch:
				witchDrinks(b.Entities, e, m, &deed{name: "minecraft:healing"})
			case *Caster:
				x.spell = &evokerFangs
				x.show(b.Entities, e)
			case *Vex:
				x.charges = true
				x.show(b.Entities, e)
			case *Raider:
				b.crown(e)
				b.cranking(e, true)
			}
			b.Cheer(e, true)
			d := out.EntityData{ID: 1, Type: e.Type}
			for slot, v := range e.Meta {
				if v != nil {
					d.Fields = append(d.Fields, out.Field{Index: uint8(slot), Value: v})
				}
			}
			if _, err := c.Append(nil, &d); err != nil {
				t.Errorf("%s: %v", name, err)
			}
			gear := out.Equipment{ID: 1}
			for slot, st := range m.Gear {
				if st.Count > 0 {
					gear.Slots = append(gear.Slots, out.EquipmentSlot{Slot: uint8(slot), Item: st})
				}
			}
			if _, err := c.Append(nil, &gear); err != nil && len(gear.Slots) > 0 {
				t.Errorf("gear of %s: %v", name, err)
			}
		}
	})
}

// --- captains -----------------------------------------------------------------------------------------------------------

func TestCaptains(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p := b.raidWatcher(20.5, 0.5)
		lead := func(name string, why Reason) (n int) {
			for range 400 {
				e := b.Spawn(b.level, b.Types.ID(key.MC(name)), geom.Vec3{X: 1.5, Y: 64, Z: 1.5}, why)
				m, x := e.Logic.(*Mob), RaiderOf(e)
				if x.Leads != item.Same(m.Gear[Head], b.OminousBanner()) || m.Stays || x.Patrols {
					t.Fatalf("%s %+v wears %v and stays: %v", name, *x, m.Gear[Head], m.Stays)
				}
				if x.Leads {
					if n++; n == 1 {
						b.again(e)
					}
				}
				b.exit(e, entity.Discarded)
			}
			return n
		}
		for _, name := range []string{"pillager", "vindicator", "evoker", "illusioner"} {
			if n := lead(name, Hatched); n < 8 || n > 48 {
				t.Errorf("%d of 400 %ss lead", n, name)
			}
			equal(t, name+"s of a patrol that lead by chance", lead(name, Visiting), 0)
		}
		equal(t, "witches that lead", lead("witch", Hatched), 0)
		equal(t, "ravagers that lead", lead("ravager", Summoned), 0)
		if n := lead("pillager", Naturally); n == 0 {
			t.Error("no pillager of an outpost leads")
		}
		for _, w := range []struct {
			name   string
			raid   int32
			near   bool // to any raid, which counts instead of its own
			bottle int32
		}{{"pillager", 0, false, 1}, {"pillager", 3, false, 1}, {"pillager", 0, true, 0}, {"pillager", 3, true, 0}, {"vindicator", 0, false, 0}} {
			b.WatchRaids(func(o *entity.Entity) bool { return w.near })
			e, _ := b.put(w.name, 1.5, 64, 1.5)
			b.patrols(e, true, nil)
			b.Enlist(e, w.raid, 1)
			before, _ := b.things()
			b.raidSlays(e, p)
			after, _ := b.things()
			equal(t, w.name+" drops banners", after["minecraft:white_banner"]-before["minecraft:white_banner"], int32(1))
			equal(t, w.name+" drops bottles", after["minecraft:ominous_bottle"]-before["minecraft:ominous_bottle"], w.bottle)
			if w.name == "vindicator" {
				e, _ := b.put(w.name, 1.5, 64, 1.5)
				b.patrols(e, true, nil)
				b.patrols(e, true, nil)
				again, _ := b.things()
				equal(t, "banners after two crowns", again["minecraft:white_banner"], after["minecraft:white_banner"])
			}
		}
	})
}

// TestRaidersOfARaid has the answers of the official 1.21.11 and 26.4.1.
func TestRaidersOfARaid(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		near := false
		b.WatchRaids(func(*entity.Entity) bool { return near })
		e, _ := b.put("pillager", 1.5, 64, 1.5)
		b.patrols(e, true, nil)
		has := func(what string, want bool) {
			t.Helper()
			equal(t, what, b.About(e).Detail("raider", "has_raid"), any(want))
			equal(t, what+", as a captain", b.About(e).Detail("raider", "is_captain"), any(true))
		}
		has("no raid", false)
		near = true
		has("beside one that it has not joined", true)
		near = false
		b.Enlist(e, 3, 1)
		has("far away from its own", true)
		LivingOf(e).Health = 0
		has("dead", false)
		e.Logic.(*Mob).Gear[Head] = item.Stack{}
		equal(t, "a captain without its banner", b.About(e).Detail("raider", "is_captain"), any(false))
	})
}

// TestOminousBanner compares the banner of a captain with what the advancement for killing one wants.
func TestOminousBanner(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		file, ok := b.data.Files("data/minecraft/advancement/adventure/voluntary_exile.json")
		var doc any
		if err := json.Unmarshal(file, &doc); !ok || err != nil {
			t.Fatal(ok, err)
		}
		var head map[string]any
		var search func(v any)
		search = func(v any) {
			switch v := v.(type) {
			case map[string]any:
				if x, ok := v["head"].(map[string]any); ok {
					head = x
				}
				for _, x := range v {
					search(x)
				}
			case []any:
				for _, x := range v {
					search(x)
				}
			}
		}
		search(doc)
		banner := b.OminousBanner()
		equal(t, "item", any(string(b.data.Items[banner.Item].Key)), head["items"])
		wants, _ := head["components"].(map[string]any)
		equal(t, "components that count", len(wants), 2)
		var tree func(v any) any
		tree = func(v any) any {
			switch v := v.(type) {
			case map[string]any:
				c := nbt.NewCompound()
				for name, x := range v {
					c.Put(name, tree(x))
				}
				return c
			case []any:
				l := nbt.NewList(nbt.CompoundKind)
				for _, x := range v {
					l.Append(tree(x))
				}
				return l
			}
			return v
		}
		for name, v := range wants {
			if !item.Same(b.with(banner, key.Key(name), tree(v)), banner) {
				t.Errorf("another %s is wanted: %v", name, v)
			}
		}
		again, err := b.env.Items.Decode(b.env.Items.Encode(banner))
		equal(t, "the same after saving", err == nil && item.Same(again, banner), true)
	})
}

// --- all raiders --------------------------------------------------------------------------------------------------------

func TestRaidersSpareEachOther(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 8.5)
		for _, name := range append([]string{"vex"}, raiderNames...) {
			e, m := b.put(name, 0.5, 64, 0.5)
			for _, by := range []string{"pillager", "witch", "ravager", "cow"} {
				other, x := b.put(by, 3.5, 64, 0.5)
				x.Still, m.pause = true, 0
				b.Hurt(e, Source{Type: b.Damage(mobAttack).Type, By: other}, 1)
				b.pass(4)
				equal(t, name+" strikes back at a "+by, m.mind.target == other.ID, by == "cow")
				b.exit(other, entity.Discarded)
			}
			b.exit(e, entity.Discarded)
		}
		for _, name := range raiderNames {
			e, m := b.put(name, 0.5, 64, 0.5)
			child, _ := b.put("villager", 3.5, 64, 0.5)
			b.SetGrowth(child, -childhood)
			b.pass(30)
			b.SetTarget(e, child, AimByPlugin)
			b.pass(4)
			equal(t, name+" hunts a child", m.mind.target, entity.ID(0))
			b.exit(child, entity.Discarded)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestIllagersInTeams(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		teams := map[entity.ID]string{}
		b.env.Team = func(e *entity.Entity) string { return teams[e.ID] }
		for _, w := range []struct {
			own, other        string
			illager, outsider bool // whether these are spared
		}{{"", "", true, false}, {"a", "", false, false}, {"", "a", false, false}, {"a", "b", false, false}, {"a", "a", true, true}} {
			for _, name := range []string{"pillager", "ravager", "cow"} {
				spared := w.outsider
				if name == "pillager" {
					spared = w.illager
				}
				o, victim := b.put(name, 3.5, 64, 0.5)
				teams[o.ID], victim.Still = w.other, true
				b.SetHealth(o, 10)
				johnny, m := b.loadIllager("vindicator", geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, "Johnny", int8(1))
				teams[johnny.ID] = w.own
				hunted := false
				for i := 0; i < 100 && !hunted; i++ {
					b.pass(1)
					hunted = m.mind.target == o.ID
				}
				equal(t, fmt.Sprintf("Johnny of %q spares a %s of %q", w.own, name, w.other), !hunted, spared)
				b.exit(johnny, entity.Discarded)

				evoker, x := b.put("evoker", 0.5, 64, 0.5)
				teams[evoker.ID], x.Still = w.own, true
				b.growFangs(evoker, geom.Vec3{X: 3.5, Z: 0.5}, 64, 65, 0, 0)
				b.pass(fangsGone + 1)
				equal(t, fmt.Sprintf("fangs of %q spare a %s of %q", w.own, name, w.other), victim.Health == 10, spared)
				b.exit(evoker, entity.Discarded)
				b.exit(o, entity.Discarded)
			}
		}
	})
}

// TestEvokersOfTeamsAndVexes has what the official servers do with the fangs of an evoker.
func TestEvokersOfTeamsAndVexes(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		teams := map[entity.ID]string{}
		b.env.Team = func(e *entity.Entity) string { return teams[e.ID] }
		e, m := b.put("evoker", 0.5, 64, 0.5)
		other, x := b.put("evoker", 0.5, 64, 6.5)
		m.Still, x.Still = true, true
		for _, w := range []struct {
			name, own, others, vex string // teams
			owner                  entity.UUID
			spared                 bool
		}{
			{"its own", "", "", "", e.UUID, true}, {"its own", "a", "", "", e.UUID, true}, {"its own", "a", "", "a", e.UUID, true},
			{"nobody's", "", "", "", entity.UUID{}, false}, {"nobody's", "a", "", "", entity.UUID{}, false}, {"nobody's", "a", "", "a", entity.UUID{}, true},
			{"another one's", "", "", "", other.UUID, true}, {"another one's", "a", "a", "", other.UUID, true},
			{"another one's", "a", "", "", other.UUID, false}, {"another one's", "", "a", "", other.UUID, false},
		} {
			vex, n := b.put("vex", 3.5, 64, 0.5)
			n.Still, n.Nature.(*Vex).Owner = true, w.owner
			teams[e.ID], teams[other.ID], teams[vex.ID] = w.own, w.others, w.vex
			b.growFangs(e, geom.Vec3{X: 3.5, Z: 0.5}, 64, 65, 0, 0)
			b.pass(fangsGone + 1)
			equal(t, fmt.Sprintf("fangs of %q spare %s vex of %q, the other evoker is of %q", w.own, w.name, w.vex, w.others), n.Health == 14, w.spared)
			b.exit(vex, entity.Discarded)
		}
	})
}

// TestVexesOfTeams lets a vex with a team and one without meet a player. Only their own team counts, not that of their owner.
func TestVexesOfTeams(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 4.5, 64, 0.5)
		teams := map[entity.ID]string{p.ID: "a"}
		b.env.Team = func(e *entity.Entity) string { return teams[e.ID] }
		b.env.Join = func(e, of *entity.Entity) { teams[e.ID] = teams[of.ID] }
		e, m := b.put("evoker", 0.5, 64, 6.5)
		m.Still = true
		for _, w := range []struct {
			own   string
			hunts bool
		}{{"", true}, {"a", false}, {"b", true}} {
			teams[e.ID] = w.own
			evokerCallsVexes(b.Entities, e, m.Nature.(*Caster), nil)
			teams[e.ID] = "a"
			hunts := 0
			for range 100 {
				b.SetHealth(p.Entity, 20)
				b.pass(1)
				for _, vex := range b.of("vex") {
					if vex.Logic.(*Mob).mind.target == p.ID {
						hunts++
					}
				}
			}
			equal(t, fmt.Sprintf("vexes of %q hunt a player of a", w.own), hunts > 0, w.hunts)
			equal(t, "vexes", len(b.of("vex")), 3)
			for _, vex := range b.of("vex") {
				equal(t, "team of a vex", teams[vex.ID], w.own)
				b.exit(vex, entity.Discarded)
			}
		}
	})
}

// TestRaidersSeeWhomTheyHunt also has all kinds of zombies. As measured on the official servers, nobody begins to hunt through a wall.
func TestRaidersSeeWhomTheyHunt(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p := b.raidWatcher(8.5, 0.5)
		wall := func(what string) {
			b.blocks.Fill(6, 64, -2, 10, 67, 2, what)
			b.blocks.Fill(7, 64, -1, 9, 66, 1, "air")
		}
		for _, name := range append([]string{"zombie", "husk", "drowned", "zombie_villager", "frostbite"}, raiderNames...) {
			if b.Types.ID(key.MC(name)) == registry.None {
				continue
			}
			for _, other := range []string{"player", "villager", "wandering_trader", "iron_golem"} {
				if other != "player" && name == "witch" {
					continue
				}
				o := p.Entity
				b.Move(o, Place{Level: b.level, Pos: geom.Vec3{X: 8.5, Y: 64, Z: 0.5}})
				if other != "player" {
					b.Move(o, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 12.5}})
					x := (*Mob)(nil)
					o, x = b.put(other, 8.5, 64, 0.5)
					x.Still = true
				} else {
					b.SetMode(p, Survival)
				}
				e, m := b.put(name, 0.5, 64, 0.5)
				ticks := func(n int) (hunts int) {
					for range n {
						b.SetHealth(o, 20)
						b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
						if b.pass(1); m.mind.target == o.ID {
							hunts++
						}
					}
					return hunts
				}
				wall("stone")
				equal(t, name+" finds a "+other+" behind a wall", ticks(100), 0)
				wall("air")
				if ticks(100) == 0 {
					t.Errorf("%s does not find a %s", name, other)
				}
				wall("stone")
				least, most := 55, 65
				switch caster := name == "evoker" || name == "illusioner"; {
				case caster && other == "player":
					least, most = 295, 305
				case caster, other != "player" && other != "iron_golem" && name != "vindicator" && name != "ravager":
					least, most = 400, 400
				}
				if n := ticks(400); n < least || n > most {
					t.Errorf("%s remembers a %s for %d ticks", name, other, n)
				}
				wall("air")
				if b.exit(e, entity.Discarded); other != "player" {
					b.exit(o, entity.Discarded)
				}
				b.SetMode(p, Creative)
			}
		}
	})
}

func TestRaidersCallForHelp(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		for _, name := range raiderNames {
			cow, c := b.put("cow", 4.5, 64, 0.5)
			c.Still = true
			e, _ := b.put(name, 0.5, 64, 0.5)
			all := []*entity.Entity{cow, e}
			var others []*Mob
			for i, kind := range raiderNames {
				o, m := b.put(kind, -4.5, 64, float64(3*i)-6.5)
				all, others = append(all, o), append(others, m)
			}
			o, far := b.put(name, -40.5, 64, 0.5)
			b.pass(10)
			b.Hurt(e, Source{Type: b.Damage(mobAttack).Type, By: cow}, 1)
			b.pass(3)
			for i, m := range others {
				want := entity.ID(0)
				if raiderNames[i] == name && name != "witch" {
					want = cow.ID
				}
				equal(t, raiderNames[i]+" helps a "+name, m.mind.target, want)
			}
			equal(t, "somebody far away helps", far.mind.target, entity.ID(0))
			for _, x := range append(all, o) {
				b.exit(x, entity.Discarded)
			}
		}
		p, x := b.raidWatcher(2.5, 0.5), &raidPicky{}
		e, _ := b.put("pillager", 0.5, 64, 0.5)
		b.put("pillager", -4.5, 64, 0.5)
		b.env.Listener = x
		b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1)
		b.pass(3)
		equal(t, "calls against somebody creative", x.helps, 0)
	})
}

// A call goes out from where the struck one stood when it began to strike back, so somebody eleven blocks above hears it in half of all cases.
func TestCallsForHelpUpwards(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		cow, c := b.put("cow", 4.5, 64, 0.5)
		c.Still = true
		heard := 0
		for wait := range 2 {
			e, _ := b.put("pillager", 0.5, 64, 0.5)
			above, far := b.loadIllager("pillager", geom.Vec3{X: 0.5, Y: 75, Z: 0.5}, "NoGravity", int8(1))
			b.pass(10 + wait)
			equal(t, "height", above.Body.Pos.Y-e.Body.Pos.Y, 11)
			b.Hurt(e, Source{Type: b.Damage(mobAttack).Type, By: cow}, 1)
			b.pass(3)
			if far.mind.target == cow.ID {
				heard++
			}
			b.exit(e, entity.Discarded)
			b.exit(above, entity.Discarded)
		}
		equal(t, "calls that were heard", heard, 1)
	})
}

// Whoever is stuck in a wall is hurt every ten ticks, also when nothing else happens to it.
func TestWallsHurtEveryTenTicks(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		b.blocks.Fill(-1, 64, -1, 1, 67, 1, "stone")
		_, m := b.put("evoker", 0.5, 64, 0.5)
		last, before := 0, m.Health
		for i := range 100 {
			if b.pass(1); m.Health < before {
				if before = m.Health; last > 0 {
					equal(t, "ticks between two losses of health", i-last, 10)
				}
				last = i
			}
		}
		equal(t, "health", m.Health, 24-10)
	})
}

// The same goes for hot floors.
func TestFloorsBurnEveryTenTicks(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		b.blocks.Fill(-1, 63, -1, 1, 63, 1, "magma_block")
		e, m := b.put("evoker", 0.5, 64, 0.5)
		m.SetBase(b.known.speed, 0)
		last, before := 0, m.Health
		for i := range 100 {
			if b.pass(1); m.Health < before {
				if before = m.Health; last > 0 {
					equal(t, "ticks between two losses of health", i-last, 10)
				}
				last = i
			}
		}
		equal(t, "it is hurt", m.Health < 20 && alive(e), true)
	})
}

// raidPicky hears of targets. It refuses those that others ask for, or all of them.
type raidPicky struct {
	Quiet
	helps  int
	refuse bool
}

func (x *raidPicky) Targeting(_ *entity.Entity, to **entity.Entity, why Aim) bool {
	if why == ForOthers {
		x.helps++
		return false
	}
	return *to == nil || !x.refuse
}

func TestRaidersCallAll(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		x := &raidPicky{}
		cow, _ := b.put("cow", 4.5, 64, 0.5)
		cow.Logic.(*Mob).Still = true
		for i, name := range raiderNames {
			e, _ := b.put(name, 0.5, 64, 0.5)
			for j := range 40 {
				_, m := b.put(name, float64(j%8)-8.5, 64, float64(j/8)-2.5)
				m.Still = true
			}
			b.pass(2)
			b.env.Listener, x.helps = x, 0
			b.Hurt(e, Source{Type: b.Damage(mobAttack).Type, By: cow}, 1)
			b.pass(4)
			want := 40
			if i == 0 {
				want = 0 // a witch calls nobody
			}
			equal(t, "calls of a "+name, x.helps, want)
			b.env.Listener = Quiet{}
			for _, o := range b.of(name) {
				b.exit(o, entity.Discarded)
			}
		}
	})
}

func TestIllagersRunFromCreakings(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		for _, name := range raiderNames {
			e, m := b.put(name, 0.5, 64, 0.5)
			o, x := b.put("creaking", 6.5, 64, 0.5)
			x.Still = true
			b.pass(20)
			equal(t, name+" runs", m.mind.feared == o.ID, name != "ravager" && name != "witch")
			if far := math.Hypot(e.Body.Pos.X-6.5, e.Body.Pos.Z-0.5); name == "evoker" && far > 7 {
				equal(t, "pace of an evoker that is far enough", m.mind.pace, 0.6)
			} else if name == "evoker" {
				t.Errorf("it is only %v blocks away", far)
			}
			b.exit(o, entity.Discarded)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestRaidersCheer(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		for _, name := range raiderNames {
			e, _ := b.put(name, 0.5, 64, 0.5)
			b.Enlist(e, 1, 1)
			cries, hops, at := 0, 0, geom.Vec3{}
			for i := range 2000 {
				switch i {
				case 1000:
					b.Cheer(e, true)
				case 1200: // it has come to the end of its way
					RaiderOf(e).Goal = &geom.BlockPos{X: 60, Y: 64}
				case 1210: // and has come to rest
					at = e.Body.Pos
				}
				ground := e.Body.OnGround
				b.audience.near = nil
				b.pass(1)
				for _, m := range b.audience.near {
					if x, ok := m.(*out.Sound); ok && x.Name == key.Key("minecraft:entity."+name+".celebrate") {
						cries++
					}
				}
				if ground && e.Body.Vel.Y > 0.3 {
					hops++
				}
				if i == 999 && (cries > 0 || hops > 0) {
					t.Errorf("%s cheers without a reason", name)
				}
			}
			if way := math.Hypot(e.Body.Pos.X-at.X, e.Body.Pos.Z-at.Z); way > 0.01 {
				t.Errorf("%s walks %v blocks while it cheers", name, way)
			}
			equal(t, name+" cries out", cries > 0, name != "illusioner")
			equal(t, name+" jumps", hops > 0, name == "witch" || name == "pillager" || name == "ravager")
			b.exit(e, entity.Discarded)
		}
	})
}

func TestRaidersStayForTheirRaid(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p := b.raidWatcher(0.5, 0.5)
		far, near := geom.Vec3{X: 100.5, Y: 64, Z: 100.5}, geom.Vec3{X: 40.5, Y: 64, Z: 0.5}
		e, _ := b.put("vindicator", far.X, far.Y, far.Z)
		b.Enlist(e, 1, 1)
		b.pass(20)
		equal(t, "is there while its raid goes on", alive(e), true)
		b.Enlist(e, 0, 0)
		b.pass(20)
		equal(t, "is there after its raid", alive(e), true)
		c := b.Save(e)
		stays, _ := c.Bool("PersistenceRequired")
		equal(t, "stays for ever", stays, false)
		b.exit(e, entity.Unloaded)
		e, err := b.Load(c)
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Enter(e, b.level); err != nil {
			t.Fatal(err)
		}
		b.pass(20)
		equal(t, "is there after its raid when its land is loaded again", alive(e), false)

		e, _ = b.put("vindicator", far.X, far.Y, far.Z)
		b.Enlist(e, 1, 1)
		b.Unlist(e)
		b.pass(20)
		equal(t, "is there after it has left its raid", alive(e), false)

		for _, beyond := range []int32{0, 32} {
			set := b.rooms[0].set
			set.Dozes[Raiders].Beyond = beyond
			b.rooms[0].settle(b.Entities, set)
			var patrol []*entity.Entity
			for i := range 10 {
				e, m := b.put("pillager", near.X, near.Y, near.Z+float64(i))
				RaiderOf(e).Patrols, m.mind.idle = true, 5000
				patrol = append(patrol, e)
			}
			for range 1500 {
				for _, e := range patrol {
					if beyond == 0 && alive(e) {
						b.Move(e, Place{Level: b.level, Pos: near})
					}
				}
				b.pass(1)
			}
			equal(t, fmt.Sprintf("members of a patrol after a while, resting beyond %d", beyond), len(b.of("pillager")), len(patrol))
			for _, e := range b.of("pillager") {
				b.exit(e, entity.Discarded)
			}
		}
		b.exit(p.Entity, entity.Discarded)
	})
}

// ofRaid puts a raider of a raid without a captain somewhere.
func (b *lab) ofRaid(name string, x, z float64) (*entity.Entity, *Raider) {
	e, _ := b.put(name, x, 64, z)
	b.Enlist(e, 1, 1)
	return e, RaiderOf(e)
}

func TestRaidersFetchTheBanner(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, -30.5)
		b.rules.off["minecraft:mob_griefing"] = true // which does not matter
		banner := b.OminousBanner()
		for name, want := range map[string]struct {
			runs  float64
			takes bool
		}{"pillager": {29, true}, "evoker": {10, true}, "illusioner": {16, true}, "vindicator": {11, true}, "witch": {}, "ravager": {}} {
			var all []*entity.Entity
			drop := func(x, z float64, st item.Stack) *entity.Entity {
				o := b.DropItem(b.level, geom.Vec3{X: x, Y: 64, Z: z}, geom.Vec3{}, st, 0)
				all = append(all, o)
				return o
			}
			e, x := b.ofRaid(name, 0.5, 0.5)
			x.Led = true
			plain := drop(1, 0.5, b.stack("white_banner", 1))
			o := drop(1, 1, banner)
			b.pass(60)
			equal(t, name+" leads beside a captain", x.Leads || !alive(o), false)
			b.exit(e, entity.Discarded)

			e, x = b.ofRaid(name, 0.5, 0.5)
			b.pass(60)
			equal(t, name+" becomes a captain", x.Leads && x.Patrols && x.Led && !alive(o), want.takes)
			if m := e.Logic.(*Mob); want.takes {
				chances, _ := e.Extra.Compound("drop_chances")
				if m.Stays || !item.Same(m.Gear[Head], banner) || decimal(chances, "head", 0) != float64(alwaysDropped) {
					t.Errorf("a %s with a banner: %+v, %v", name, m.Gear, nbt.Format(e.Extra))
				}
			}
			equal(t, "a plain banner is there", alive(plain), true)
			b.exit(e, entity.Discarded)

			e, x = b.ofRaid(name, 0.5, 0.5)
			if alive(o) {
				b.exit(o, entity.Discarded)
			}
			drop(max(want.runs, 10)+0.5, 0.5, banner)
			b.pass(200)
			equal(t, name+" runs to a banner", x.Leads, want.runs > 0)
			b.exit(e, entity.Discarded)
			for _, o := range all {
				if alive(o) {
					b.exit(o, entity.Discarded)
				}
			}
		}
	})
}

// closedDoors keeps beings from opening doors.
type closedDoors struct{ Quiet }

func (closedDoors) Changing(_ *entity.Entity, _ geom.BlockPos, to registry.State) bool {
	return to == 0
}

func TestAloneRaiders(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		e, m := b.put("pillager", 40.5, 64, 0.5)
		b.join("Anna", 0.5, 64, 0.5)
		m.Still = true // it counts two ticks for three of those with a will
		b.pass(900)
		equal(t, "ticks alone", Alone(e), 600)
		b.pass(watchEvery)
		equal(t, "ticks alone, with the one that is not over", Alone(e), 603)
		m.Stays, m.mind.idle = true, 0
		b.pass(60)
		equal(t, "ticks alone of one that never vanishes", Alone(e), map[bool]int32{true: 40}[b.data.Version.Data >= staysRest])
		m.Still = false
		m.SetBase(b.known.speed, 0)
		b.pass(60)
		equal(t, "ticks alone with a will", Alone(e), map[bool]int32{true: 100}[b.data.Version.Data >= staysRest])
	})
}

func TestRaidersTellTheirState(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		for _, name := range raiderNames {
			e, m := b.put(name, 0.5, 64, 0.5)
			for _, field := range []string{"Wave", "CanJoinRaid", "PatrolLeader", "Patrolling"} {
				equal(t, name+" saves "+field, b.Save(e).Has(field), true)
			}
			slot := b.Types.Of(e.Type, "Raider", "IS_CELEBRATING")
			b.Cheer(e, false)
			equal(t, name+" tells that it does not cheer", e.Meta[slot], any(nil))
			b.Cheer(e, true)
			equal(t, name+" cheers", e.Meta[slot], any(true))
			m.Still = true
			b.Cheer(e, true)
			equal(t, name+" cheers without a will", e.Meta[slot], any(false))
			b.exit(e, entity.Discarded)
		}
	})
}

func TestVindicatorsHitDoors(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.place(4, 64, -30, 4, 68, 30, "stone")
		door := func() {
			b.place(4, 64, 0, 4, 64, 0, "oak_door[facing=west,half=lower]")
			b.place(4, 65, 0, 4, 65, 0, "oak_door[facing=west,half=upper]")
		}
		b.raidWatcher(0.5, 0.5)
		stages := func() (list []int8) {
			for _, m := range b.audience.near {
				if x, ok := m.(*out.BreakProgress); ok && x.Pos == (geom.BlockPos{X: 4, Y: 65}) {
					list = append(list, x.Stage)
				}
			}
			return list
		}
		// opens lets a vindicator go to the door so many times and counts how often it hits it.
		opens := func(times int, raid bool) (hits int) {
			for range times {
				door()
				b.audience.near = nil
				e, _ := b.put("vindicator", 6.5, 64, 0.5)
				if b.Enlist(e, int32(switched(raid)), 1); raid {
					RaiderOf(e).Goal = &geom.BlockPos{X: -20, Y: 64}
				}
				for range 60 {
					if b.pass(1); e.Body.Pos.X < 4 {
						break
					}
				}
				if len(stages()) > 0 {
					hits++
					if got := stages(); !slices.Equal(got, []int8{0, -1}) {
						t.Fatalf("a door that opens is seen with %v", got)
					}
				}
				b.exit(e, entity.Discarded)
			}
			return hits
		}
		b.rules.difficulty = normal
		if n := opens(400, true); n < 15 || n > 80 {
			t.Errorf("%d of 400 doors are hit", n)
		}
		b.rules.difficulty = easy
		equal(t, "hits in an easy world", opens(200, true), 0)
		b.rules.difficulty = hard
		b.rules.off["minecraft:mob_griefing"] = true
		equal(t, "hits where mobs break nothing", opens(200, true), 0)
		b.rules.off["minecraft:mob_griefing"] = false
		b.env.Listener = closedDoors{}
		equal(t, "hits without a raid", opens(50, false), 0)
		for try := 0; ; try++ {
			if try == 40 {
				t.Fatal("no door breaks")
			}
			door()
			b.audience.near = nil
			e, _ := b.ofRaid("vindicator", 6.5, 0.5)
			RaiderOf(e).Goal = &geom.BlockPos{X: -20, Y: 64}
			b.pass(40)
			if len(stages()) == 0 {
				b.exit(e, entity.Discarded)
				continue
			}
			b.until("the door breaks", doorBreaks+40, func() bool { s, _ := b.level.Blocks.Get(geom.BlockPos{X: 4, Y: 65}); return s == 0 })
			low, _ := b.level.Blocks.Get(geom.BlockPos{X: 4, Y: 64})
			equal(t, "the lower half", low, 0)
			b.pass(3)
			equal(t, "cracks", slices.Equal(stages(), []int8{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, -1}), true)
			equal(t, "knocks", b.happened("SOUND_ZOMBIE_WOODEN_DOOR") > 0, true)
			equal(t, "it falls", b.happened("SOUND_ZOMBIE_DOOR_CRASH"), 1)
			break
		}
	})
}

func (b *lab) happened(name string) (n int) {
	for _, m := range b.audience.near {
		if x, ok := m.(*out.WorldEvent); ok && x.Code == b.data.LevelEvents[name] {
			n++
		}
	}
	return n
}

func TestRecruits(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		axe := b.with(b.stack("iron_axe", 1), "minecraft:unbreakable", nbt.NewCompound())
		for name, usual := range map[string]string{"pillager": "minecraft:crossbow", "vindicator": "minecraft:iron_axe", "evoker": "", "witch": "", "ravager": ""} {
			for _, leads := range []bool{false, true} {
				at := geom.Vec3{X: 0.5, Y: 64, Z: 0.5}
				e := b.Recruit(b.level, b.Types.ID(key.MC(name)), at, Recruit{Raid: 3, Wave: 2, Leads: leads})
				x, m := RaiderOf(e), e.Logic.(*Mob)
				equal(t, name+" is told", *x, Raider{Raid: 3, Wave: 2, Joins: true, Leads: leads, Patrols: leads, held: x.held})
				if usual != "" {
					equal(t, name+" has", b.data.Reg[itemTypes].Key(m.Gear[MainHand].Item), key.Key(usual))
				}
				equal(t, name+" wears the banner", item.Same(m.Gear[Head], b.OminousBanner()), leads)
				equal(t, name+" stays for ever", m.Stays, false)
				b.exit(e, entity.Discarded)
			}
		}
		e := b.Recruit(b.level, b.Types.ID("minecraft:pillager"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Recruit{Raid: 3, Wave: 2, Arm: axe})
		equal(t, "a weapon of its own", item.Same(e.Logic.(*Mob).Gear[MainHand], axe), true)
		b.exit(e, entity.Discarded)
		if e := b.Recruit(b.level, b.Types.ID("minecraft:cow"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Recruit{Raid: 1}); e != nil {
			t.Errorf("a cow in a raid")
		}
	})
}

// --- patrols ------------------------------------------------------------------------------------------------------------

func TestPatrolsMarch(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 0.5)
		captain, _ := b.put("pillager", -30.5, 64, 0.5)
		b.patrols(captain, true, &geom.BlockPos{X: 20, Y: 64})
		var others []*entity.Entity
		names := raiderNames[1:] // a witch is too slow to keep up
		for i, name := range names {
			e, _ := b.put(name, -34.5, 64, float64(2*i)-5.5)
			others = append(others, e)
		}
		goal := RaiderOf(captain).Goal
		b.pass(patrolPause - 2)
		equal(t, "way before they set off", captain.Body.Pos.X < -20, true)
		b.until("all walk", 40, func() bool {
			return captain.Logic.(*Mob).mind.pace == patrolLeads && others[0].Logic.(*Mob).mind.pace == patrolFollows
		})
		equal(t, "pace of the captain", captain.Logic.(*Mob).mind.pace, patrolLeads)
		equal(t, "pace of the others", others[0].Logic.(*Mob).mind.pace, patrolFollows)
		b.until("the captain is there", 3000, func() bool { return math.Hypot(captain.Body.Pos.X-20.5, captain.Body.Pos.Z-0.5) < patrolNear })
		for i, e := range others {
			if x := RaiderOf(e); !x.Patrols || e.Body.Pos.X < -20 {
				t.Errorf("%s stays behind at %v: %+v", names[i], e.Body.Pos, *x)
			}
		}
		b.until("it has another goal", 200, func() bool { return RaiderOf(captain).Goal != goal })
		if to := RaiderOf(captain).Goal; math.Abs(float64(to.X)-captain.Body.Pos.X) > patrolFar+2 || math.Abs(float64(to.Z)-captain.Body.Pos.Z) > patrolFar+2 {
			t.Errorf("the next goal is %v", *to)
		}
		for _, e := range others {
			b.exit(e, entity.Discarded)
		}
		b.pass(300)
		equal(t, "patrols alone", RaiderOf(captain).Patrols, false)
		equal(t, "still a captain", RaiderOf(captain).Leads, true)
	})
}

// TestPatrolsStayTogether follows patrols over a long way.
func TestPatrolsStayTogether(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.blocks.Radius = 24
		b.blocks.Fill(-60, 63, -30, 300, 63, 100, "grass_block")
		p := b.raidWatcher(-39.5, 0.5)
		captain, _ := b.put("pillager", -40.5, 64, 0.5)
		all := []*entity.Entity{captain}
		for i := range 3 {
			e, _ := b.put("pillager", float64(i)-44.5, 64, float64(2*i)-1.5)
			all = append(all, e)
		}
		b.patrols(captain, true, &geom.BlockPos{X: 280, Y: 64})
		for range 1600 {
			b.pass(1)
			b.Move(p.Entity, Place{Level: b.level, Pos: plus(captain.Body.Pos, geom.Vec3{Y: 8})})
			if !RaiderOf(captain).Patrols {
				t.Fatalf("the captain gives up at %v, the others are at %v, %v and %v", captain.Body.Pos, all[1].Body.Pos, all[2].Body.Pos, all[3].Body.Pos)
			}
		}
		for _, e := range all {
			if !RaiderOf(e).Patrols || e.Body.Pos.X < 40 || flat(e, captain) > patrolCompany {
				t.Errorf("one of them is at %v, the captain at %v", e.Body.Pos, captain.Body.Pos)
			}
		}
	})
}

// A captain walks in a bow, tells the others each of its steps, and waits for nobody.
func TestPatrolsWalkInABow(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 0.5)
		captain, _ := b.put("pillager", 0.5, 64, 0.5)
		goal := geom.BlockPos{X: 100, Y: 64}
		b.patrols(captain, true, &goal)
		mate, n := b.put("pillager", -12.5, 64, 3.5)
		n.Still = true
		b.pass(patrolPause - 4)
		var from geom.Vec3
		x := RaiderOf(mate)
		b.until("it takes a step", 200, func() bool { from = captain.Body.Pos; b.pass(1); return x.Goal != nil })
		far := math.Hypot(float64(x.Goal.X)+0.5-from.X, float64(x.Goal.Z)+0.5-from.Z)
		if far < 9.2 || far > 10.8 {
			t.Errorf("the step is %v blocks long", far)
		}
		turn := math.Atan2(float64(x.Goal.Z)+0.5-from.Z, float64(x.Goal.X)+0.5-from.X) - math.Atan2(0.5-from.Z, 100.5-from.X)
		if turn *= 180 / math.Pi; turn < 12 || turn > 22 {
			t.Errorf("the step leads %v degrees to the right", turn)
		}
		equal(t, "is told to patrol", x.Patrols, true)
		equal(t, "goal of the captain", *RaiderOf(captain).Goal, goal)
		b.until("it goes on alone", 100, func() bool { return math.Hypot(captain.Body.Pos.X-from.X, captain.Body.Pos.Z-from.Z) > 6 })
	})
}

func TestPatrolsLoadedInParts(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 0.5)
		for _, later := range []int{0, 2} {
			goal := []int32{400, 64, 0}
			captain, _ := b.loadIllager("pillager", geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, "Patrolling", int8(1), "PatrolLeader", int8(1), "patrol_target", goal)
			b.pass(later)
			mate, _ := b.loadIllager("pillager", geom.Vec3{X: -1.5, Y: 64, Z: 0.5}, "Patrolling", int8(1), "patrol_target", goal)
			b.pass(150)
			equal(t, fmt.Sprintf("goes on when the other one comes %d ticks later", later), RaiderOf(captain).Patrols, later == 0)
			equal(t, "goes on as the second", RaiderOf(mate).Patrols, true)
			b.exit(captain, entity.Discarded)
			b.exit(mate, entity.Discarded)
		}
	})
}

func TestPatrolsGetPastWalls(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 0.5)
		b.blocks.Fill(0, 64, -4, 1, 70, 4, "stone")
		e, m := b.put("pillager", -9.5, 64, 0.5) // the first step leads into the wall
		b.put("pillager", -10.5, 64, 2.5)
		b.patrols(e, true, &geom.BlockPos{X: 40, Y: 64})
		b.until("it is behind the wall", 400, func() bool {
			if m.mind.calm > 0 {
				t.Fatalf("it waits at %v", e.Body.Pos)
			}
			return e.Body.Pos.X > 5
		})
	})
}

func TestPatrolsStray(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 0.5)
		b.blocks.Fill(-20, 64, -7, -6, 70, 5, "stone") // a pen without a way out
		b.blocks.Fill(-19, 64, -6, -7, 70, 4, "air")
		e, m := b.put("pillager", -7.5, 64, 0.5)
		b.put("pillager", -9.5, 64, 2.5)
		b.patrols(e, true, &geom.BlockPos{X: 40, Y: 64})
		e.Age = patrolPause
		b.until("it waits", 200, func() bool { return m.mind.calm > 0 })
		at := e.Body.Pos
		b.pass(150)
		if d := math.Hypot(e.Body.Pos.X-at.X, e.Body.Pos.Z-at.Z); d < 1 || d > 2*patrolStray {
			t.Errorf("it is %v blocks away", d)
		}
		equal(t, "still waits", m.mind.calm > 0, true)
	})
}

func TestPatrolsWithRiders(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 0.5)
		e, _ := b.put("ravager", -20.5, 64, 0.5)
		o, n := b.put("pillager", -20.5, 66, 0.5)
		b.put("pillager", -22.5, 64, 2.5)
		equal(t, "rides", b.Seat(o, e), true)
		goal := &geom.BlockPos{X: 40, Y: 64}
		b.patrols(e, true, goal)
		b.patrols(o, false, goal)
		for range patrolPause + 200 {
			b.pass(1)
			for _, m := range []*Mob{e.Logic.(*Mob), n} {
				if m.mind.pace == patrolLeads || m.mind.pace == patrolFollows {
					t.Fatalf("a ravager with a rider marches or its rider does")
				}
			}
		}
		b.Enlist(e, 1, 1)
		b.Enlist(o, 1, 1)
		at := e.Body.Pos.X
		b.until("they go to their raid", 200, func() bool { return n.mind.pace == patrolRaids && e.Body.Pos.X > at+5 })
	})
}

func TestCastersOfAPatrolSeek(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		for _, name := range []string{"evoker", "illusioner"} {
			for _, other := range []string{"villager", "iron_golem", "player"} {
				for _, patrols := range []bool{false, true} {
					e, m := b.put(name, 0.5, 64, 0.5)
					mate, n := b.put("ravager", -4.5, 64, 0.5)
					n.Still = true
					if patrols {
						b.patrols(e, false, nil)
						b.patrols(mate, false, nil)
					}
					p := b.raidWatcher(8.5, 0.5)
					if other == "player" {
						b.SetMode(p, Survival)
					} else {
						_, x := b.put(other, 8.5, 64, 0.5)
						x.Still = true
					}
					found := false
					for range 100 {
						b.pass(1)
						found = found || m.mind.target != 0
					}
					equal(t, fmt.Sprintf("%s finds a %s, in a patrol: %v", name, other, patrols), found, true)
					b.Leave(p)
					for _, o := range b.all() {
						b.exit(o, entity.Discarded)
					}
				}
			}
		}
	})
}

func TestRaidersGoToTheVillage(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 0.5)
		for i, name := range raiderNames {
			e, _ := b.put(name, -30.5, 64, float64(4*i)-10)
			b.Enlist(e, 1, 1)
			RaiderOf(e).Goal = &geom.BlockPos{X: 0, Y: 64, Z: int32(4*i) - 10}
			b.until(name+" is there", 2000, func() bool { return e.Body.Pos.X > -patrolNear })
			b.exit(e, entity.Discarded)
		}
	})
}

func TestPatrolsHoldTheirGround(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, name := range []string{"pillager", "vindicator"} {
			for _, w := range []struct {
				far     float64
				hit     bool
				attacks bool
				by      key.Key
			}{{12, false, false, ""}, {9, false, true, ""}, {12, true, true, playerAttack}, {12, true, false, mobAttack}} {
				e, m := b.put(name, 0.5+w.far, 64, 0.5)
				if name == "pillager" {
					b.rearm(e, m, MainHand, b.stack("crossbow", 1))
				} else {
					b.illagerSight(e, 32)
				}
				mate, x := b.put("ravager", 5.5+w.far, 64, 0.5)
				x.Still = true
				b.patrols(e, true, &geom.BlockPos{X: 400, Y: 64})
				b.SetTarget(e, p.Entity, AimByPlugin)
				if w.hit {
					b.Hurt(e, Source{Type: b.Damage(w.by).Type, By: p.Entity}, 1)
					if e.Body.Vel = (geom.Vec3{}); w.by != playerAttack {
						m.slayer = entity.UUID{}
					}
				}
				at, attacks := e.Body.Pos, false
				for range 160 {
					b.SetHealth(p.Entity, 20)
					b.pass(1)
					attacks = attacks || p.Health < 20 || len(b.of("arrow")) > 0
				}
				equal(t, name+" attacks", attacks, w.attacks)
				if !w.attacks {
					equal(t, name+" keeps its place", e.Body.Pos, at)
				}
				b.exit(e, entity.Discarded)
				b.exit(mate, entity.Discarded)
				for _, a := range b.of("arrow") {
					b.exit(a, entity.Discarded)
				}
			}
		}
	})
}

// illagerSight changes how far a being sees.
func (b *lab) illagerSight(e *entity.Entity, sight float64) {
	e.Logic.(*Mob).Attributes.SetBase(b.known.followRange, sight)
}

func TestPatrolsAttackTogether(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 40.5)
		row := []struct {
			name string
			x    float64
		}{{"vindicator", 0.5}, {"vindicator", 7.5}, {"vindicator", 14.5}, {"vindicator", 24.5}}
		for _, march := range []bool{true, false} {
			golem, x := b.put("iron_golem", -13.5, 64, 0.5)
			x.Still = true
			goes := func(n int) (list [4]bool) {
				var them [4]*entity.Entity
				for i, w := range row {
					e, m := b.put(w.name, w.x, 64, 0.5)
					b.illagerSight(e, 64)
					RaiderOf(e).Patrols = march || i > 0
					b.SetTarget(e, golem, AimByPlugin)
					m.Attributes.SetBase(b.known.speed, 0.1)
					them[i] = e
				}
				b.pass(10)
				for i, e := range them {
					equal(t, "goes at first", e.Body.Pos.X != row[i].x && RaiderOf(e).Patrols, false)
				}
				b.Move(golem, Place{Level: b.level, Pos: geom.Vec3{X: -7.5, Y: 64, Z: 0.5}})
				b.pass(1)
				b.Move(golem, Place{Level: b.level, Pos: geom.Vec3{X: -13.5, Y: 64, Z: 0.5}})
				b.pass(n)
				for i, e := range them {
					list[i] = e.Body.Pos.X < row[i].x
					b.exit(e, entity.Discarded)
				}
				return list
			}
			equal(t, fmt.Sprintf("who attacks, the first one marches: %v", march), goes(20), [4]bool{true, march, march, false})
			b.exit(golem, entity.Discarded)
		}
	})
}

func TestPatrolsAlert(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		for _, name := range raiderNames {
			for _, w := range []struct{ leads, patrols bool }{{false, false}, {true, false}, {false, true}, {true, true}} {
				cow, _ := b.put("cow", 0.5, 64, 6.5)
				pig, _ := b.put("pig", -6.5, 64, 6.5)
				e, m := b.put(name, 0.5, 64, 0.5)
				witch, x := b.put("witch", -6.5, 64, 0.5)
				apart, y := b.put("witch", -9.5, 64, 0.5)
				all := []*entity.Entity{cow, pig, e, witch, apart}
				for _, o := range all {
					o.Logic.(*Mob).Still = o != e
				}
				RaiderOf(e).Leads, RaiderOf(e).Patrols = w.leads, w.patrols
				m.Attributes.SetBase(b.known.speed, 0)
				x.mind.target, y.mind.target = pig.ID, pig.ID
				b.Hurt(e, Source{Type: b.Damage(mobAttack).Type, By: cow}, 1)
				b.pass(3)
				told := map[bool]entity.ID{false: pig.ID, true: cow.ID}[w.patrols && (name == "pillager" || name == "vindicator")]
				equal(t, fmt.Sprintf("a witch beside a %s %+v hunts whom it hunts", name, w), x.mind.target, told)
				equal(t, "a witch farther away hunts the same as before", y.mind.target, pig.ID)
				for _, o := range all {
					b.exit(o, entity.Discarded)
				}
			}
		}
	})
}

func TestPatrolsOfJohnny(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		for _, name := range []string{"witch", "ravager"} {
			johnny, _ := b.loadIllager("vindicator", geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, "Johnny", int8(1), "Patrolling", int8(1), "PatrolLeader", int8(1))
			mate, m := b.put("pillager", 0.5, 64, 3.5)
			b.rearm(mate, m, MainHand, b.stack("crossbow", 1))
			victim, x := b.put(name, 6.5, 64, 0.5)
			x.Still = true
			b.SetHealth(victim, 20)
			b.until("a pillager loads its crossbow against a "+name, 100, func() bool {
				b.SetHealth(victim, 20)
				return m.mind.target == victim.ID && mate.Flag(b.known.living, usesItem)
			})
			for _, o := range []*entity.Entity{johnny, mate, victim} {
				b.exit(o, entity.Discarded)
			}
		}
	})
}

// --- witches ------------------------------------------------------------------------------------------------------------

func (b *lab) witchBottle(st item.Stack) string {
	if st.Count <= 0 {
		return ""
	}
	c, _ := b.part(st, potionPart).(*nbt.Compound)
	name, _ := c.String("potion")
	return name
}

func TestWitchDrinks(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, w := range []struct {
			potion  string
			prepare func(e *entity.Entity)
			after   func(m *Mob) bool
		}{
			{"minecraft:water_breathing", func(*entity.Entity) { b.blocks.Fill(10, 64, 0, 14, 67, 4, "water") }, func(m *Mob) bool { return m.Effect(b.known.gills) > 0 }},
			{"minecraft:fire_resistance", func(e *entity.Entity) { b.Ignite(e, 400) }, func(m *Mob) bool { return m.Effect(b.known.fireproof) > 0 }},
			{"minecraft:healing", func(e *entity.Entity) { b.SetHealth(e, 12) }, func(m *Mob) bool { return m.Health > 12 }},
			{"minecraft:swiftness", func(e *entity.Entity) { b.SetTarget(e, p.Entity, AimByPlugin) }, func(m *Mob) bool { return m.Effect(b.effect("speed")) > 0 }},
		} {
			b.SetMode(p, Creative)
			if w.potion == "minecraft:swiftness" {
				b.SetMode(p, Survival)
			}
			e, m := b.put("witch", 12.5, 64, 2.5)
			flag := b.Types.Of(e.Type, "Witch", "DATA_USING_ITEM")
			usual := m.Value(b.known.speed)
			w.prepare(e)
			b.until("it drinks "+w.potion, 600, func() bool { return b.witchBottle(m.Gear[MainHand]) == w.potion })
			equal(t, "shown to drink", e.Meta[flag], any(true))
			near(t, "pace with a bottle", m.Value(b.known.speed), max(usual-0.25, 0))
			equal(t, "ticks to drink", b.until("it has drunk", 40, func() bool { return m.Gear[MainHand].Count == 0 }), 33)
			equal(t, "feels "+w.potion, w.after(m), true)
			equal(t, "still shown to drink", e.Meta[flag], any(false))
			equal(t, "still slow", m.modified(b.known.speed, witchDrinking), false)
			b.exit(e, entity.Discarded)
			b.blocks.Fill(10, 64, 0, 14, 67, 4, "air")
		}
	})
}

// TestWitchesAndRefusals has a listener that lets a witch hunt nobody, which cuts off what it has planned in that tick.
func TestWitchesAndRefusals(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.join("Anna", 8.5, 64, 0.5)
		b.env.Listener = &raidPicky{refuse: true}
		e, m := b.put("witch", 0.5, 64, 0.5)
		x, bottles, since := m.Nature.(*Witch), 0, 0
		m.Stays = true
		for range 3000 {
			b.SetHealth(e, 15)
			b.pass(1)
			if m.Gear[MainHand].Count == 0 {
				since = 0
			} else if since++; since == 1 {
				bottles++
			}
			if since > witchGulp+4 || x.drinks > 0 != (since > 0) || m.modified(b.known.speed, witchDrinking) != (since > 0) {
				t.Fatalf("it has a bottle for %d ticks and drinks for %d more", since, x.drinks)
			}
		}
		if bottles < 30 {
			t.Errorf("only %d bottles", bottles)
		}
	})
}

func TestWitchRemembersFire(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		for _, w := range []struct {
			waits  int
			source key.Key
			drinks bool
		}{{0, onFire, true}, {witchBurnt + 1, onFire, false}, {0, mobAttack, false}} {
			for range 5 {
				e, m := b.put("witch", 0.5, 64, 0.5)
				b.Hurt(e, b.Damage(w.source), 1)
				m.Nature.(*Witch).drinks = int32(w.waits)
				b.SetHealth(e, 26)
				if b.pass(w.waits); w.waits > 0 {
					witchSwallows(b.Entities, e, m, &deed{})
				}
				b.pass(witchBurnt - 1)
				equal(t, "drinks after "+string(w.source), b.witchBottle(m.Gear[MainHand]) == "minecraft:fire_resistance" || m.Effect(b.known.fireproof) > 0, w.drinks)
				b.exit(e, entity.Discarded)
			}
		}
	})
}

func TestWitchPotions(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		for _, w := range []struct {
			far    float64
			health float32
			has    string
			want   []key.Key
		}{
			{8, 20, "", []key.Key{"minecraft:slowness"}}, {7.9, 20, "", []key.Key{"minecraft:poison"}}, {9, 20, "slowness", []key.Key{"minecraft:poison"}},
			{5, 8, "", []key.Key{"minecraft:poison"}}, {5, 7.5, "", []key.Key{"minecraft:harming"}}, {5, 20, "poison", []key.Key{"minecraft:harming"}},
			{2.9, 7, "", []key.Key{"minecraft:weakness", "minecraft:harming"}}, {3, 7, "", []key.Key{"minecraft:harming"}}, {2, 7, "weakness", []key.Key{"minecraft:harming"}},
		} {
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			if w.has != "" {
				b.afflict(p.Entity, w.has, 0, 400)
			}
			b.SetHealth(p.Entity, w.health)
			got := map[key.Key]int{}
			for range 400 {
				got[b.witchBane(p.Entity, w.far)]++
			}
			equal(t, "kinds of potions", len(got), len(w.want))
			equal(t, "potions of "+string(w.want[0])+" at some distance", got[w.want[0]] > 0, true)
			if n := got["minecraft:weakness"]; n > 0 && (n < 60 || n > 140) {
				t.Errorf("%d of 400 are of weakness", n)
			}
			b.Leave(p)
		}
	})
}

func TestWitchThrows(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 6.5, 64, 0.5)
		e, m := b.put("witch", 0.5, 64, 0.5)
		x := m.Nature.(*Witch)
		x.drinks = 1000
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.pass(200)
		equal(t, "potions while it drinks", len(b.of("splash_potion")), 0)
		x.drinks = 0
		if n := b.until("it throws", 65, func() bool { return len(b.of("splash_potion")) > 0 }); n < 35 || n > 45 { // the third one was lost after 180 ticks
			t.Errorf("it throws %d ticks after it has drunk", n)
		}
		thrown := e.Age
		b.until("it hits", 100, func() bool { return p.Health < 20 || len(p.Effects()) > 0 })
		b.until("the potion is gone", 40, func() bool { return len(b.of("splash_potion")) == 0 })
		b.until("it throws again", 100, func() bool { return len(b.of("splash_potion")) > 0 })
		if pause := e.Age - thrown; pause < witchReload-2 || pause > witchReload+2 {
			t.Errorf("it throws again after %d ticks", pause)
		}
		b.exit(e, entity.Discarded)

		// Since 26.1 they throw softly at somebody close, so that they hit.
		for _, far := range []float64{0.9, 2, 2.5, 6} {
			e, m = b.put("witch", 6.5-far, 64, 0.5)
			sum := 0.0
			const throws = 100
			for range throws {
				witchHurls(b.Entities, e, m, &deed{other: p.ID})
				bottle := b.of("splash_potion")[0]
				v := bottle.Body.Vel
				sum += math.Sqrt(v.X*v.X + v.Y*v.Y + v.Z*v.Z)
				b.exit(bottle, entity.Discarded)
			}
			want := 0.75
			if far < 2.2 && !strings.HasSuffix(t.Name(), "1.21.11") {
				want = 0.45
			}
			if v := sum / throws; math.Abs(v-want) > 0.03 {
				t.Errorf("a potion for somebody %v blocks away flies %v blocks per tick, want %v", far, v, want)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// A witch who cannot come closer throws from farther away, too.
func TestWitchThrowsFar(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 12.5, 64, 0.5)
		e, m := b.put("witch", 0.5, 64, 0.5)
		m.SetBase(b.known.speed, 0)
		b.SetTarget(e, p.Entity, AimByPlugin)
		if n := b.until("it throws", 80, func() bool { return len(b.of("splash_potion")) > 0 }); n < 59 || n > 64 {
			t.Errorf("it throws after %d ticks", n)
		}
	})
}

// Her own potions of harming do not hurt a witch, but throw her back.
func TestWitchesThrowThemselves(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		e, m := b.put("witch", 0.5, 64, 0.5)
		m.Still = false
		b.pass(5)
		b.audience.near = nil
		bottle := b.Shoot(b.level, Shot{Kind: b.Types.ID(splashPotion), By: e, Item: b.witchBrew(splashPotion, "minecraft:harming"), At: geom.Vec3{X: 2, Y: 64.5, Z: 0.5}, Way: geom.Vec3{Y: -1}, Force: 0.5})
		health := m.Health
		b.until("it breaks", 10, func() bool { return b.of("splash_potion") == nil || !alive(bottle) })
		b.pass(1)
		equal(t, "health", m.Health, health)
		equal(t, "is thrown", e.Body.Vel.X < -0.1 && e.Body.Vel.Y > 0.1, true)
		cries := 0
		for _, x := range b.audience.near {
			if s, ok := x.(*out.Sound); ok && s.Name == "minecraft:entity.witch.hurt" {
				cries++
			}
		}
		equal(t, "cries", cries, 1)
	})
}

// wetting remembers how much of a potion reaches everybody.
type wetting struct {
	Quiet
	wet []Splash
}

func (x *wetting) Splashing(_ *entity.Entity, wet []Splash) bool {
	x.wet = append(x.wet[:0], wet...)
	return true
}

// TestPotionsAsMeasured has where potions of witches broke next to a player on the official server, and how much of the time he got.
func TestPotionsAsMeasured(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		x := &wetting{}
		b.env.Listener = x
		for _, w := range [][3]float64{
			{-0.77, 0.93, 0.947}, {-0.67, 0.27, 0.999}, {-1.48, 0.39, 0.803}, {-2.62, -0.67, 0.517}, {-2.74, -0.31, 0.48}, {-3.02, -0.55, 0.417}, {-3.25, 0.33, 0.357}, {-3.36, 0.87, 0.341},
		} {
			bottle := b.Shoot(b.level, Shot{Kind: b.Types.ID(splashPotion), Item: b.witchBrew(splashPotion, "minecraft:poison"), At: plus(p.Body.Pos, geom.Vec3{X: w[0], Z: w[1]}), Way: geom.Vec3{Y: -1}, Force: 0.1})
			bottle.Age = 12
			splashes(b.Entities, bottle, bottle.Logic.(*Projectile), nil)
			b.exit(bottle, entity.Discarded)
			if len(x.wet) != 1 || math.Abs(x.wet[0].Share-w[2]) > 0.02 {
				t.Errorf("a potion %v away: %v", w, x.wet)
			}
		}
	})
}

func TestWitchHitsWhereItAims(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 9.5, 64, 0.5)
		p.Abilities.Invulnerable = true
		e, m := b.put("witch", 0.5, 64, 0.5)
		sum, last := 0.0, geom.Vec3{}
		const throws = 20
		for range throws {
			witchHurls(b.Entities, e, m, &deed{other: p.ID})
			for bottles := b.of("splash_potion"); len(bottles) > 0; bottles = b.of("splash_potion") {
				last = bottles[0].Body.Pos
				b.pass(1)
			}
			sum += last.X - p.Body.Pos.X
		}
		if off := sum / throws; math.Abs(off) > 2 {
			t.Errorf("the bottles break %v blocks away on average", off)
		}
		stands := b.witchAim(e, p.Entity, e.Body.Pos)
		p.went = geom.Vec3{Z: 0.4}
		near(t, "aims ahead", b.witchAim(e, p.Entity, e.Body.Pos).Z-stands.Z, 0.4)
	})
}

func TestWitchResistsMagic(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		e, m := b.put("witch", 0.5, 64, 0.5)
		cow, _ := b.put("cow", 4.5, 64, 0.5)
		for _, w := range []struct {
			damage key.Key
			by     *entity.Entity
			want   float64
		}{{magic, nil, 1.5}, {indirectMagic, cow, 1.5}, {"minecraft:sonic_boom", cow, 1.5}, {"minecraft:thorns", cow, 1.5}, {mobAttack, cow, 10}, {indirectMagic, e, 0}} {
			b.SetHealth(e, 26)
			m.pause = 0
			b.Hurt(e, Source{Type: b.Damage(w.damage).Type, By: w.by}, 10)
			near(t, "pain by "+string(w.damage), float64(26-m.Health), w.want)
		}
	})
}

func TestWitchHealsRaiders(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 10.5)
		for _, w := range []struct {
			health float32
			raid   int32
			name   string
			helps  bool
		}{{4, 1, "pillager", true}, {12, 1, "ravager", true}, {12, 2, "pillager", false}, {12, 1, "witch", false}} {
			e, m := b.put("witch", 0.5, 64, 0.5)
			b.Enlist(e, 1, 1)
			o, x := b.put(w.name, 6.5, 64, 0.5)
			x.Still = true
			b.Enlist(o, w.raid, 1)
			b.SetHealth(o, w.health)
			seen := 0
			for range 100 {
				b.pass(1)
				for _, bottle := range b.of("splash_potion") {
					if bottle.Age <= 1 {
						seen++
						want := "minecraft:regeneration"
						if w.health <= witchDying {
							want = "minecraft:healing"
						}
						equal(t, "potion for "+w.name, b.witchBottle(bottle.Logic.(*Projectile).Item), want)
					}
				}
			}
			equal(t, w.name+" is helped", x.Health > w.health, w.helps)
			equal(t, "potions for "+w.name, seen > 0, w.helps)
			equal(t, "waits for the next one", m.Nature.(*Witch).care > 0, w.helps)
			b.exit(e, entity.Discarded)
			b.exit(o, entity.Discarded)
		}
		b.exit(b.players[0].Entity, entity.Discarded)
		p, _ := b.join("Anna", 0.5, 64, 5.5)
		p.Abilities.Invulnerable = true
		e, m := b.put("witch", 0.5, 64, 0.5)
		b.Enlist(e, 1, 1)
		x := m.Nature.(*Witch)
		x.care = 1000
		p.Abilities.Invulnerable = false
		b.pass(100)
		equal(t, "target after it has healed somebody", m.mind.target, entity.ID(0))
		x.care = 0
		o, _ := b.put("pillager", 6.5, 64, 0.5)
		b.Enlist(o, 1, 1)
		o.Logic.(*Mob).Still = true
		b.SetHealth(o, 5)
		b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1)
		b.pass(100)
		equal(t, "heals while somebody hits it", x.care, int32(0))
	})
}

func TestWitchOfAPatrol(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		e, m := b.put("witch", 0.5, 64, 0.5)
		m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false) // or it walks away
		mate, n := b.put("pillager", -2.5, 64, 0.5)
		n.Still = true
		golem, _ := b.put("iron_golem", 6.5, 64, 0.5)
		golem.Logic.(*Mob).Still = true
		b.patrols(e, false, nil)
		b.patrols(mate, false, nil)
		b.pass(100)
		equal(t, "a witch hunts a golem by itself", m.mind.target, entity.ID(0))
		b.setPlace(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{})
		n.Still = false
		b.until("it hunts the golem of a pillager", 100, func() bool { return m.mind.target == golem.ID })
	})
}

func TestWitchSparkles(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 0.5)
		for i := range 10 {
			b.put("witch", float64(i), 64, 4.5)
		}
		b.audience.watchers = nil
		b.pass(2000)
		n := 0
		for _, m := range b.audience.watchers {
			if x, ok := m.(*out.EntityStatus); ok && x.Code == b.data.EntityEvents["WITCH_HAT_MAGIC"] {
				n++
			}
		}
		if n < 3 || n > 40 {
			t.Errorf("%d of 20000 ticks with sparks", n)
		}
	})
}

// --- pillagers ----------------------------------------------------------------------------------------------------------

func TestPillagersShoot(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("pillager", 14.5, 64, 0.5)
		charging := b.Types.Of(e.Type, "Pillager", "IS_CHARGING_CROSSBOW")
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.pass(300)
		equal(t, "health of the player without a crossbow around", p.Health, float32(20))
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 14.5, Y: 64, Z: 0.5}})
		worn := b.stack("crossbow", 1)
		b.rearm(e, m, MainHand, b.env.Items.WithDamage(worn, b.env.Items.MaxDamage(worn)-2))
		equal(t, "lasts for shots", b.env.Items.MaxDamage(worn), int32(465))
		b.until("it loads", 300, func() bool { return e.Meta[charging] == any(true) })
		if far := flat(e, p.Entity); far > pillagerLoads+0.3 {
			t.Errorf("it loads %v blocks away", far)
		}
		equal(t, "others see that it loads", e.Flag(b.known.living, usesItem), true)
		b.Move(p.Entity, Place{Level: b.level, Pos: plus(e.Body.Pos, geom.Vec3{Z: 6})})
		b.pass(10)
		at := e.Body.Pos
		b.pass(10)
		equal(t, "stands still and faces the player", between(e.Body.Pos, at) < 1e-4 && math.Abs(float64(e.Body.Rot.Yaw)) < 5, true)
		b.until("it has loaded", 30, func() bool { return !e.Flag(b.known.living, usesItem) })
		b.until("it hits", 400, func() bool { return p.Health < 20 })
		b.until("the crossbow breaks", 600, func() bool { b.SetHealth(p.Entity, 20); return m.Gear[MainHand].Count == 0 })
	})
}

// TestPillagersUseTheOffHand has no rockets, which are in TestRocketsOfPillagers.
func TestPillagersUseTheOffHand(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("pillager", 6.5, 64, 0.5)
		b.rearm(e, m, MainHand, b.stack("crossbow", 1))
		b.rearm(e, m, OffHand, b.stack("spectral_arrow", 1))
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.until("it shoots what it holds", 200, func() bool { return len(b.of("spectral_arrow")) > 0 })
		equal(t, "left in the other hand", m.Gear[OffHand].Count, int32(0))
		equal(t, "wear of the crossbow", b.env.Items.Damage(m.Gear[MainHand]), int32(1))
		b.until("it shoots a usual arrow", 200, func() bool { b.SetHealth(p.Entity, 20); return len(b.of("arrow")) > 0 })
	})
}

// loader is a listener that decides about crossbows.
type loader struct {
	Quiet
	asked int
	loads bool
}

func (x *loader) Loading(_ *entity.Entity, _ item.Stack, _ bool, uses *bool) bool {
	x.asked++
	*uses = false
	return x.loads
}

func TestPluginsDecideAboutBolts(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		x := &loader{}
		b.env.Listener = x
		e, m := b.put("pillager", 6.5, 64, 0.5)
		b.rearm(e, m, MainHand, b.stack("crossbow", 1))
		b.rearm(e, m, OffHand, b.stack("spectral_arrow", 1))
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.until("it tries to load a few times", 400, func() bool { return x.asked > 2 })
		equal(t, "arrows of a crossbow that is never loaded", len(b.of("spectral_arrow"))+len(b.of("arrow")), 0)
		x.loads = true
		b.until("it shoots", 300, func() bool { return len(b.of("spectral_arrow")) > 0 })
		equal(t, "arrows that are left in the other hand", m.Gear[OffHand].Count, int32(1))
	})
}

// TestArrowsOfCrossbows is about pillagers and piglins, whose arrows are not critical on the official servers.
func TestArrowsOfCrossbows(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		golem, x := b.put("iron_golem", 4.5, 64, 0.5)
		x.Still = true
		for i := range 6 {
			name := []string{"pillager", "piglin"}[i%2]
			b.rules.difficulty = []uint8{easy, normal, hard}[i/2]
			e, m := b.put(name, 0.5, 64, 0.5)
			m.Still = true
			hits := 0
			for range 20 {
				b.rearm(e, m, MainHand, b.stack("crossbow", 1))
				loadsBolt(b.Entities, e, m, nil)
				b.SetHealth(golem, 100)
				x.pause = 0
				shootsBolt(b.Entities, e, m, &deed{other: golem.ID})
				equal(t, "critical arrow of a "+name, b.of("arrow")[0].Logic.(*Projectile).Crit, false)
				if b.pass(8); x.Health < 100 {
					hits++
				}
				if x.Health != 100 && x.Health != 97 && x.Health != 96 {
					t.Errorf("an arrow of a %s takes %v", name, 100-x.Health)
				}
				for _, a := range b.of("arrow") {
					b.exit(a, entity.Discarded)
				}
			}
			if hits < 10 {
				t.Errorf("%d of 20 arrows of a %s hit", hits, name)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

func TestPillagersBringCrossbows(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		count := func(name string, weapon key.Key, harsh float32, all int) (magic int) {
			k := b.kinds[b.Types.ID(key.MC(name))]
			for range all {
				e := b.newMob(b.Types.ID(key.MC(name)), geom.Vec3{Y: 64})
				m := e.Logic.(*Mob)
				b.vary(e, m, b.level, registry.None, harsh)
				k.born(b.Entities, e, m, &birth{level: b.level, hard: harsh, why: Hatched})
				if !b.isItem(m.Gear[MainHand], weapon) {
					t.Fatalf("%s comes with %v", name, m.Gear[MainHand])
				}
				if _, usual := b.component(m.Gear[MainHand], "minecraft:enchantments"); !usual {
					magic++
				}
			}
			return magic
		}
		for name, weapon := range map[string]key.Key{"pillager": crossbow, "vindicator": "minecraft:iron_axe"} {
			if n := count(name, weapon, 0, 3000); n > 30 || (name == "pillager") != (n > 0) {
				t.Errorf("%d of 3000 weapons of a %s are enchanted in an easy place", n, name)
			}
			if n := count(name, weapon, 1, 600); n < 100 || n > 200 {
				t.Errorf("%d of 600 weapons of a %s are enchanted in a hard place", n, name)
			}
		}
	})
}

// --- vindicators --------------------------------------------------------------------------------------------------------

func TestVindicatorDamage(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, w := range []struct {
			name, weapon string
			want         [3]float64
		}{{"vindicator", "iron_axe", [3]float64{7.5, 13, 19.5}}, {"vex", "iron_sword", [3]float64{5.5, 9, 13.5}}, {"ravager", "", [3]float64{7, 12, 18}}} {
			e, m := b.put(w.name, 1.7, 64, 0.5)
			if w.weapon != "" {
				b.rearm(e, m, MainHand, b.stack(w.weapon, 1))
			}
			for i, difficulty := range []uint8{easy, normal, hard} {
				b.rules.difficulty = difficulty
				b.SetHealth(p.Entity, 20)
				p.pause = 0
				strikes(b.Entities, e, m, &deed{other: p.ID})
				near(t, "pain by a "+w.name, float64(20-p.Health), w.want[i])
			}
			b.exit(e, entity.Discarded)
		}
	})
}

func TestVindicatorsRaiseTheirAxe(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.SetMode(p, Creative)
		e, m := b.put("vindicator", 8.5, 64, 0.5)
		b.rearm(e, m, MainHand, b.stack("iron_axe", 1))
		b.pass(20)
		equal(t, "shows its axe in peace", e.Flag(b.known.mobFlags, mobAngry), false)
		b.SetMode(p, Survival)
		b.until("it hits", 300, func() bool { return p.Health < 20 })
		equal(t, "shows its axe", e.Flag(b.known.mobFlags, mobAngry), true)
		b.SetMode(p, Creative)
		b.pass(10)
		equal(t, "still shows its axe", e.Flag(b.known.mobFlags, mobAngry), false)
	})
}

func TestVindicatorJohnny(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		at := geom.Vec3{X: 0.5, Y: 64, Z: 0.5}
		for _, w := range []struct {
			more  []any
			rages bool
		}{
			{nil, false}, {[]any{"CustomName", "Johnny"}, true}, {[]any{"CustomName", nbt.NewCompound().Put("text", "Johnny")}, true}, {[]any{"CustomName", "johnny"}, false},
			{[]any{"Johnny", int8(1)}, true}, {[]any{"Johnny", int8(0), "CustomName", "Johnny"}, false},
		} {
			cow, _ := b.put("cow", 4.5, 64, 0.5)
			e, m := b.loadIllager("vindicator", at, w.more...)
			b.pass(5)
			equal(t, "rages at once", m.mind.target == cow.ID, w.rages)
			b.pass(55)
			equal(t, "rages", m.mind.target == cow.ID || !alive(cow) || LivingOf(cow).Health < 10, w.rages)
			saved, _ := b.again(e).Bool("Johnny")
			equal(t, "saved to rage", saved, w.rages)
			b.exit(cow, entity.Discarded)
			b.exit(e, entity.Discarded)
		}
		e, m := b.loadIllager("vindicator", at, "Johnny", int8(1))
		for _, name := range []string{"ghast", "pillager", "evoker", "villager", "ravager", "vex", "zombie"} {
			o, x := b.put(name, 5.5, 64, 0.5)
			x.Still, x.Invulnerable = true, false
			if name == "villager" {
				b.SetGrowth(o, -childhood)
			}
			b.Move(e, Place{Level: b.level, Pos: at})
			m.mind.target = 0
			found := false
			for range 80 {
				b.pass(1)
				found = found || m.mind.target == o.ID
			}
			equal(t, "Johnny hunts a "+name, found, name == "ravager" || name == "vex" || name == "zombie")
			b.exit(o, entity.Discarded)
		}
	})
}

func TestVindicatorsOpenDoorsInRaids(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(4, 64, -30, 4, 68, 30, "stone")
		b.blocks.Put(4, 64, 0, "oak_door[facing=west,half=lower]")
		b.blocks.Put(4, 65, 0, "oak_door[facing=west,half=upper]")
		open := func() bool {
			at, _ := b.blocks.Get(geom.BlockPos{X: 4, Y: 64})
			is, _ := b.data.BlockOf(at).Value(at, "open")
			return is == "true"
		}
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, _ := b.put("vindicator", 8.5, 64, 0.5)
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.pass(100)
		equal(t, "open without a raid", open(), false)
		b.Enlist(e, 1, 1)
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.until("the door is open", 200, open)
		b.until("the player is hurt", 200, func() bool { return p.Health < 20 })
	})
}

// --- evokers and illusioners --------------------------------------------------------------------------------------------

func TestEvokerSpells(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 11.5, 64, 0.5)
		e, _ := b.put("evoker", 0.5, 64, 0.5)
		slot := b.Types.Of(e.Type, "SpellcasterIllager", "DATA_SPELL_CASTING_ID")
		shows := func(code int8) func() bool { return func() bool { return e.Meta[slot] == any(code) } }
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.until("it calls vexes", 10, shows(1))
		equal(t, "ticks to the vexes", b.until("vexes", 30, func() bool { return len(b.of("vex")) > 0 }), 18)
		equal(t, "vexes", len(b.of("vex")), 3)
		for _, vex := range b.of("vex") {
			n := vex.Logic.(*Mob).Nature.(*Vex)
			if n.Owner != e.UUID || n.Life < vexLives-1 || n.Life >= vexLives+vexLivesMore || *n.Home != (geom.BlockPos{Y: 64}) {
				t.Errorf("a vex with %+v at home in %v", *n, *n.Home)
			}
			b.again(vex)
			b.exit(vex, entity.Discarded)
		}
		saved, _ := b.again(e).Int32("SpellTicks")
		equal(t, "ticks left in a file", saved, int32(81))
		equal(t, "ticks to its next spell", b.until("it wants fangs", 100, shows(2)), 82)
		began := e.Age
		equal(t, "ticks to the fangs", b.until("fangs", 30, func() bool { return len(b.of("evoker_fangs")) > 0 }), 18)
		equal(t, "fangs", len(b.of("evoker_fangs")), 16)
		equal(t, "ticks with raised arms", b.until("the arms are down", 100, shows(0)), 22)
		b.until("the player is bitten", 40, func() bool { return p.Health < 20 })
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 11.5, Y: 64, Z: 0.5}})
		b.until("it wants fangs again", 100, func() bool {
			b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
			return shows(2)()
		})
		equal(t, "ticks from fangs to fangs", e.Age-began, 100)
	})
}

func TestEvokerCallsNoMoreVexes(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 11.5, 64, 0.5)
		e, m := b.put("evoker", 0.5, 64, 0.5)
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.pass(2)
		w := &b.workers[0]
		w.enter(b.Entities, b.rooms[0])
		able := func() (n int) {
			b.rooms[0].ents.Arrange()
			for range 200 {
				if evokerWantsVexes(&thought{w: w, e: e, m: m, b: &e.Body}, m.Nature.(*Caster)) != 0 {
					n++
				}
			}
			return n
		}
		equal(t, "calls without any", able(), 200)
		for i := range 8 {
			_, x := b.put("vex", float64(i), 66, 3.5)
			x.Still = true
			if i == 3 {
				if n := able(); n < 60 || n > 140 {
					t.Errorf("%d of 200 with four", n)
				}
			}
		}
		equal(t, "calls with eight", able(), 0)
	})
}

func TestVexesNeedNoRoom(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		e, m := b.put("evoker", 0.5, 64, 0.5)
		b.blocks.Fill(-4, 64, -4, 4, 68, 4, "stone")
		b.blocks.Fill(0, 64, 0, 0, 66, 0, "air")
		for range 40 {
			evokerCallsVexes(b.Entities, e, m.Nature.(*Caster), nil)
		}
		equal(t, "vexes in a wall", len(b.of("vex")), 40*evokerVexes)
	})
}

func TestEvokersRemember(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 8.5, 64, 0.5)
		e, m := b.put("evoker", 0.5, 64, 0.5)
		b.illagerSight(e, 64)
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.pass(2)
		b.blocks.Fill(7, 64, -1, 9, 67, 1, "stone")
		b.blocks.Fill(8, 64, 0, 8, 65, 0, "air")
		for range 280 {
			b.SetHealth(p.Entity, 20)
			b.pass(1)
			equal(t, "target behind a wall", m.mind.target, p.ID)
		}
		b.until("it forgets", 40, func() bool { return m.mind.target == 0 })
	})
}

func TestCastersNeedTheirTarget(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 11.5, 64, 0.5)
		e, m := b.put("evoker", 0.5, 64, 0.5)
		x := m.Nature.(*Caster)
		magic := func() int { return len(b.of("evoker_fangs")) + len(b.of("vex")) }
		b.env.Listener = &raidPicky{refuse: true}
		for range 300 {
			b.pass(1)
			if x.spell != nil || magic() > 0 {
				t.Fatal("it casts at somebody whom it must not hunt")
			}
		}
		b.env.Listener = Quiet{}
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.until("it casts", 40, func() bool { return x.spell != nil })
		b.SetMode(p, Creative)
		b.pass(100)
		equal(t, "magic against somebody who is out of its reach", magic(), 0)
		equal(t, "rests", x.spell == nil && x.Ticks == 0, true)

		// The end of a spell must not get lost when a listener refuses a target in the same tick.
		b.SetMode(p, Survival)
		b.env.Listener = &raidPicky{refuse: true}
		slot := b.Types.Of(e.Type, "SpellcasterIllager", "DATA_SPELL_CASTING_ID")
		for range 20 {
			evokerRaisesArms(b.Entities, e, m, &deed{other: p.ID, n: float32(evokerFangs.code)})
			b.pass(int(evokerFangs.lasts) + 8)
			equal(t, "arms", e.Meta[slot], any(int8(0)))
		}
	})
}

func TestEvokerFangsNeedGround(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		e, _ := b.put("evoker", 0.5, 64, 0.5)
		cow, _ := b.put("cow", 0.5, 64, 0.5)
		grows := func(x, y float64) int {
			for _, f := range b.of("evoker_fangs") {
				b.exit(f, entity.Discarded)
			}
			cow.Body.Pos = geom.Vec3{X: x, Y: y, Z: 0.5}
			evokerPlantsFangs(b.Entities, e, nil, cow)
			return len(b.of("evoker_fangs"))
		}
		equal(t, "at three blocks", grows(3.5, 64), 16)
		waits, far := map[int32]int{}, 0.0
		for _, f := range b.of("evoker_fangs") {
			waits[f.Logic.(*Fangs).Warmup]++
			far = max(far, flat(f, e))
		}
		equal(t, "different warm-ups", len(waits), 16)
		near(t, "the last one", far, 20)
		equal(t, "closer", grows(3.4, 64), 13)
		inner, outer := 0, 0
		for _, f := range b.of("evoker_fangs") {
			switch {
			case math.Abs(flat(f, e)-1.5) < 1e-6 && f.Logic.(*Fangs).Warmup == 0:
				inner++
			case math.Abs(flat(f, e)-2.5) < 1e-6 && f.Logic.(*Fangs).Warmup == 3:
				outer++
			}
		}
		equal(t, "rings", [2]int{inner, outer}, [2]int{5, 8})
		for _, f := range b.of("evoker_fangs") {
			x, z := f.Body.Pos.X-e.Body.Pos.X, f.Body.Pos.Z-e.Body.Pos.Z
			if x > 2.4 {
				t.Errorf("fangs right in front of the evoker, %v and %v blocks away", x, z)
			}
			near(t, "turn of the fangs", math.Mod(float64(f.Body.Rot.Yaw)-math.Atan2(z, x)*180/math.Pi+720.001, 360), 0.001)
		}
		b.blocks.Fill(5, 62, -10, 30, 62, 10, "stone")
		b.blocks.Fill(5, 63, -10, 30, 63, 10, "air")
		equal(t, "in a ditch", grows(30.5, 64), 16)
		b.blocks.Fill(5, 60, -10, 30, 63, 10, "air")
		equal(t, "over a hole", grows(30.5, 64), 3)
		equal(t, "down to the feet of the target", grows(30.5, 60), 3)
		b.blocks.Fill(5, 59, -10, 30, 59, 10, "stone")
		equal(t, "down to the ground of the target", grows(30.5, 60), 16)
		b.blocks.Fill(5, 60, -10, 30, 70, 10, "stone")
		equal(t, "into a wall", grows(30.5, 64), 16)
		inside := 0
		for _, f := range b.of("evoker_fangs") {
			if f.Body.Pos.Y == 66 {
				inside++
			}
		}
		equal(t, "inside of the wall", inside, 13)
	})
}

// countedBlocks counts how often somebody looks at a block.
type countedBlocks struct {
	world.Blocks
	looks int32
}

func (x *countedBlocks) Get(p geom.BlockPos) (registry.State, bool) {
	x.looks++
	return x.Blocks.Get(p)
}

func TestFangsForSomebodyFarAbove(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 5.5, 64, 0.5)
		e, m := b.put("evoker", 0.5, 64, 0.5)
		x := &countedBlocks{Blocks: b.level.Blocks}
		b.level.Blocks = x
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 5.5, Y: 1e5, Z: 0.5}})
		x.looks = 0
		evokerPlantsFangs(b.Entities, e, m.Nature.(*Caster), p.Entity)
		equal(t, "fangs on the ground", len(b.of("evoker_fangs")), evokerRow)
		if x.looks > evokerRow*(b.level.Dim.Height()+3) {
			t.Errorf("it looked at %d blocks", x.looks)
		}
	})
}

// hearsHits remembers what the last hit was.
type hearsHits struct {
	Quiet
	kind registry.ID
}

func (x *hearsHits) Hurting(_ *entity.Entity, h *Hit) bool {
	x.kind = h.Type
	return true
}

func TestFangsBiteOnce(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		heard := &hearsHits{}
		b.env.Listener = heard
		e, _ := b.put("evoker", 10.5, 64, 0.5)
		names := []string{"zombie", "pillager", "ravager", "vex"}
		for _, owned := range []bool{true, false} {
			var victims []*Mob
			for _, name := range names {
				o, m := b.put(name, 0.5, 64, 0.5)
				m.Still = true
				if x, ok := m.Nature.(*Vex); ok {
					x.Owner = e.UUID
				}
				b.SetHealth(o, 1000)
				victims = append(victims, m)
			}
			b.growFangs(e, geom.Vec3{X: 0.5, Z: 0.5}, 64, 65, 0, 4)
			f := b.must("EvokerFangs")
			equal(t, "saved with their chunk", Fleeting(f), true)
			if !owned {
				x := f.Logic.(*Fangs)
				x.Owner, x.owner = entity.UUID{}, 0
			}
			b.audience.watchers = nil
			b.pass(5)
			if m, ok := last[*out.EntityStatus](b.audience.watchers); !ok || m.ID != int32(f.ID) || m.Code != b.data.EntityEvents["START_ATTACKING"] {
				t.Errorf("shown as %v", m)
			}
			b.pass(7)
			for i, m := range victims {
				near(t, names[i]+" before the bite", float64(m.Value(b.known.maxHealth))-float64(m.Health), 0)
			}
			b.pass(1)
			for i, m := range victims {
				want := 6.0
				if owned && (names[i] == "pillager" || names[i] == "vex") {
					want = 0
				}
				near(t, "bite of a "+names[i], m.Value(b.known.maxHealth)-float64(m.Health), want)
			}
			b.pass(13)
			equal(t, "still there", alive(f), true)
			b.pass(1)
			equal(t, "gone at last", alive(f), false)
			for _, m := range victims {
				equal(t, "bitten once", m.Value(b.known.maxHealth)-float64(m.Health) <= 6, true)
			}
			equal(t, "the first one strikes back", victims[0].attacker == e.ID, owned)
			equal(t, "kind of damage", heard.kind, b.Damage(map[bool]key.Key{true: indirectMagic, false: magic}[owned]).Type)
			for _, name := range names {
				b.exit(b.of(name)[0], entity.Discarded)
			}
		}
	})
}

func TestFangsSpareTheirOwner(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		e, m := b.put("cow", 0.5, 64, 0.5)
		m.Still = true
		b.growFangs(e, geom.Vec3{X: 0.5, Z: 0.5}, 64, 65, 0, 0)
		b.pass(fangsGone + 1)
		equal(t, "health of their owner", m.Health, float32(10))
	})
}

func TestEvokerDyesSheep(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		color := func(name string) uint8 {
			for i, x := range b.data.Enums["DyeColor"] {
				if x == name {
					return uint8(i)
				}
			}
			return 255
		}
		b.blocks.Fill(-3, 64, -3, 9, 66, 3, "stone")
		b.blocks.Fill(-2, 64, -2, 8, 66, 2, "air")
		sheep, n := b.put("sheep", 5.5, 64, 0.5)
		wool := n.Nature.(*Sheep)
		e, m := b.put("evoker", 0.5, 64, 0.5)
		b.rules.off["minecraft:mob_griefing"] = true
		wool.Color = color("BLUE")
		b.pass(400)
		equal(t, "color without the game rule", wool.Color, color("BLUE"))
		b.rules.off["minecraft:mob_griefing"] = false
		wool.Color = color("GREEN")
		b.pass(400)
		equal(t, "color of a green one", wool.Color, color("GREEN"))
		wool.Color = color("BLUE")
		red := func() bool { return wool.Color == color("RED") }
		if n := b.until("the sheep is red", 200, red); n > 41 {
			t.Errorf("red after %d ticks", n)
		}
		equal(t, "the sheep is alive", alive(sheep), true)
		wool.Color = color("BLUE")
		if n := b.until("it is red again", 300, red); n < 140 {
			t.Errorf("red again after %d ticks", n)
		}
		wool.Color, wool.Sheared = color("BLUE"), true
		b.until("a sheared one is red", 300, red)
		b.blocks.Fill(5, 64, 0, 5, 68, 0, "stone")
		wool.Color, n.Still = color("BLUE"), true
		b.Move(sheep, Place{Level: b.level, Pos: geom.Vec3{X: 5.5, Y: 69, Z: 0.5}})
		b.until("one five blocks higher is red", 300, red)
		wool.Color = color("BLUE")
		for range 300 { // the evoker walks about
			b.Move(sheep, Place{Level: b.level, Pos: geom.Vec3{X: e.Body.Pos.X - 16.4, Y: 64, Z: e.Body.Pos.Z}})
			b.pass(1)
		}
		equal(t, "color of one 16.4 blocks away", wool.Color, color("BLUE"))
		cow, c := b.put("cow", 0.5, 64, 1.5)
		c.Still = true
		b.SetTarget(e, cow, AimByPlugin)
		wool.Color, wool.Sheared = color("BLUE"), false
		for range 200 {
			b.SetHealth(cow, 10)
			b.pass(1)
			equal(t, "target", m.mind.target, cow.ID)
		}
		equal(t, "color while the evoker hunts", wool.Color, color("BLUE"))
	})
}

func TestEvokerAndAVexOfItsOwn(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		e, m := b.put("evoker", 0.5, 64, 0.5)
		vex, n := b.put("vex", 4.5, 65, 0.5)
		n.Still = true
		x := n.Nature.(*Vex)
		keeps := func(owner entity.UUID) bool {
			x.Owner = owner
			b.SetTarget(e, vex, AimByPlugin)
			b.pass(4)
			return m.mind.target == vex.ID
		}
		equal(t, "hunts a vex of nobody", keeps(entity.UUID{}), true)
		equal(t, "hunts a vex that owns itself", keeps(vex.UUID), true)
		equal(t, "hunts its own vex", keeps(e.UUID), false)
		other, y := b.put("vex", 4.5, 65, 4.5)
		y.Still = true
		y.Nature.(*Vex).Owner = e.UUID
		equal(t, "hunts the vex of its vex", keeps(other.UUID), false)
	})
}

func TestEvokerFleesFromPlayers(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("evoker", 4.5, 64, 0.5)
		m.Nature.(*Caster).from = [evokerCodes]int32{1: 1000, 2: 1000}
		b.SetHealth(p.Entity, 20)
		b.until("it is away", 300, func() bool { return flat(e, p.Entity) > 10 })
	})
}

func TestIllusionerMagic(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 10.5, 64, 0.5)
		q, _ := b.join("Bert", 10.5, 64, 4.5)
		b.SetMode(q, Creative)
		e, m := b.put("illusioner", 0.5, 64, 0.5)
		b.rearm(e, m, MainHand, b.stack("bow", 1))
		b.until("it finds the player", 60, func() bool { return m.mind.target == p.ID })
		b.until("it is invisible", 60, func() bool { return m.Effect(b.effect("invisibility")) > 0 })
		equal(t, "lasts", m.Effects()[0].Ticks > 1190, true)
		for range 400 {
			b.SetHealth(p.Entity, 20)
			b.pass(1)
		}
		equal(t, "hides again while it is invisible", m.Effects()[0].Ticks > 820, false)
		blind := b.effect("blindness")
		equal(t, "blinds in an easy place", p.Effect(blind), int32(0))
		b.rules.difficulty = hard
		b.until("it blinds", 400, func() bool { b.SetHealth(p.Entity, 20); return p.Effect(blind) > 0 })
		b.RemoveEffect(p.Entity, blind, ByUnknown)
		for range 500 {
			b.SetHealth(p.Entity, 20)
			b.pass(1)
		}
		equal(t, "blinds the same one again", p.Effect(blind), int32(0))
		b.SetMode(q, Survival)
		b.SetTarget(e, q.Entity, AimByPlugin)
		b.until("it blinds the other one", 400, func() bool { b.SetHealth(q.Entity, 20); return q.Effect(blind) > 0 })
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.until("it blinds the first one again", 400, func() bool { b.SetHealth(p.Entity, 20); return p.Effect(blind) > 0 })
	})
}

func TestIllusionerRestsBetweenSpells(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.rules.difficulty = hard
		p, _ := b.join("Anna", 8.5, 64, 0.5)
		e, m := b.put("illusioner", 0.5, 64, 0.5)
		x := m.Nature.(*Caster)
		b.rearm(e, m, MainHand, b.stack("bow", 1))
		b.SetTarget(e, p.Entity, AimByPlugin)
		for _, w := range []struct {
			effect string
			on     *entity.Entity
			least  int
		}{{"invisibility", e, 340}, {"blindness", p.Entity, 180}} {
			again := func() bool {
				b.SetHealth(p.Entity, 20)
				b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
				return LivingOf(w.on).Effect(b.effect(w.effect)) > 0
			}
			for i := range 2 {
				b.RemoveEffect(w.on, b.effect(w.effect), ByUnknown)
				x.blinded = 0
				if n := b.until(w.effect, 400, again); i > 0 && n < w.least-5 {
					t.Errorf("%s again after %d ticks", w.effect, n)
				}
			}
		}
		villager, v := b.put("villager", 6.5, 64, 6.5)
		v.Still = true
		b.SetTarget(e, villager, AimByPlugin)
		for range 300 {
			b.SetHealth(villager, 20)
			b.pass(1)
			equal(t, "blinds a villager", v.Effect(b.effect("blindness")), int32(0))
		}
	})
}

func TestIllusionerAndHiddenPlayers(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 18, 64, 0.5)
		e, m := b.put("illusioner", 0.5, 64, 0.5)
		finds := func() bool {
			m.mind.target = 0
			for range 80 {
				b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
				if b.pass(1); m.mind.target == p.ID {
					return true
				}
			}
			return false
		}
		equal(t, "finds a player", finds(), true)
		b.SetSneaking(p, true)
		equal(t, "finds one that sneaks far away", finds(), false)
	})
}

func TestIllusionerShoots(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 8.5, 64, 0.5)
		b.SetHealth(p.Entity, 20)
		e, m := b.put("illusioner", 0.5, 64, 0.5)
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.pass(100)
		equal(t, "is invisible without a bow", m.Effect(b.effect("invisibility")) > 0, true)
		equal(t, "arrows without a bow", len(b.of("arrow")), 0)
		b.rearm(e, m, MainHand, b.stack("bow", 1))
		seen, most := map[entity.ID]bool{}, 0.0
		for i := range 400 {
			at := *e
			b.SetHealth(p.Entity, 20)
			b.pass(1)
			if i > 100 {
				most = max(most, flat(e, &at))
			}
			for _, a := range b.of("arrow") {
				seen[a.ID] = true
			}
		}
		if len(seen) < 6 || len(seen) > 20 {
			t.Errorf("%d arrows in 20 seconds", len(seen))
		}
		if most < 0.19 || most > 0.2 {
			t.Errorf("it circles with %v blocks per tick", most)
		}
	})
}

func TestBowsOfMobs(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		for _, w := range []struct {
			name         string
			normal, hard int
		}{{"illusioner", 40, 40}, {"skeleton", 60, 40}, {"bogged", 90, 70}} {
			for difficulty, want := range map[uint8]int{normal: w.normal, hard: w.hard} {
				b.rules.difficulty = difficulty
				golem, x := b.put("iron_golem", 8.5, 64, 0.5)
				e, m := b.put(w.name, 0.5, 64, 0.5)
				if caster, ok := m.Nature.(*Caster); ok {
					caster.from = [evokerCodes]int32{4: 1 << 20, 5: 1 << 20}
				}
				x.Still = true
				b.rearm(e, m, MainHand, b.stack("bow", 1))
				b.SetTarget(e, golem, AimByPlugin)
				shot := func() bool {
					b.SetHealth(golem, 100)
					arrows := b.of("arrow")
					for _, a := range arrows {
						b.exit(a, entity.Discarded)
					}
					return len(arrows) > 0
				}
				b.until("it shoots", 100, shot)
				for range 3 {
					equal(t, fmt.Sprintf("ticks between two arrows of a %s, difficulty %d", w.name, difficulty), b.until("it shoots", 200, shot), want)
				}
				b.exit(e, entity.Discarded)
				b.exit(golem, entity.Discarded)
			}
		}
	})
}

// --- vexes --------------------------------------------------------------------------------------------------------------

func TestVexesPassEverything(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 30.5)
		b.blocks.Fill(-10, 60, -10, 10, 90, -1, "stone")
		b.blocks.Fill(-10, 60, 1, 10, 90, 10, "lava")
		for _, z := range []float64{-4.5, 4.5} {
			e, m := b.put("vex", 0.5, 70, z)
			b.pass(400)
			equal(t, "health", m.Health, float32(14))
			equal(t, "air", m.Air, int32(fullAir))
			b.exit(e, entity.Discarded)
		}
		for _, name := range []string{"cactus", "sweet_berry_bush[age=3]", "cobweb", "powder_snow"} {
			b.blocks.Fill(-10, 60, -10, 10, 90, 10, name)
			e, m := b.put("vex", 0.5, 70, 0.5)
			b.pass(40)
			b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 70, Z: 0.5}})
			b.SetVelocity(e, geom.Vec3{X: 0.5})
			b.pass(3)
			if m.Health != 14 || e.Body.Pos.X < 1.4 {
				t.Errorf("in %s it has health %v and gets to %v", name, m.Health, e.Body.Pos)
			}
			b.exit(e, entity.Discarded)
		}
		b.blocks.Fill(-10, 64, -10, 10, 90, 10, "air")
		home := geom.BlockPos{X: 20, Y: 74, Z: 20}
		e, m := b.put("vex", 20.5, 74, 20.5)
		m.Nature.(*Vex).Home = &home
		var low, high geom.Vec3
		for range 2000 {
			b.pass(1)
			d := geom.Vec3{X: e.Body.Pos.X - 20.5, Y: e.Body.Pos.Y - 74, Z: e.Body.Pos.Z - 20.5}
			low = geom.Vec3{X: min(low.X, d.X), Y: min(low.Y, d.Y), Z: min(low.Z, d.Z)}
			high = geom.Vec3{X: max(high.X, d.X), Y: max(high.Y, d.Y), Z: max(high.Z, d.Z)}
		}
		if low.X < -10 || low.Y < -10 || low.Z < -10 || high.X > 10 || high.Y > 10 || high.Z > 10 || high.X-low.X < 5 { // it glides on for a bit
			t.Errorf("it was between %v and %v around its home", low, high)
		}
		b.blocks.Fill(8, 60, 8, 33, 90, 33, "stone")
		b.pass(400) // until it is where it wanted to be
		at := e.Body.Pos
		b.pass(200)
		near(t, "way where there is no air", flat(e, &entity.Entity{Body: entity.Body{Pos: at}}), 0)
		cow, c := b.put("cow", -20.5, 64, 0.5)
		c.Still = true
		for range 40 {
			b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: -20.3, Y: 64, Z: 0.5}})
			b.pass(1)
		}
		equal(t, "place of a cow in a vex", cow.Body.Pos, geom.Vec3{X: -20.5, Y: 64, Z: 0.5})
	})
}

// A vex pushes others half as hard as other mobs do, also when a plugin has a say in it.
func TestVexesPushLess(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		for _, name := range []string{"cow", "vex"} {
			for _, wants := range []Frequent{0, Clashes} {
				b.env.Listener, b.Entities.hears = &ranger{wants: wants}, wants
				cow, c := b.put("cow", 0.5, 64, 0.5)
				o, m := b.put(name, 1, 64, 0.5)
				c.Dull, m.Still, o.Body.Vel = true, true, geom.Vec3{}
				b.pass(1)
				speed := -0.1 * math.Sqrt(0.5)
				if name == "vex" {
					speed /= 2
				}
				near(t, fmt.Sprintf("push of a %s, heard: %v", name, wants != 0), cow.Body.Vel.X, speed)
				b.exit(cow, entity.Discarded)
				b.exit(o, entity.Discarded)
			}
		}
	})
}

// A current takes a vex along once in a tick, also when a plugin has sent it somewhere.
func TestVexesInCurrents(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		for i := range int32(8) {
			b.blocks.Fill(i, 64, -4, i, 64, 4, fmt.Sprintf("water[level=%d]", i))
		}
		for _, sent := range []bool{false, true} {
			e, m := b.put("vex", 3.5, 64, 0.5)
			th := b.shoreThought(e)
			m.fluids, th.b.Vel = th.w.space.Immerse(th.b, m.eyes), geom.Vec3{}
			if sent {
				m.mind.want = steering{to: geom.Vec3{X: 3.5, Y: 64, Z: 3.5}, pace: 1, on: true}
			}
			m.kind.goals, m.kind.hunts = nil, nil
			th.live()
			if way := th.b.Pos.X - 3.5; way < 0.01 || way > 0.0141 {
				t.Errorf("sent: %v, it drifts %v blocks", sent, way)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

func TestVexesStarve(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		e, m := b.loadIllager("vex", geom.Vec3{X: 0.5, Y: 70, Z: 0.5}, "life_ticks", int32(10), "bound_pos", []int32{0, 70, 0}, "owner", []int32{1, 2, 3, 4})
		b.again(e)
		b.pass(9)
		equal(t, "health in time", m.Health, float32(14))
		equal(t, "ticks to its death", b.until("it dies", 400, m.Dead), 13*vexStarves+1)
		equal(t, "food for its soul", len(b.dropped()), 0)
		e = b.Spawn(b.level, e.Type, geom.Vec3{X: 0.5, Y: 70, Z: 0.5}, Hatched)
		e.Logic.(*Mob).Stays = true
		b.pass(3000)
		equal(t, "one from an egg", alive(e) && e.Logic.(*Mob).Health == 14, true)
	})
}

func TestVexesAttack(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p := b.raidWatcher(0.5, 20.5)
		b.blocks.Fill(4, 64, -20, 6, 90, 20, "stone")
		e, m := b.put("evoker", 14.5, 64, 0.5)
		m.Nature.(*Caster).from = [evokerCodes]int32{1: 1 << 20, 2: 1 << 20}
		cow, _ := b.put("cow", 9.5, 64, 0.5)
		cow.Logic.(*Mob).Still = true
		vex, n := b.put("vex", 14.5, 66, 0.5)
		n.Nature.(*Vex).Owner, n.Nature.(*Vex).Home = e.UUID, &geom.BlockPos{X: 11, Y: 66}
		b.Hurt(vex, Source{Type: b.Damage(mobAttack).Type, By: e}, 1)
		b.pass(4)
		equal(t, "strikes back at its owner", n.mind.target, entity.ID(0))
		b.SetTarget(e, cow, AimByPlugin)
		flag := b.Types.Of(vex.Type, "Vex", "DATA_FLAGS_ID")
		b.until("the vex hunts for its owner", 60, func() bool { return n.mind.target == cow.ID })
		b.until("it charges", 2000, func() bool { return vex.Flag(flag, vexCharging) })
		b.audience.near = nil
		b.until("it hits", 2000, func() bool { return LivingOf(cow).Health < 10 })
		for _, m := range b.audience.near {
			if a, ok := m.(*out.Animation); ok && a.Code == out.SwingMain && a.ID == int32(vex.ID) {
				t.Error("it swings its arm")
			}
		}
		b.until("it rests", 4, func() bool { return !vex.Flag(flag, vexCharging) })
		for range 60 {
			x := b.Spawn(b.level, vex.Type, geom.Vec3{X: -8.5, Y: 64, Z: 0.5}, Conjured)
			equal(t, "has a sword", b.isItem(x.Logic.(*Mob).Gear[MainHand], "minecraft:iron_sword"), true)
			b.raidSlays(x, p)
		}
		equal(t, "swords that vexes drop", b.dropped()["minecraft:iron_sword"], int32(0))
	})
}

// TestVexesStopGlowing has a listener that refuses who hits a vex, which cuts off what the vex has planned in that tick.
func TestVexesStopGlowing(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		q, _ := b.join("Bela", 0.5, 64, 40.5)
		b.env.Listener = &jealous{spare: q.ID}
		e, m := b.put("vex", 6.5, 66, 0.5)
		x, flag := m.Nature.(*Vex), b.Types.Of(e.Type, "Vex", "DATA_FLAGS_ID")
		x.Home = &geom.BlockPos{X: 3, Y: 66}
		well := func() bool {
			b.SetHealth(p.Entity, 20)
			b.SetHealth(e, 14)
			return true
		}
		for range 10 {
			b.until("it charges", 2000, func() bool { return well() && e.Flag(flag, vexCharging) })
			b.until("it hits", 400, func() bool { return well() && !x.charges })
			m.pause = 0
			b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: q.Entity}, 1)
			b.pass(4)
			equal(t, "glows", e.Flag(flag, vexCharging), x.charges)
		}
	})
}

func TestVexesFly(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("vex", 12.5, 64+float64(b.eye(p.Entity)), 0.5)
		x := m.Nature.(*Vex)
		x.to, x.pace = plus(e.Body.Pos, geom.Vec3{X: 100}), 1
		b.pass(1)
		near(t, "falls in its first tick", e.Body.Vel.Y, -0.08*0.98)
		x.pace, e.Body.Vel, e.Body.Pos.X = 0, geom.Vec3{}, 12.5
		b.SetTarget(e, p.Entity, AimByPlugin)
		weightless, _ := e.Meta[b.known.noGravity].(bool)
		equal(t, "weightless", weightless, true)
		x.Home = &geom.BlockPos{X: 6, Y: 70}
		b.until("it charges", 2000, func() bool {
			if x.charges {
				return true
			}
			x.pace, e.Body.Vel, e.Body.Pos = 0, geom.Vec3{}, geom.Vec3{X: 12.5, Y: 64 + float64(b.eye(p.Entity)), Z: 0.5}
			return false
		})
		speed := 0.05
		near(t, "way in the first tick of a charge", 12.5-e.Body.Pos.X, speed)
		for range 10 {
			at := e.Body.Pos.X
			speed = speed*0.91 + 0.05
			b.pass(1)
			near(t, "way in a tick of a charge", at-e.Body.Pos.X, speed)
		}
		b.until("it hits", 40, func() bool { return p.Health < 20 })
		equal(t, "charges after the hit", x.charges, false)
		drifts, charges := 0, 0
		for range 12000 { // 15 to 28 charges in 4000 ticks, by luck
			b.SetHealth(p.Entity, 20)
			bound, was := x.pace, x.charges
			b.pass(1)
			switch {
			case x.charges && !was:
				if charges++; bound > 0 {
					t.Fatal("it charges on its way to another place")
				}
			case x.pace == vexDrift && bound == 0:
				drifts++
			}
		}
		if charges < 45 || drifts < 60 {
			t.Errorf("%d charges and %d drifts", charges, drifts)
		}
	})
}

// --- ravagers -----------------------------------------------------------------------------------------------------------

func TestRavagerAndShields(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, client := b.join("Anna", 0.5, 64, 0.5)
		p.Inventory.Set(inventorySlots[OffHand], b.stack("shield", 1))
		e, m := b.put("ravager", 0.5, 64, 2.6)
		m.Still = true // or it may walk before it bites
		x := m.Nature.(*Ravager)
		b.Look(p.Entity, geom.Rot{})
		b.UseItem(p, true)
		b.pass(8)
		equal(t, "blocks", p.Blocking(), true)
		// How fast it is thrown back when the ravager is stunned and when it is not, and the share of that which its client is told of.
		thrown, told := [2]geom.Vec3{{}, {Y: 0.1216, Z: -4 / 2.1}}, 1.0
		switch data := b.data.Version.Data; {
		case data <= ravagerPushesOn:
			thrown, told = [2]geom.Vec3{{Y: 0.3608, Z: -0.4}, {Y: 0.4, Z: -(4/2.1/2 + 0.4)}}, 0.6*0.91
		case data <= version263:
			told = 0.6 * 0.91
		}
		stuns, pushes := 0, 0
		for range 200 {
			p.pause, p.Body.Vel, p.sway, client.got = 0, geom.Vec3{}, sway{}, nil
			*x = Ravager{}
			p.Inventory.Set(inventorySlots[OffHand], b.stack("shield", 1))
			m.deeds = append(m.deeds[:0], deed{do: strikes, other: p.ID})
			b.amid = true
			b.carryOut(b.level, e.ID)
			equal(t, "ticks of the bite", x.Bite, int32(ravagerBites))
			want := thrown[0]
			if x.Stun == ravagerStuns {
				stuns++
			} else {
				pushes++
				want = thrown[1]
			}
			v := p.Body.Vel
			b.tickPlayer(b.roomOf(p.Entity), p)
			heard, _ := last[*out.EntityVelocity](client.got)
			if heard == nil {
				heard = &out.EntityVelocity{}
			}
			if math.Hypot(v.X-want.X, v.Z-want.Z) > 1e-4 || math.Abs(v.Y-want.Y) > 1e-4 || math.Abs(heard.Vel.Z-want.Z*told) > 1e-4 {
				t.Fatalf("stunned for %d ticks it throws with %v and tells of %v, want %v", x.Stun, v, heard.Vel, want)
			}
		}
		equal(t, "health behind a shield", p.Health, float32(20))
		if stuns < 70 || stuns > 130 || stuns+pushes != 200 {
			t.Errorf("%d stuns and %d pushes of 200", stuns, pushes)
		}
		b.StopUsing(p)
		*x, p.pause = Ravager{}, 0
		m.deeds = append(m.deeds[:0], deed{do: strikes, other: p.ID})
		b.carryOut(b.level, e.ID)
		equal(t, "stunned without a shield", x.Stun, int32(0))
		near(t, "bite", float64(20-p.Health), 12)
	})
}

func TestRavagerRoars(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		e, m := b.put("ravager", 0.5, 64, 0.5)
		x := m.Nature.(*Ravager)
		names := []string{"cow", "pillager", "ravager", "cow"}
		x.Bite = 7
		bite, _ := b.again(e).Int32("AttackTick")
		equal(t, "ticks of the bite in a file", bite, int32(7))
		var others []*entity.Entity
		for i, at := range []geom.Vec3{{X: 4.5, Y: 64, Z: 0.5}, {X: -3.5, Y: 64, Z: 0.5}, {X: 0.5, Y: 64, Z: 4.5}, {X: 7.5, Y: 64, Z: -4.5}} {
			o, n := b.put(names[i], at.X, at.Y, at.Z)
			n.Dull = true
			others = append(others, o)
		}
		rider, passenger := b.put("cow", 0.5, 66, 0.5)
		passenger.Still = true
		equal(t, "rides", b.Seat(rider, e), true)
		b.pass(1)
		x.Stun = 40
		b.again(e)
		heard := func() bool {
			for _, m := range b.audience.near {
				if s, ok := m.(*out.Sound); ok && s.Name == "minecraft:entity.ravager.roar" {
					return true
				}
			}
			return false
		}
		b.audience.near = nil
		equal(t, "ticks of the stun", b.until("it roars", 60, heard), 40)
		equal(t, "moves while it is stunned", flat(e, others[2]), 4.0)
		at := make([]geom.Vec3, len(others))
		for i, o := range others {
			at[i] = o.Body.Pos
			equal(t, "unhurt "+names[i], LivingOf(o).Health, float32(LivingOf(o).Value(b.known.maxHealth)))
		}
		b.pass(ravagerRoars/2 + 1)
		equal(t, "health of the cow", LivingOf(others[0]).Health, float32(4))
		equal(t, "health of the pillager", LivingOf(others[1]).Health, float32(24))
		equal(t, "health of the ravager", LivingOf(others[2]).Health, float32(100))
		equal(t, "health of the cow far away", LivingOf(others[3]).Health, float32(10))
		equal(t, "health of its rider", passenger.Health, float32(4))
		b.pass(40)
		for i, o := range others {
			far := math.Hypot(o.Body.Pos.X-at[i].X, o.Body.Pos.Z-at[i].Z)
			if i == 0 && (far < 7 || far > 9) || i == 1 && (far < 3 || far > 5) || i >= 2 && far != 0 {
				t.Errorf("%s is pushed %v blocks", names[i], far)
			}
		}
	})
}

func TestRavagerBreaksLeaves(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, griefs := range []bool{false, true} {
			b.rules.off["minecraft:mob_griefing"] = !griefs
			b.SetHealth(p.Entity, 20)
			b.blocks.Fill(6, 64, -47, 7, 68, 47, "oak_leaves[persistent=true]")
			b.blocks.Fill(9, 63, -5, 9, 63, 5, "farmland")
			b.blocks.Fill(9, 64, -5, 9, 64, 5, "wheat[age=7]")
			e, _ := b.put("ravager", 12.5, 64, 0.5)
			b.SetTarget(e, p.Entity, AimByPlugin)
			top := 64.0
			for range 200 {
				b.pass(1)
				top = max(top, e.Body.Pos.Y)
			}
			equal(t, "bites behind leaves", p.Health < 20, griefs)
			equal(t, "jumps although it tears down what stops it", griefs && top > 64, false)
			wheat := b.dropped()["minecraft:wheat"]
			equal(t, "wheat on the ground", wheat > 0, griefs)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestRavagerAndPlants(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		at := geom.BlockPos{X: 3, Y: 64, Z: 2}
		for _, w := range []struct {
			plant, left string
			z           float64
			drops, runs bool
			wheat       int32
		}{
			{"wheat[age=7]", "air", 0.9, true, true, 1}, {"wheat[age=7]", "air", 0.9, false, true, 0}, {"oak_leaves[persistent=true]", "oak_leaves", 0.9, true, true, 0},
			{"oak_leaves[persistent=true,waterlogged=true]", "water", 2.5, true, true, 0}, {"wheat[age=7]", "wheat", 0.9, true, false, 0},
		} {
			b.rules.off["minecraft:block_drops"] = !w.drops
			b.blocks.Fill(3, 63, 2, 3, 63, 2, "farmland")
			b.blocks.Fill(3, 64, 2, 3, 64, 2, w.plant)
			before := b.dropped()["minecraft:wheat"]
			var pair []*entity.Entity
			for range 2 {
				e, m := b.put("ravager", 0.9, 64, w.z)
				m.Aloof, m.Still = true, !w.runs
				pair = append(pair, e)
			}
			for range 4 {
				for _, e := range pair {
					b.SetVelocity(e, geom.Vec3{X: 0.4})
				}
				b.pass(1)
			}
			state, _ := b.blocks.Get(at)
			equal(t, "left of "+w.plant, b.data.BlockOf(state).Key, key.MC(w.left))
			equal(t, "wheat of "+w.plant, b.dropped()["minecraft:wheat"]-before, w.wheat)
			for _, e := range pair {
				b.exit(e, entity.Discarded)
			}
		}
	})
}

func TestRavagerJumps(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		b.blocks.Fill(3, 64, -5, 3, 66, 5, "stone")
		e, _ := b.put("ravager", 1.5, 64, 0.5)
		b.until("it jumps at a wall", 20, func() bool {
			b.SetVelocity(e, geom.Vec3{X: 0.4, Y: min(e.Body.Vel.Y, 0.5)})
			return e.Body.Pos.Y > 64.3
		})
	})
}

func TestRavagerHurries(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 40.5)
		e, m := b.put("ravager", 0.5, 64, 0.5)
		b.SetMode(p, Creative)
		speed := func() float64 { return m.Value(b.known.speed) }
		b.pass(20)
		near(t, "speed", speed(), 0.3)
		b.SetMode(p, Survival)
		b.illagerSight(e, 64)
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.pass(1)
		equal(t, "speed at first", speed() > 0.3 && speed() < 0.31, true)
		b.pass(60)
		near(t, "speed with a target", speed(), 0.35)
		m.Nature.(*Ravager).Stun = 100
		b.pass(2)
		near(t, "speed while it is stunned", speed(), 0)
		b.SetTarget(e, nil, AimByPlugin)
		b.pass(80)
		equal(t, "sees somebody while it is stunned", m.mind.target, entity.ID(0))
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 30.5}})
		b.until("it sees the player again", 100, func() bool { return m.mind.target == p.ID })
		b.SetMode(p, Creative)
		b.until("it is as slow as before", 100, func() bool { return speed() == ravagerWalks })
	})
}

func TestRavagerLosesRidersInWater(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		for deep, sheds := range map[int32]bool{1: false, 3: true} {
			b.blocks.Fill(-4, 62, -4, 4, 65, 4, "air")
			b.blocks.Fill(-4, 62, -4, 4, 61+deep, 4, "water")
			b.blocks.Fill(-4, 61, -4, 4, 61, 4, "stone")
			e, _ := b.put("ravager", 0.5, 62, 0.5)
			o, _ := b.put("pillager", 0.5, 64, 0.5)
			equal(t, "rides", b.Seat(o, e), true)
			b.pass(3)
			equal(t, "falls off", o.Vehicle == 0, sheds)
			b.exit(o, entity.Discarded)
			b.exit(e, entity.Discarded)
		}
	})
}

// --- all together -------------------------------------------------------------------------------------------------------

func TestIllagersDoNotAllocate(t *testing.T) {
	for _, mode := range []Mode{Survival, Creative} {
		for _, name := range append([]string{"vex"}, raiderNames...) {
			b := newPackLab(t, "26.4.1", &testSky{darkness: night})
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			b.SetMode(p, mode)
			b.blocks.Fill(-20, 64, 4, 20, 64, 4, "oak_leaves")
			b.put("sheep", 3.5, 64, 9.5)
			var all []*Mob
			for i := range 60 {
				e, m := b.put(name, float64(i%10*3)-14.5, 64, float64(i/10*3)-8.5)
				if i%2 == 0 {
					b.patrols(e, i == 0, &geom.BlockPos{X: 300, Y: 64})
				}
				all = append(all, m)
			}
			b.pass(100)
			b.SetHealth(p.Entity, 20)
			m, tk := motion{b.Entities}, &tick.Tick{Levels: []*tick.Level{b.level}}
			var chunks []geom.ChunkPos
			for i := range int32(64) {
				chunks = append(chunks, geom.ChunkPos{X: i&7 - 4, Z: i>>3 - 4})
			}
			var intents []tick.Intent
			round := func() {
				intents = m.Compute(tk, 0, tick.RegionKey{}, chunks, intents[:0])
				for i := range intents {
					if in := &intents[i]; in.Kind == tick.MoveEntity && !b.applyMove(tk, b.level, in) {
						b.commitMove(tk, b.level, in)
					}
				}
				for _, m := range all {
					m.deeds = m.deeds[:0]
				}
			}
			for range 300 {
				round()
			}
			equal(t, "allocations of "+name, testing.AllocsPerRun(200, round), 0.0)
		}
	}
}

// TestIllagersOnAnyNumberOfWorkers runs a battle in the real engine. With the race detector it finds goals that write.
func TestIllagersOnAnyNumberOfWorkers(t *testing.T) {
	battle := func(workers int) (after map[entity.ID]string) {
		b := newPackLab(t, "26.4.1", &testSky{darkness: night})
		b.blocks.Fill(-20, 64, 12, 20, 66, 13, "oak_leaves")
		arena, err := offheap.New[world.Class, world.Ref](4<<20, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer arena.Close()
		pool := work.NewPool(workers)
		defer pool.Close()
		e := tick.New(tick.Options{
			Clock: noWait(), Pool: pool, Plugins: &fake.Plugins{}, Slots: arena,
			Online: func() int { return 0 }, Log: testLog{t},
		})
		e.AddLevel(b.level)
		b.Install(e, workers)
		b.rules.off["minecraft:spawn_mobs"] = true
		b.join("Anna", 0.5, 64, 0.5)
		b.join("Bert", -30.5, 64, 20.5)
		for i := range 90 {
			name := []string{"witch", "pillager", "vindicator", "evoker", "illusioner", "ravager", "villager", "iron_golem", "sheep"}[i%9]
			o, _ := b.put(name, float64(i*7%80)-39.5, 64, float64(i*13%80)-39.5)
			if x := RaiderOf(o); x != nil {
				b.finish(o, b.level, Summoned)
				switch i % 4 {
				case 0:
					b.patrols(o, i%8 == 0, &geom.BlockPos{X: 30, Y: 64, Z: 30})
				case 1:
					b.Enlist(o, 1, 1)
					x.Goal = &geom.BlockPos{X: 0, Y: 64, Z: 0}
				}
			}
		}
		done := 0
		e.AddEnd(system{"count", func(*tick.Tick) {
			if done++; done == 100 {
				after = map[entity.ID]string{}
				for o := range b.level.Ents.(*entity.Index).All() {
					after[o.ID] = nbt.Format(b.Save(o))
					if m, ok := o.Logic.(*Mob); ok {
						after[o.ID] += fmt.Sprint(o.Body, m.mind)
					}
				}
				e.Stop("done")
			}
		}})
		if err := e.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		return after
	}
	one, many := battle(1), battle(6)
	equal(t, "beings with six workers", len(many), len(one))
	for id, o := range one {
		if many[id] != o {
			t.Fatalf("with one worker:\n%s\nwith six:\n%s", o, many[id])
		}
	}
	if len(one) < 60 {
		t.Errorf("only %d beings are left", len(one))
	}
}

func TestRavagersThrowTheClosestFarthest(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		e, m := b.put("ravager", 0.5, 64, 0.5)
		for _, c := range []struct {
			kind string
			far  float64
		}{{"pillager", 2.5}, {"pillager", 4}, {"iron_golem", 3}} {
			o, n := b.put(c.kind, 0.5+c.far, 64, 0.5)
			n.Still = true
			n.Base(b.known.speed)
			ravagerShakes(b.Entities, e, m, nil)
			near(t, "push of a "+c.kind, o.Body.Vel.X, 4/c.far)
			near(t, "lift of a "+c.kind, o.Body.Vel.Y, 0.2)
			b.exit(o, entity.Discarded)
		}
		p, _ := b.join("Anna", 3.5, 64, 0.5)
		ravagerShakes(b.Entities, e, m, nil)
		near(t, "push of a player", p.Body.Vel.X, 0.4)
		near(t, "lift of a player", p.Body.Vel.Y, 0.3608)
		equal(t, "stays", m.Nature.(*Ravager).Stun, int32(0))
	})
}

// A ravager stands still from the tick on in which it bites, for ten ticks with that one.
func TestRavagerStopsToBite(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("ravager", -6.5, 64, 0.5)
		b.SetTarget(e, p.Entity, AimByPlugin)
		x := m.Nature.(*Ravager)
		var pace float64
		b.until("it bites", 200, func() bool {
			if x.Bite == 0 {
				pace = e.Body.Vel.X
			}
			return x.Bite > 0
		})
		equal(t, "health of the bitten", p.Health < 20, true)
		equal(t, "ticks that are left", x.Bite, int32(ravagerBites-1))
		if v := e.Body.Vel.X / pace; v < 0.75 || v > 0.8 { // 0.6 of it and one more step
			t.Errorf("%v of its speed is left", v)
		}
		equal(t, "ticks until it walks", b.until("it is ready", 20, func() bool { return x.Bite == 0 }), ravagerBites-1)
	})
}

// A bite takes all speed, and then it comes back bit by bit. Steps that begin meanwhile are neither given up at once nor kept for good.
func TestRavagersGoOnAfterBites(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(0.5, 20.5)
		e, m := b.put("ravager", 0.5, 64, 0.5)
		x := m.Nature.(*Ravager)
		m.SetBase(b.known.speed, 0)
		m.mind.way, x.Bite = append(m.mind.way[:0], geom.BlockPos{X: 1, Y: 64}), ravagerBites
		th, ticks := b.shoreThought(e), 0
		for ; th.walking() && ticks < 2000; ticks++ {
			if x.Bite > 0 {
				x.Bite--
			} else {
				m.SetBase(b.known.speed, m.Base(b.known.speed)*(1-ravagerEases)+ravagerRuns*ravagerEases)
			}
			th.ravagerTires(x)
		}
		least, most := 109, 111
		if b.data.Version.Data <= version263 {
			least, most = 179, 183 // 60 / 0.35 and the bite
		}
		if ticks < least || ticks > most {
			t.Errorf("it gives up the step after %d ticks", ticks)
		}
	})
}

// A ravager that bites somebody who walks around it does not stop for long.
func TestRavagersFollowWhomTheyBite(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 3.5, 64, 0.5)
		e, m := b.put("ravager", 0.5, 64, 0.5)
		b.SetTarget(e, p.Entity, AimByPlugin)
		x, bites, lost := m.Nature.(*Ravager), 0, 0
		for i := range 1200 {
			b.SetHealth(p.Entity, 20)
			b.SetVelocity(p.Entity, geom.Vec3{})
			turn := float64(i) / 40
			b.Walk(p, geom.Vec3{X: 0.5 + 6*math.Cos(turn), Y: 64, Z: 0.5 + 6*math.Sin(turn)}, true)
			was := x.Bite
			b.pass(1)
			if x.Bite > was {
				bites++
			}
			if x.Bite == 0 && len(m.mind.way) == 0 {
				lost++
			}
		}
		if bites < 10 || lost > 40 {
			t.Errorf("%d bites, and %d ticks without a way", bites, lost)
		}
	})
}

// A ravager looks only every 20 ticks whether there is somebody to go to.
func TestRavagersSetOffTogether(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 12.5, 64, 0.5)
		for _, wait := range []int{4, 9, 14} {
			e, m := b.put("ravager", 0.5, 64, 0.5)
			m.mind.target = 0
			b.env.Listener = &raidPicky{refuse: true}
			b.pass(wait)
			b.env.Listener = Quiet{}
			b.SetTarget(e, p.Entity, AimByPlugin)
			if n := wait + b.until("it sets off", 40, func() bool { return e.Body.Vel.X > 0.05 }); n < 20 || n > 24 {
				t.Errorf("with a target after %d ticks it sets off after %d", wait, n)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// The way of a ravager leads through hedges, but it steps on top of them. There it is held up until it gives up that step of its way.
func TestHedgesHoldRavagersUp(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 24.5, 64, 0.5)
		b.blocks.Fill(8, 64, -15, 8, 64, 15, "oak_leaves[persistent=true]")
		b.blocks.Fill(11, 64, -15, 11, 64, 15, "azalea_leaves[persistent=true]")
		e, _ := b.put("ravager", 1.5, 64, 0.5)
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.until("it is on the hedge", 60, func() bool { return e.Body.Pos.Y == 65 })
		first := b.until("it goes on", 400, func() bool { return e.Body.Pos.X > 9.5 })
		least, most := 100, 150
		if b.data.Version.Data <= version263 {
			least, most = 290, 390
		}
		if first < least || first > most {
			t.Errorf("the first hedge holds it for %d ticks", first)
		}
		if n := b.until("it goes on again", 1500, func() bool { return e.Body.Pos.X > 10.5 }); n < 95 {
			t.Errorf("both hedges together hold it for %d ticks", n)
		}
	})
}

// A wall that appears between a ravager and somebody who stands still stops it one step before the wall.
func TestWallsStopRavagers(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 20.5, 64, 0.5)
		e, _ := b.put("ravager", 0.5, 64, 0.5)
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.until("it is on its way", 60, func() bool { return e.Body.Pos.X > 2 })
		b.pass(15)
		b.blocks.Fill(15, 64, -4, 15, 67, 4, "stone")
		was, high := 0.0, 0.0
		b.until("it stops", 65, func() bool {
			pace := e.Body.Pos.X - was
			was, high = e.Body.Pos.X, max(high, e.Body.Pos.Y)
			return pace < 0.05
		})
		if x := e.Body.Pos.X; x < 12.6 || x > 13.2 || high > 64 {
			t.Errorf("it stops at %v and has been at a height of %v", x, high)
		}
	})
}

// A wide being that stands on the edge of a block begins its way on that block, not in the air next to it.
func TestWideMobsBeginWhereTheyStand(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 12.5, 64, 0.5)
		b.blocks.Fill(0, 64, -4, 0, 64, 4, "stone")
		e, m := b.put("ravager", 1.4, 65, 0.5)
		b.pass(2)
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.until("it has a way", 40, func() bool { return len(m.mind.way) > 0 })
		equal(t, "first step", m.mind.way[0].X, 1)
	})
}

// A wide being gets out of a corner on any side, although only its own corner fits there, and goes straight on along a wall.
func TestWideMobsLeaveCorners(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		b.raidWatcher(5.5, 30.5)
		for _, wall := range []string{"stone", "oak_fence"} {
			b.blocks.Fill(-1, 64, -1, 10, 66, 10, wall)
			b.blocks.Fill(0, 64, 0, 9, 66, 9, "air")
			for _, name := range []string{"ravager", "iron_golem", "horse", "spider", "hoglin"} {
				for i := range 5 {
					e, m := b.put(name, 5, 64, 5)
					b.kinds[e.Type].goals, b.kinds[e.Type].hunts = nil, nil
					half := float64(e.Body.Size.Width) / 2
					at, to := geom.Vec3{X: half, Y: 64, Z: half}, geom.Vec3{X: 5, Y: 64, Z: 5}
					if i&1 != 0 {
						at.X = 10 - half
					}
					if i&2 != 0 {
						at.Z = 10 - half
					}
					if i == 4 {
						at, to = geom.Vec3{X: 10 - half, Y: 64, Z: 8}, geom.Vec3{X: 10 - half, Y: 64, Z: 2}
					}
					b.Move(e, Place{Level: b.level, Pos: at})
					b.pass(3)
					found := b.Send(e, to, 1, 1)
					if way := m.mind.way; i == 4 && (len(way) == 0 || way[0].X != 8 || way[0].Z > 7) {
						t.Errorf("%s beside %s sets off with %v", name, wall, way)
					}
					b.pass(200)
					if far := math.Hypot(e.Body.Pos.X-at.X, e.Body.Pos.Z-at.Z); !found || far < 3 {
						t.Errorf("%s between %s at %v finds a way: %v, and gets %.2f blocks far", name, wall, at, found, far)
					}
					b.exit(e, entity.Discarded)
				}
			}
		}
	})
}

// Whoever has circled around its target slides on to the same side, slower and slower, while it casts a spell or has nobody to shoot at any more.
func TestWhoCirclesSlidesOn(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 8.5, 64, 0.5)
		e, m := b.put("illusioner", 0.5, 64, 0.5)
		m.Gear[MainHand] = b.stack("bow", 1)
		x := m.Nature.(*Caster)
		for i := range x.from {
			x.from[i] = 1000 // no spells
		}
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.until("it circles", 100, func() bool { return m.mind.strafe > 5 })
		b.SetMode(p, Creative)
		b.SetTarget(e, nil, AimByPlugin)
		b.pass(8)
		first := math.Hypot(e.Body.Vel.X, e.Body.Vel.Z)
		b.pass(16)
		later := math.Hypot(e.Body.Vel.X, e.Body.Vel.Z)
		if share := later / first; first < 0.04 || share < 0.68 || share > 0.78 { // 0.98 to the power of 16 is 0.72
			t.Errorf("it slides by %v blocks per tick, and by %v 16 ticks later", first, later)
		}
	})
}

// Evokers run away from players who are less than 8 blocks away.
func TestEvokersRunAway(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, far := range []float64{7.7, 8.3} {
			e, m := b.put("evoker", 0.5+far, 64, 0.5)
			for range 200 {
				at := e.Body.Pos
				b.SetHealth(p.Entity, 20)
				b.pass(1)
				if m.mind.feared != 0 {
					break
				}
				e.Body.Pos = at // it does not stroll away
			}
			equal(t, fmt.Sprintf("runs away from %v blocks", far), m.mind.feared != 0, far < 8)
			b.exit(e, entity.Discarded)
		}
	})
}

// Illagers walk around half as often as others.
func TestIllagersStrollSeldom(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		// Give them solid ground throughout the seven blocks below that they sample for a stroll.
		b.blocks.Fill(-48, 57, -48, 48, 62, 48, "bedrock")
		b.raidWatcher(0.5, 0.5)
		count := func(name string) float64 {
			rest, starts := 0, 0
			for range 3 {
				var list []*entity.Entity
				for i := range 36 {
					e, _ := b.put(name, float64(i%6*7-17), 64, float64(i/6*7-17))
					list = append(list, e)
				}
				for range 1200 {
					for _, e := range list {
						if m := e.Logic.(*Mob); len(m.mind.way) == 0 || m.mind.at >= len(m.mind.way) {
							rest++
						} else if m.mind.since == b.clock-1 {
							starts++
						}
					}
					b.pass(1)
				}
				for _, e := range list {
					b.exit(e, entity.Discarded)
				}
			}
			return float64(rest) / float64(starts)
		}
		if n := count("vindicator"); n < 180 || n > 330 {
			t.Errorf("a vindicator rests for %v ticks", n)
		}
		if n := count("cow"); n < 90 || n > 165 {
			t.Errorf("a cow rests for %v ticks", n)
		}
	})
}

// Leaves that it has torn down let a ravager go on to where it wanted to, although it has given up whom it cannot see any more.
func TestRavagerGoesOnBehindLeaves(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.blocks.Fill(6, 64, -20, 6, 66, 20, "oak_leaves[persistent=true]")
		b.blocks.Fill(3, 64, -20, 3, 66, 20, "oak_leaves[persistent=true]")
		e, m := b.put("ravager", 12.5, 64, 0.5)
		k := *m.kind
		k.goals = slices.DeleteFunc(slices.Clone(k.goals), func(g goal) bool { return strings.HasSuffix(g.name, "stroll") })
		m.kind = &k
		b.SetTarget(e, p.Entity, AimByPlugin)
		m.mind.lost = 0
		torn := func() bool {
			state, _ := b.blocks.Get(geom.BlockPos{X: 6, Y: 64, Z: 0})
			return state == 0
		}
		b.until("it tears the first leaves down", 100, torn)
		b.env.Listener = &raidPicky{refuse: true}
		b.SetTarget(e, nil, AimByPlugin)
		m.mind.target = 0
		n := b.until("it stands", 20, func() bool { return len(m.mind.way) == 0 && math.Abs(e.Body.Vel.X) < 0.004 })
		if n += b.until("it goes on", 40, func() bool { return e.Body.Vel.X < -0.04 }); n < 20 || n > 22 {
			t.Errorf("it goes on after %d ticks", n)
		}
		at := e.Body.Pos.X
		b.pass(10)
		if far := at - e.Body.Pos.X; far < 1.4 {
			t.Errorf("it gets %v blocks far in 10 ticks", far)
		}
	})
}

// While many look for their ways, a ravager behind leaves waits for its turn.
func TestRavagerWaitsForItsTurn(t *testing.T) {
	if race.Enabled {
		t.Skip("every being has turns of its own in computeApart")
	}
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		e, m := b.put("ravager", 8.5, 64, 0.5)
		pig, busy := b.put("pig", 14.5, 64, 14.5)
		m.mind.goal, m.mind.pace = geom.Vec3{X: -8.5, Y: 64, Z: 0.5}, 1
		m.Nature.(*Ravager).again = b.clock + 1
		for range 10 {
			busy.mind.refused, busy.mind.toll = pig.Age+1, 1<<20
			b.pass(1)
		}
		b.until("it goes on", 20, func() bool { return e.Body.Vel.X < -0.05 })
	})
}

// What files say of patrols: everybody whether it belongs to one, and where to also after it has left.
func TestPatrolsAreSaved(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		goal := []int32{30, 64, 40}
		e, _ := b.put("pillager", 0.5, 64, 0.5)
		c := b.Save(e)
		for _, name := range []string{"Patrolling", "PatrolLeader"} {
			on, known := c.Bool(name)
			equal(t, name, [2]bool{on, known}, [2]bool{false, true})
		}
		e, _ = b.loadIllager("pillager", geom.Vec3{X: 4.5, Y: 64, Z: 0.5}, "Patrolling", int8(0), "patrol_target", goal)
		to, _ := b.Save(e).Get("patrol_target")
		equal(t, "place", fmt.Sprint(to), fmt.Sprint(goal))
	})
}

// A wide being begins its way in the block that its middle is in, not in the one of its corner.
func TestWideMobsSetOffStraight(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 12.5, 64, 0.5)
		e, m := b.put("ravager", 0.5, 64, 0.3)
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.until("it is on its way", 60, func() bool { return e.Body.Pos.X > 1.5 })
		if at := m.mind.way[0]; at.Z != 0 || e.Body.Pos.Z < 0.4 {
			t.Errorf("its way begins at %v, and it is at %v", at, e.Body.Pos)
		}
	})
}

// A wide mob is there when it is in the middle of the block, though it aims at the corner.
func TestWideMobsKeepPushing(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, _ := b.put("ravager", -6.5, 64, 0.5)
		b.SetTarget(e, p.Entity, AimByPlugin)
		moved := 0
		for i := range 300 {
			b.SetHealth(p.Entity, 20)
			at := e.Body.Pos
			if b.pass(1); i >= 100 && math.Hypot(e.Body.Pos.X-at.X, e.Body.Pos.Z-at.Z) > 0.003 {
				moved++
			}
		}
		if moved < 120 {
			t.Errorf("it moves in %d of 200 ticks next to its target", moved)
		}
	})
}

// A pillager sees its target for a few ticks before it loads, and keeps a loaded crossbow for the next one.
func TestPillagersKeepTheirShot(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("pillager", 6.5, 64, 0.5)
		loaded := b.withPart(b.stack("crossbow", 1), loadedPart, nbt.NewList(nbt.CompoundKind, b.env.Items.Encode(b.stack("arrow", 1))))
		b.rearm(e, m, MainHand, loaded)
		b.SetTarget(e, p.Entity, AimByPlugin)
		cranks := func() bool { return e.Flag(b.known.living, usesItem) }
		if n := b.until("it loads", 20, cranks); n < crossbowSure || n > crossbowSure+2 {
			t.Errorf("it loads after %d ticks", n)
		}
		b.rearm(e, m, OffHand, b.stack("arrow", 5))
		before := count[*out.Equipment](b.audience.near) + count[*out.Equipment](b.audience.watchers)
		equal(t, "ticks to load", b.until("it has loaded", 60, func() bool { return !cranks() }), 25)
		equal(t, "arrows left", m.Gear[OffHand].Count, 5)
		equal(t, "messages about both hands", count[*out.Equipment](b.audience.near)+count[*out.Equipment](b.audience.watchers)-before, 0)
		equal(t, "shots of a crossbow that was loaded", len(b.of("arrow")), 0)
		b.SetTarget(e, nil, AimByPlugin)
		b.SetMode(p, Creative)
		b.pass(60)
		equal(t, "loads without a target", cranks(), false)
		b.SetMode(p, Survival)
		b.SetTarget(e, p.Entity, AimByPlugin)
		if n := b.until("it shoots", 45, func() bool { return len(b.of("arrow")) > 0 }); n > 42 {
			t.Errorf("it shoots after %d ticks", n)
		}
		equal(t, "loads again before the shot", cranks(), false)
	})
}

// Who has just been struck does not chatter.
func TestStruckEvokersOnlyCryOut(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 3.5, 64, 0.5)
		e, m := b.put("evoker", 0.5, 64, 0.5)
		m.SetBase(b.known.maxHealth, 1000)
		m.SetBase(b.data.ID("minecraft:attribute", "minecraft:knockback_resistance"), 1)
		b.SetHealth(e, 1000)
		b.audience.near = nil
		for i := range 900 {
			if i%10 == 0 {
				b.Hurt(e, Source{Type: b.Damage(mobAttack).Type, By: p.Entity}, 1)
			}
			b.pass(1)
		}
		equal(t, "cries", len(b.soundsOf("entity.evoker.hurt")), 90)
		equal(t, "calls", len(b.soundsOf("entity.evoker.ambient")), 0)
	})
}

// All crossbows that mobs load share what has been heard.
func TestCrossbowsAreHeard(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		heard := func(crowd []*Mob, bows []*entity.Entity) (start, middle int) {
			b.audience.near = nil
			for i := int32(25); i > 0; i-- {
				for n, m := range crowd {
					m.mind.aiming = i - 1 + int32(n)*6
					if m.mind.aiming < 25 {
						strains(b.Entities, bows[n], m, nil)
					}
				}
			}
			for _, m := range b.audience.near {
				if s, ok := m.(*out.Sound); ok && s.Name == "minecraft:item.crossbow.loading_start" {
					start++
				} else if ok && s.Name == "minecraft:item.crossbow.loading_middle" {
					middle++
				}
			}
			return start, middle
		}
		var crowd []*Mob
		var all []*entity.Entity
		for i := range 2 {
			e, m := b.put("pillager", float64(2*i), 64, 0.5)
			b.rearm(e, m, MainHand, b.stack("crossbow", 1))
			crowd, all = append(crowd, m), append(all, e)
		}
		start, middle := heard(crowd[:1], all[:1])
		equal(t, "sounds of one", [2]int{start, middle}, [2]int{1, 1})
		if start, _ = heard(crowd, all); start < 3 {
			t.Errorf("two are heard %d times", start)
		}
	})
}

// TestDatapacksDecideAboutGear has endermen whose axe is lucky, and pillagers and skeletons with what nobody else has.
func TestDatapacksDecideAboutGear(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		read := b.data.Files
		t.Cleanup(func() { b.data.Files = read })
		b.data.Files = func(path string) ([]byte, bool) {
			single := func(spell string, level int) ([]byte, bool) {
				return fmt.Appendf(nil, `{"type":"minecraft:single","enchantment":"minecraft:%s","level":%d}`, spell, level), true
			}
			switch path {
			case "data/minecraft/enchantment_provider/enderman_loot_drop.json":
				return single("fortune", 3)
			case "data/minecraft/enchantment_provider/pillager_spawn_crossbow.json":
				return single("unbreaking", 2)
			case "data/minecraft/enchantment_provider/mob_spawn_equipment.json":
				return single("silk_touch", 1)
			}
			return read(path)
		}
		b.smith.learn(b.Entities)
		e, m := b.put("enderman", 0.5, 64, 0.5)
		x := m.Nature.(*Enderman)
		for block, want := range map[string][2]any{"diamond_ore": {"minecraft:diamond", true}, "grass_block": {"minecraft:dirt", false}} {
			x.Carries = b.state(block)
			more := false
			for range 100 {
				drops := x.contents(b.Entities, e)
				if len(drops) != 1 || string(b.data.Items[drops[0].Item].Key) != want[0] {
					t.Fatalf("%s gives %+v", block, drops)
				}
				more = more || drops[0].Count > 1
			}
			equal(t, block+" gives more than one", any(more), want[1])
		}
		found := map[key.Key]int32{}
		for range 4000 {
			e := b.Spawn(b.level, b.Types.ID("minecraft:pillager"), geom.Vec3{X: 1.5, Y: 64, Z: 1.5}, Summoned)
			for _, l := range b.smith.spells.On(e.Logic.(*Mob).Gear[MainHand]) {
				found[b.data.Reg[enchant.Registry].Key(l.ID)] = l.Level
			}
			b.exit(e, entity.Discarded)
		}
		equal(t, "enchantments of pillagers", fmt.Sprint(found), "map[minecraft:unbreaking:2]")
		st := b.smith.spells.On(b.imbue(ofMonster, b.stack("bow", 1), 1))
		equal(t, "a bow", len(st) == 1 && b.data.Reg[enchant.Registry].Key(st[0].ID) == "minecraft:silk_touch", true)
	})
}
