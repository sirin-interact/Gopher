package game

import (
	"fmt"
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// lying counts the items of a kind on the ground.
func (r *rig) lying(name key.Key) (n int32) {
	r.Helper()
	r.do(func() {
		for _, l := range r.lands {
			for e := range l.level.Ents.(*entity.Index).All() {
				if it, ok := e.Logic.(*entities.Item); ok && it.Stack.Item == itemOf(r.disk.data, name) {
					n += it.Stack.Count
				}
			}
		}
	})
	return n
}

// has counts the items of a kind that a person carries.
func (p *person) has(name key.Key) (n int32) {
	for i := range inventory.PlayerSize {
		if st := p.screen.Inv.Get(i); st.Count > 0 && st.Item == itemOf(p.game.data, name) {
			n += st.Count
		}
	}
	return n
}

func TestForbiddenDropsStayWithThePlayer(t *testing.T) {
	r, h := startWithPlugins(t, newDisk(testData()))
	hear(h, func(e *event.PlayerDropItem) { e.Cancelled = true })
	a := r.join("Alice")
	who := a.person()
	carried := func() (n, held int32) {
		r.do(func() { n, held = who.has("minecraft:stone"), who.screen.Inv.Get(4).Count })
		return n, held
	}
	r.hold(who, 0, "minecraft:stone", 3)
	r.hold(who, 4, "minecraft:stone", 5)
	a.push(in.HeldSlot{Slot: 4}, in.Dig{Action: in.DropStack})
	a.settle()
	if all, held := carried(); all != 8 || held != 5 {
		t.Errorf("Alice has %d of 8 stones after she dropped 5 of them, %d of them in her hand", all, held)
	}
	a.push(in.Dig{Action: in.DropOne})
	a.settle()
	if all, _ := carried(); all != 8 {
		t.Errorf("Alice has %d of 8 stones after she dropped one", all)
	}
	// What has no room anywhere falls all the same.
	r.do(func() {
		for i := range inventory.PlayerSize {
			who.screen.Inv.Set(i, who.screen.Inv.Get(4).WithCount(64))
		}
		who.screen.Give(who.screen.Inv.Get(4).WithCount(7))
	})
	if n := r.lying("minecraft:stone"); n != 7 {
		t.Errorf("%d of 7 stones lie on the ground", n)
	}
}

// TestMobsAreSentToTheDisk sends a cow where nothing is loaded.
func TestMobsAreSentToTheDisk(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, nil)
	r.join("Alice")
	r.put("minecraft:cow", geom.Vec3{X: 5.5, Y: 4, Z: 5.5})
	r.must("tp @e[type=cow] 2000 4 2000")
	r.must("summon minecraft:cow -2000 4 2000")
	r.stop(0)
	n := 0
	for _, mobs := range d.chunks.mobs {
		n += len(mobs)
	}
	if n != 2 {
		t.Errorf("%d of 2 cows are saved", n)
	}
}

// TestPluginsSendTravellersFar has a plugin that changes where the way out of the End leads. The land there has to come first.
func TestPluginsSendTravellersFar(t *testing.T) {
	r, h := startWithPlugins(t, newDisk(testData()))
	r.join("Alice")
	asked := hear(h, func(e *event.EntityPortal) {
		if e.Through {
			e.To.X, e.To.Z = 3000, 3000
		}
	})
	cow := r.put("minecraft:cow", geom.Vec3{X: 5.5, Y: 4, Z: 5.5})
	l := r.main().level
	r.do(func() {
		r.portals.by = map[entity.ID]*passage{cow.ID: {away: true}}
		r.throughEnd(cow, r.main(), func() { t.Error("the cow stays") })
	})
	r.until("the cow far away", func() (far bool) {
		r.do(func() {
			now := l.Ents.ByUUID(cow.UUID)
			if far = now != nil && now.Body.Pos.X > 2900; far && l.Blocks.Column(entity.ChunkAt(now.Body.Pos)) == nil {
				t.Error("the cow is outside of the loaded chunks")
			}
		})
		return far
	})
	if len(*asked) != 2 || !(*asked)[0].Through || !(*asked)[0].End || !(*asked)[0].Create || (*asked)[1].Through || (*asked)[1].To.X != 3000 {
		t.Errorf("the plugins heard of %+v", *asked)
	}
}

// TestPluginsDecideAboutThingsInPortals: they are asked before anybody looks for the other side, and may keep something back.
func TestPluginsDecideAboutThingsInPortals(t *testing.T) {
	h := &host{own: "greet"}
	r := startWithHost(t, newDisk(testData()), h, func(o *Options) {
		o.World = func(key.Key, string) World {
			w := usualWorld()
			w.PortalSearch = 100
			return w
		}
	})
	asked := hear(h, func(e *event.EntityPortal) { e.Cancelled = true })
	nether := r.landNamed(theNether).level
	r.do(func() {
		at := geom.Vec3{X: 5.5, Y: 4, Z: 5.5}
		cow := r.entities.Spawn(nether, r.entities.Types.ID("minecraft:cow"), at, entities.ByPlugin)
		if cow == nil {
			t.Error("no cow")
			return
		}
		x := &passage{away: true}
		r.portals.by = map[entity.ID]*passage{cow.ID: x}
		r.enterPortal(cow.ID, blocks.Place{Level: nether, Pos: block.At(at)}, true)
		if x.away || x.rests <= r.thisTick() {
			t.Errorf("the cow is on its way: %+v", x)
		}
		home := r.main().level
		if len(*asked) != 1 {
			t.Errorf("the plugins heard of %+v", *asked)
		} else if e := (*asked)[0]; e.ID != int32(cow.ID) || e.From.W != int32(nether.Index) || e.To.W != int32(home.Index) || e.To.X != 5.5 || !e.Through || e.End || !e.Create ||
			e.Search != 100 || e.Reach != r.blocks.PortalReach(home) {
			t.Errorf("the plugins heard of %+v", e)
		}
	})
}

// TestPluginsSendThingsToOtherPortals has a plugin that changes where the other side of a portal is looked for, and then wants no new one.
func TestPluginsSendThingsToOtherPortals(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		r.join("Alice")
		r.must("tp Alice 10 4 10") // who may have come where the portal will be, and would go through
		create := true
		hear(h, func(e *event.EntityPortal) {
			if e.Through {
				e.To.X, e.To.Z, e.Create = 40.5, 40.5, create
			}
		})
		r.gate(4, 5, 4)
		nether := r.landNamed(theNether).level
		enters := func(mayBuild bool) *entity.Entity {
			r.do(func() { create = mayBuild }) // before the pig is there, which may enter by itself
			pig := r.put("minecraft:pig", geom.Vec3{X: 5, Y: 5, Z: 4.5})
			r.do(func() {
				at := blocks.Place{Level: r.main().level, Pos: geom.BlockPos{X: 4, Y: 5, Z: 4}}
				at.State, _ = at.Level.Blocks.Get(at.Pos)
				(others{r.Game}).InPortal(pig, at)
			})
			return pig
		}
		stays := enters(false)
		r.until("the end of the search", func() (over bool) {
			r.do(func() { over = r.portals.by[stays.ID] != nil && !r.portals.by[stays.ID].away })
			return over
		})
		r.do(func() {
			if r.main().level.Ents.ByUUID(stays.UUID) == nil {
				t.Error("something goes where no portal is and none may be made")
			}
			r.entities.Dismiss(stays)
		})
		goes := enters(true)
		r.until("the pig in the nether", func() (there bool) {
			r.do(func() {
				if now := nether.Ents.ByUUID(goes.UUID); now != nil {
					there = true
					if at := now.Body.Pos; math.Abs(at.X-40.5) > 20 || math.Abs(at.Z-40.5) > 20 {
						t.Errorf("it comes out at %v", at)
					}
				}
			})
			return there
		})
	})
}

func TestHomesSurviveTrouble(t *testing.T) {
	r := start(t, newDisk(testData()), nil)
	a := r.join("Alice")
	who := a.person()
	r.do(func() {
		for _, dim := range []key.Key{"test:closed", theNether} { // one does not exist, the other one has no generator
			who.body.Home = &entities.Home{Spot: entities.Spot{Dim: dim, Pos: geom.BlockPos{X: 1000, Y: 5, Z: 1000}}}
			if _, ok, _ := r.home(who.body); ok || dim == "test:closed" && who.body.Home == nil {
				t.Errorf("home in %s: found %v, now %v", dim, ok, who.body.Home)
			}
		}
	})
}

// gate builds a lit portal with its lowest opening at a place of the overworld.
func (r *rig) gate(x, y, z int32) {
	r.Helper()
	r.must(fmt.Sprintf("fill %d %d %d %d %d %d minecraft:obsidian", x-1, y-1, z, x+2, y+3, z))
	r.must(fmt.Sprintf("fill %d %d %d %d %d %d minecraft:nether_portal[axis=x] strict", x, y, z, x+1, y+2, z))
}

func (r *rig) landNamed(name key.Key) *land {
	for _, l := range r.lands {
		if l.dim.Key == name {
			return l
		}
	}
	r.Fatalf("no %s", name)
	return nil
}

// portalsIn returns the corners of all portals in the loaded chunks of a dimension.
func (r *rig) portalsIn(name key.Key) map[geom.BlockPos]bool {
	r.Helper()
	list := map[geom.BlockPos]bool{}
	r.do(func() {
		l := r.landNamed(name).level
		for x := int32(-3); x <= 3; x++ {
			for z := int32(-3); z <= 3; z++ {
				if c := l.Blocks.Column(geom.ChunkPos{X: x, Z: z}); c != nil {
					r.blocks.PortalsIn(l, c, func(at geom.BlockPos) {
						corner, _, _, _ := r.blocks.PortalAt(l, at)
						list[corner] = true
					})
				}
			}
		}
	})
	return list
}

// TestCrowdsShareAPortal lets several animals go through a portal at once that has no other side yet.
func TestCrowdsShareAPortal(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		r.join("Alice")
		r.must("tp Alice 10 4 10") // who may have come where the portal will be, and would go through
		r.gate(4, 5, 4)
		var pigs []*entity.Entity
		for range 6 {
			pigs = append(pigs, r.put("minecraft:pig", geom.Vec3{X: 5, Y: 5, Z: 4.5}))
		}
		nether := r.landNamed(theNether).level
		r.do(func() {
			r.chunks.Ticket(nether, geom.ChunkPos{}, 3, 1)
			at := blocks.Place{Level: r.main().level, Pos: geom.BlockPos{X: 4, Y: 5, Z: 4}}
			at.State, _ = at.Level.Blocks.Get(at.Pos)
			for _, pig := range pigs {
				(others{r.Game}).InPortal(pig, at)
			}
		})
		r.until("the pigs in the nether", func() (all bool) {
			r.do(func() {
				all = true
				for _, pig := range pigs {
					all = all && nether.Ents.ByUUID(pig.UUID) != nil
				}
			})
			return all
		})
		if list := r.portalsIn(theNether); len(list) != 1 {
			t.Errorf("%d portals for one: %v", len(list), list)
		}
	})
}

// TestLandBehindPortalsRuns sends an animal where no player is. Then it moves on, and what it has left behind does, too.
func TestLandBehindPortalsRuns(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		r.join("Alice")
		r.must("tick rate 100")
		r.must("tp Alice 10 4 10") // who may have come where the portal will be, and would go through
		r.gate(4, 5, 4)
		pig := r.put("minecraft:pig", geom.Vec3{X: 5, Y: 5, Z: 4.5})
		nether := r.landNamed(theNether).level
		r.do(func() {
			at := blocks.Place{Level: r.main().level, Pos: geom.BlockPos{X: 4, Y: 5, Z: 4}}
			at.State, _ = at.Level.Blocks.Get(at.Pos)
			(others{r.Game}).InPortal(pig, at)
		})
		var there geom.ChunkPos
		r.until("the pig in the nether, where the land runs", func() (runs bool) {
			r.do(func() {
				if now := nether.Ents.ByUUID(pig.UUID); now != nil {
					there = entity.ChunkAt(now.Body.Pos)
					runs = r.chunks.Active(nether, there)
				}
			})
			return runs
		})
		r.until("the end of that", func() (rests bool) {
			r.do(func() { rests = !r.chunks.Active(nether, there) })
			return rests
		})
	})
}

// TestForgottenPortals uses a portal whose other side was torn down after its chunk had been left.
func TestForgottenPortals(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		r.join("Alice")
		r.must("tp Alice 10 4 10") // who may have come where the portal will be, and would go through
		r.gate(4, 5, 4)
		nether := r.landNamed(theNether).level
		// Somebody has once come through a portal far from where a new one belongs.
		r.do(func() {
			r.portals.known = map[int16][]geom.BlockPos{nether.Index: {{X: 60, Y: 5, Z: 60}}}
			r.opt.World = func(dim key.Key, name string) World {
				w := usualWorld()
				w.PortalSearch = 128
				return w
			}
		})
		var found *geom.BlockPos
		var failure error
		done := false
		r.do(func() {
			way := wayTo(nether, geom.Vec3{X: 4.5, Y: 5, Z: 4.5}, 128)
			r.seekPortal(way, func(at *geom.BlockPos, err error) {
				found, failure, done = at, err, true
				if _, ok := r.blocks.MakePortal(nether, block.At(way.To.Pos), block.AxisX, 16, nil); !ok {
					t.Error("there is no land for a new portal")
				}
			})
		})
		r.until("the answer", func() (over bool) {
			r.do(func() { over = done })
			return over
		})
		if found != nil || failure != nil {
			t.Errorf("found %v, %v", found, failure)
		}
		r.do(func() {
			if len(r.portals.known[nether.Index]) != 0 {
				t.Errorf("still known: %v", r.portals.known)
			}
		})
	})
}

func TestSleepersWhoLeave(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		r.join("Bob")
		p := a.at()
		foot := geom.BlockPos{X: int32(p.X) + 1, Y: int32(p.Y), Z: int32(p.Z)}
		r.must(fmt.Sprintf("setblock %d %d %d minecraft:red_bed[part=foot,facing=east] strict", foot.X, foot.Y, foot.Z))
		r.must(fmt.Sprintf("setblock %d %d %d minecraft:red_bed[part=head,facing=east] strict", foot.X+1, foot.Y, foot.Z))
		r.must("time set midnight")
		a.settle()
		a.push(in.UseOn{Pos: foot, Face: geom.Up, Cursor: [3]float32{0.5, 0.5, 0.5}})
		a.settle()
		sleepers := func() (n int) {
			r.do(func() { n = r.main().sleepers })
			return n
		}
		if sleepers() != 1 {
			t.Fatal("Alice does not sleep")
		}
		a.inbox.Closed(nil)
		r.until("her end", func() bool { return len(r.sessions.Players()) == 1 })
		if n := sleepers(); n != 0 {
			t.Errorf("%d people sleep", n)
		}
	})
}

// TestPluginsPutPlayersToBed: a bed that is too far away for a player, or bursts in the nether, is still good for a plugin that insists.
// It does not become a home.
func TestPluginsPutPlayersToBed(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		who := a.person()
		tries := hear[event.PlayerBedEnter](h, nil)
		r.must("time set midnight")
		for _, dim := range []key.Key{overworld, theNether} {
			there := fmt.Sprintf("execute in %s run ", dim)
			r.must(there + "tp Alice 4.5 4 4.5")
			a.confirm()
			r.must(there + "setblock 12 4 4 minecraft:red_bed[part=foot,facing=east] strict")
			r.must(there + "setblock 13 4 4 minecraft:red_bed[part=head,facing=east] strict")
			for _, forced := range []bool{false, true} {
				r.do(func() {
					answer, err := h.core.EntityOrder(int32(who.body.ID), "lie", nbt.NewCompound().Put("pos", []int32{12, 4, 4}).PutBool("forced", forced))
					if n, _ := nbt.AsInt64(answer); err != nil || (n != 0) != forced {
						t.Errorf("Alice sleeps in %s: %v, %v, forced %v", dim, answer, err, forced)
					}
					bed, asleep := who.body.Asleep()
					if asleep != forced || asleep && (bed.Head != geom.BlockPos{X: 13, Y: 4, Z: 4}) || asleep != (who.bed != nil) || who.body.Home != nil {
						t.Errorf("%s, forced %v: asleep %v in %v, home %v", dim, forced, asleep, bed, who.body.Home)
					}
				})
			}
		}
		r.must("time set noon")
		r.must("tp Alice 4.5 4 4.5")
		a.confirm()
		r.do(func() {
			if _, err := h.core.EntityOrder(int32(who.body.ID), "lie", nbt.NewCompound().Put("pos", []int32{12, 4, 4}).PutBool("forced", true)); err != nil {
				t.Error(err)
			}
			_, asleep := who.body.Asleep()
			if last := (*tries)[len(*tries)-1]; !asleep || last.Result != uint8(entities.Sleeps) || !last.Light || (*tries)[0].Light {
				t.Errorf("put to bed at noon, Alice sleeps %t, and the plugins hear of %+v", asleep, last)
			}
		})
	})
}

// TestPlayersGetVillagersOutOfBed clicks on a bed that a villager has gone to, once to get it out and once to lie down.
func TestPlayersGetVillagersOutOfBed(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		p := a.at()
		foot := geom.BlockPos{X: int32(p.X) + 1, Y: int32(p.Y), Z: int32(p.Z)}
		r.must("time set midnight")
		r.must(fmt.Sprintf("setblock %d %d %d minecraft:red_bed[part=foot,facing=east,occupied=true] strict", foot.X, foot.Y, foot.Z))
		r.must(fmt.Sprintf("setblock %d %d %d minecraft:red_bed[part=head,facing=east,occupied=true] strict", foot.X+1, foot.Y, foot.Z))
		r.must(fmt.Sprintf("summon minecraft:villager %d %d.5625 %d {PersistenceRequired:1b,sleeping_pos:[I;%d,%d,%d]}", foot.X+1, foot.Y, foot.Z, foot.X+1, foot.Y, foot.Z))
		a.wait(20) // or it could have been about to fall out
		clicks := func() (taken string, sleepers int) {
			a.settle()
			a.push(in.UseOn{Pos: foot, Face: geom.Up, Cursor: [3]float32{0.5, 0.5, 0.5}})
			a.settle()
			taken, _ = r.blockName(geom.BlockPos{X: foot.X + 1, Y: foot.Y, Z: foot.Z}, "occupied")
			r.do(func() { sleepers = r.main().sleepers })
			return taken, sleepers
		}
		if taken, sleepers := clicks(); taken != "false" || sleepers != 0 {
			t.Errorf("after a click the bed is used: %s, %d people sleep", taken, sleepers)
		}
		if taken, sleepers := clicks(); taken != "true" || sleepers != 1 {
			t.Errorf("after another click the bed is used: %s, %d people sleep", taken, sleepers)
		}
	})
}
