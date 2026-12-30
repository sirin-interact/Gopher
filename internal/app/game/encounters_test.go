package game

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

var raiders = []key.Key{"minecraft:pillager", "minecraft:vindicator", "minecraft:evoker", "minecraft:witch", "minecraft:ravager"}

// again stops the server and starts one that ticks much faster and keeps the chunks of one dimension. look sees the files in between.
func (r *rig) again(home key.Key, look func()) (*rig, *host) {
	r.Helper()
	r.stop(0)
	if look != nil {
		if _, err := r.disk.levels.Open(r.Context()); err != nil {
			r.Fatal(err)
		}
		look()
		if err := r.disk.levels.Close(); err != nil {
			r.Fatal(err)
		}
	}
	if d := r.disk; d.chunks.home != home {
		d.chunks.home, d.chunks.images, d.chunks.mobs = home, map[geom.ChunkPos]*world.Image{}, map[geom.ChunkPos][]*nbt.Compound{}
	}
	r.disk.haste, r.disk.levels.Info.Difficulty = 20, 1
	h := &host{own: "greet"}
	fast := startWithHost(r.T, r.disk, h, func(o *Options) { o.Component, o.Statistics = r.opt.Component, true })
	go func() { // a server that sleeps until the next tick does not know of the hurry
		for ; fast.Context().Err() == nil; time.Sleep(time.Millisecond) {
			fast.server.Engine().Post(func() {})
		}
	}()
	return fast, h
}

// comes joins somebody whom nothing hurts, in a land without other mobs.
func (r *rig) comes(name string) (*client, *person) {
	r.Helper()
	c := r.join(name)
	who := c.person()
	r.do(func() {
		who.body.Abilities.Invulnerable = true
		for _, l := range r.lands {
			(rules{r.Game}).SetRule(l.level, "minecraft:spawn_mobs", 0)
		}
	})
	return c, who
}

// those returns everybody of some types in a dimension.
func (r *rig) those(in key.Key, names ...key.Key) (list []*entity.Entity) {
	r.Helper()
	r.do(func() {
		for e := range r.landNamed(in).level.Ents.(*entity.Index).All() {
			if slices.Contains(names, r.data.Entities[e.Type].Key) {
				list = append(list, e)
			}
		}
	})
	return list
}

func (r *rig) strike(by *person, e *entity.Entity, points float32) {
	r.Helper()
	r.do(func() {
		if e.Removed == entity.Alive {
			r.entities.Hurt(e, entities.Source{Type: r.entities.Damage("minecraft:player_attack").Type, By: by.body.Entity, Direct: by.body.Entity}, points)
		}
	})
}

func (r *rig) health(e *entity.Entity) (points float32) {
	r.Helper()
	r.do(func() { points = entities.LivingOf(e).Health })
	return points
}

func (r *rig) tallied(p *person, kind, name key.Key) (n int32) {
	r.Helper()
	r.do(func() { n = p.tally.get(kind, name, r.now) })
	return n
}

// experience is what a person has and what lies around in a dimension.
func (r *rig) experience(p *person, in key.Key) (points int32) {
	r.Helper()
	orbs := r.those(in, "minecraft:experience_orb")
	r.do(func() {
		points = p.body.XP.Total
		for _, e := range orbs {
			if e.Removed == entity.Alive {
				points += e.Logic.(*entities.Orb).Value * e.Logic.(*entities.Orb).Count
			}
		}
	})
	return points
}

// bars returns the titles of the bars that a client shows.
func (c *client) bars() (titles []string) {
	c.r.Helper()
	shown := map[[16]byte]string{}
	for _, m := range c.read() {
		if m, ok := m.(*out.BossBar); ok {
			switch m.Op {
			case 0, 3:
				shown[m.ID] = nbt.Format(m.Title.Value)
			case 1:
				delete(shown, m.ID)
			}
		}
	}
	for _, title := range shown {
		titles = append(titles, title)
	}
	return titles
}

func (c *client) clicks(on geom.BlockPos) {
	c.r.Helper()
	c.push(in.UseOn{Pos: on, Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.5}}, in.Swing{})
	c.settle()
}

// wrote complains when a dimension has no file of a name.
func (r *rig) wrote(in, name key.Key) {
	r.Helper()
	for _, d := range r.disk.levels.Info.Dimensions {
		if d.Key != in {
			continue
		}
		if saved, err := r.disk.levels.Saved(d, name); err != nil || saved == nil {
			r.Errorf("%s is not saved: %v", name, err)
		}
	}
}

func TestRaidOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		r, _ = r.again(overworld, nil)
		a, who := r.comes("Alice")
		r.must("setblock 4 4 4 minecraft:bell")
		r.must("setblock 5 4 4 minecraft:red_bed[facing=north,part=head]")
		r.must("setblock 5 4 5 minecraft:red_bed[facing=north,part=foot]")
		for x := range 3 {
			r.must(fmt.Sprintf(`summon minecraft:villager %d.5 4 1.5 {NoAI:1b,PersistenceRequired:1b,Invulnerable:1b,VillagerData:{profession:"minecraft:farmer",level:2,type:"minecraft:plains"},`+
				`Brain:{memories:{"minecraft:meeting_point":{value:{dimension:"minecraft:overworld",pos:[I;4,4,4]}}}},`+
				`Offers:{Recipes:[{buy:{id:"minecraft:emerald",count:20},sell:{id:"minecraft:bread",count:1},maxUses:10}]}}`, 2+3*x))
		}
		r.must("tp Alice 6.5 4 7.5")
		a.confirm()
		has := func(effect key.Key) (level int32) {
			r.do(func() { level = who.body.Effect(r.data.ID("minecraft:mob_effect", effect)) })
			return level
		}
		r.hold(who, 0, "minecraft:ominous_bottle", 1)
		a.push(in.Use{})
		r.until("the omen", func() bool { return has("minecraft:bad_omen")+has("minecraft:raid_omen") > 0 })

		come := func() (list []*entity.Entity) {
			t.Helper()
			r.until("raiders", func() bool { list = r.those(overworld, raiders...); return len(list) > 0 })
			if titles := a.bars(); len(titles) != 1 || !strings.Contains(titles[0], "event.minecraft.raid") {
				t.Errorf("the client shows %q", titles)
			}
			return list
		}
		fall := func() {
			t.Helper()
			r.until("the end of a wave", func() bool {
				list := r.those(overworld, raiders...)
				for _, e := range list {
					r.strike(who, e, 1e5)
				}
				return len(list) == 0
			})
		}
		come()
		fall()
		second := come()
		r, _ = r.again(overworld, func() { r.wrote(overworld, "minecraft:raids") })
		a, who = r.comes("Alice")
		r.until("the bar", func() bool { return len(a.bars()) == 1 })
		if list := come(); len(list) != len(second) {
			t.Errorf("%d of %d raiders come back", len(list), len(second))
		}
		fall()
		come() // the last one
		fall()
		r.until("the hero", func() bool { return has("minecraft:hero_of_the_village") == 1 })
		r.until("the end of the bar", func() bool { return len(a.bars()) == 0 })
		if r.tallied(who, custom, "minecraft:raid_trigger") != 1 || r.tallied(who, custom, "minecraft:raid_win") != 1 {
			t.Errorf("Alice began %d raids and won %d", r.tallied(who, custom, "minecraft:raid_trigger"), r.tallied(who, custom, "minecraft:raid_win"))
		}

		farmer := r.those(overworld, "minecraft:villager")[0]
		discount := func() (points int32) {
			r.do(func() {
				points = farmer.Logic.(*entities.Mob).Nature.(*entities.Villager).Trader.Offers[0].Discount
			})
			return points
		}
		r.do(func() {
			r.entities.Move(farmer, entities.Place{Level: r.main().level, Pos: plusX(who.body.Body.Pos, 1.5)})
		})
		a.push(in.Interact{Entity: int32(farmer.ID)})
		a.settle()
		if offers := last[*out.Offers](a); offers.List[0].Discount != -6 || discount() != -6 {
			t.Errorf("a hero pays %+v", offers.List)
		}
		a.push(in.CloseContainer{Container: last[*out.OpenScreen](a).Container})
		a.settle()
		if n := discount(); n != 0 {
			t.Errorf("others pay %d more", n)
		}
	})
}

// TestBarOfAWitherOfEveryVersion goes so far away that the client forgets the wither, but not the server.
func TestBarOfAWitherOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		a, _ := r.comes("Alice")
		r.must("tp Alice 4.5 4 7.5")
		a.confirm()
		r.must("summon minecraft:wither 4.5 6 4.5 {NoAI:1b}")
		r.until("the bar", func() bool { return len(a.bars()) == 1 })
		r.must("tp Alice 100.5 4 7.5")
		a.confirm()
		r.until("the end of the bar", func() bool { return len(a.bars()) == 0 })
		if n := len(r.those(overworld, "minecraft:wither")); n != 1 {
			t.Errorf("%d withers are there", n)
		}
	})
}

func TestWitherOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		r, h = r.again(overworld, nil)
		a, who := r.comes("Alice")
		r.must("gamerule minecraft:mob_griefing false")
		births := hear[event.CreatureSpawn](h, nil)
		frame := func(z int) {
			t.Helper()
			r.must(fmt.Sprintf("fill 3 5 %d 5 5 %d minecraft:soul_sand", z, z))
			r.must(fmt.Sprintf("setblock 4 4 %d minecraft:soul_sand", z))
			r.must(fmt.Sprintf("setblock 3 6 %d minecraft:wither_skeleton_skull", z))
			r.must(fmt.Sprintf("setblock 5 6 %d minecraft:wither_skeleton_skull", z))
		}
		only := func() *entity.Entity {
			t.Helper()
			var list []*entity.Entity
			r.until("the wither", func() bool { list = r.those(overworld, "minecraft:wither"); return len(list) == 1 })
			return list[0]
		}
		r.must("tp Alice 4.5 4 7.5")
		a.confirm()
		frame(4)
		r.hold(who, 0, "minecraft:wither_skeleton_skull", 1)
		a.clicks(geom.BlockPos{X: 4, Y: 5, Z: 4})
		boss := only()
		r.do(func() {
			if n := len(*births); n != 1 || (*births)[0].Reason != "BUILD_WITHER" || !who.screen.Inv.Get(0).Empty() {
				t.Errorf("the plugins heard of %+v, Alice holds %+v", *births, who.screen.Inv.Get(0))
			}
		})
		if r.block(geom.BlockPos{X: 4, Y: 5, Z: 4}) != block.Air {
			t.Error("the frame is still there")
		}

		id := boss.UUID
		r, h = r.again(overworld, nil)
		a, who = r.comes("Alice")
		if boss = only(); boss.UUID != id {
			t.Error("there is another wither")
		}
		r.until("the bar", func() bool { return len(a.bars()) == 1 })
		deaths := hear[event.EntityDeath](h, nil)
		most := float32(0)
		r.until("the end of the wither", func() bool {
			most = max(most, r.health(boss))
			r.strike(who, boss, 40)
			a.wait(12)
			return len(r.those(overworld, "minecraft:wither")) == 0
		})
		r.until("the end of the bar", func() bool { return len(a.bars()) == 0 })
		stars := func() (n int32) {
			r.do(func() {
				for i := range who.screen.Inv.Len() {
					if st := who.screen.Inv.Get(i); st.Item == itemOf(r.data, "minecraft:nether_star") {
						n += st.Count
					}
				}
			})
			return n + r.lying("minecraft:nether_star")
		}
		if points := r.experience(who, overworld); most < 200 || stars() != 1 || points != 50 || len(*deaths) != 1 || r.tallied(who, killed, "minecraft:wither") != 1 {
			t.Errorf("a wither with a health of %v leaves %d stars and %d points, the plugins heard of %+v", most, stars(), points, *deaths)
		}

		// A dispenser puts the last skull on another frame.
		frame(12)
		r.must(`setblock 4 6 11 minecraft:dispenser[facing=south]{Items:[{Slot:0b,id:"minecraft:wither_skeleton_skull",count:1}]}`)
		r.must("setblock 4 7 11 minecraft:redstone_block")
		only()
	})
}

func TestDragonOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		r, _ = r.again(theEnd, nil)
		a, who := r.comes("Alice")
		r.must("gamemode creative Alice")
		r.must("effect give Alice minecraft:strength infinite 120")
		put := func(at geom.Vec3) {
			t.Helper()
			r.do(func() {
				who.session.Teleport(session.Place{Level: r.landNamed(theEnd).level, Pos: at, Rot: who.body.Body.Rot}, entities.ThroughEnd)
			})
			a.confirm()
		}
		only := func() *entity.Entity {
			t.Helper()
			var list []*entity.Entity
			r.until("the dragon", func() bool { list = r.those(theEnd, "minecraft:ender_dragon"); return len(list) == 1 })
			r.do(func() { list[0].Logic.(*entities.Mob).Still = true })
			return list[0]
		}
		// hit reaches for the body, which is the third part of a dragon.
		hit := func(e *entity.Entity) {
			t.Helper()
			var at geom.Vec3
			r.do(func() { at = e.Body.Pos })
			put(plusX(at, 2))
			a.wait(15)
			a.push(in.Attack{Entity: int32(e.ID) + 3})
			a.settle()
		}
		put(geom.Vec3{X: 20.5, Y: 4, Z: 0.5})
		dragon := only()
		r.until("the bar", func() bool { return len(a.bars()) == 1 })
		hit(dragon)
		left := r.health(dragon)
		if left <= 0 || left >= 200 {
			t.Errorf("a hit leaves the dragon a health of %v", left)
		}

		id := dragon.UUID
		r, h = r.again(theEnd, func() { r.wrote(theEnd, "minecraft:ender_dragon_fight") })
		a, who = r.comes("Alice")
		deaths := hear[event.EntityDeath](h, nil)
		if dragon = only(); dragon.UUID != id || r.health(dragon) != left {
			t.Errorf("a dragon with a health of %v comes back, it had %v", r.health(dragon), left)
		}
		// The dragon's own chunk may be back before the rest of the fight.
		r.until("the bar after rejoining", func() bool { return len(a.bars()) == 1 })
		r.until("the end of the dragon", func() bool {
			if r.health(dragon) > 1 {
				hit(dragon)
			}
			return len(r.those(theEnd, "minecraft:ender_dragon")) == 0
		})
		r.until("the end of the bar", func() bool { return len(a.bars()) == 0 })
		if points := r.experience(who, theEnd); points != 12000 || len(*deaths) != 1 || r.tallied(who, killed, "minecraft:ender_dragon") != 1 {
			t.Errorf("the dragon leaves %d points, the plugins heard of %+v", points, *deaths)
		}

		end := r.landNamed(theEnd).level
		found := map[key.Key][]geom.BlockPos{}
		look := func(at geom.BlockPos, reach int32) {
			r.do(func() {
				clear(found)
				for x := at.X - reach; x <= at.X+reach; x++ {
					for z := at.Z - reach; z <= at.Z+reach; z++ {
						for y := range int32(100) {
							if s, ok := end.Blocks.Get(geom.BlockPos{X: x, Y: y, Z: z}); ok && s != block.Air {
								name := r.data.BlockOf(s).Key
								found[name] = append(found[name], geom.BlockPos{X: x, Y: y, Z: z})
							}
						}
					}
				}
			})
		}
		look(geom.BlockPos{}, 100)
		gates := found["minecraft:end_gateway"]
		if len(found["minecraft:end_portal"]) != 20 || len(found["minecraft:dragon_egg"]) != 1 || len(gates) != 1 {
			t.Fatalf("the dragon leaves %d blocks of a portal, %d eggs and %d gateways", len(found["minecraft:end_portal"]), len(found["minecraft:dragon_egg"]), len(gates))
		}

		// A crystal on the podium belongs to the next dragon.
		side := block.Add(found["minecraft:dragon_egg"][0], 3, -4, 0)
		r.must("kill @e[type=!minecraft:player]") // nothing can be put on top of what lies there
		put(plusX(middleOf(side), 2))
		r.hold(who, who.body.Held, "minecraft:end_crystal", 1)
		a.clicks(side)
		if n := len(r.those(theEnd, "minecraft:end_crystal")); n != 1 {
			t.Errorf("%d crystals stand on the podium, on %s", n, r.data.BlockOf(r.blockIn(theEnd, side)).Key)
		}

		// The gateway leads far out, and back.
		put(middleOf(gates[0]))
		r.until("the outer islands", func() bool { at := a.at(); return at.X*at.X+at.Z*at.Z > 700*700 })
		a.confirm()
		far := block.At(a.at())
		look(far, 8)
		back := found["minecraft:end_gateway"]
		if len(back) != 1 || back[0].Y != far.Y+9 {
			t.Fatalf("Alice comes to %v, the gateways there are at %v", far, back)
		}
		a.wait(15) // until it takes somebody again
		put(middleOf(back[0]))
		r.until("the way back", func() bool { at := a.at(); return at.X*at.X+at.Z*at.Z < 110*110 })
		if at := a.at(); at.Y != 4 {
			t.Errorf("Alice comes back to %v", at)
		}
	})
}

func (r *rig) blockIn(in key.Key, at geom.BlockPos) (s registry.State) {
	r.do(func() {
		s, _ = r.landNamed(in).level.Blocks.Get(at)
	})
	return s
}
