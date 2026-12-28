package game

import (
	"fmt"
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
	"github.com/sirin-interact/gopher/internal/domain/registry"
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

func TestDeathOpensTheHand(t *testing.T) {
	r := start(t, newDisk(testData()), nil)
	a := r.join("Alice")
	who := a.person()
	r.hold(who, 9, "minecraft:stone", 5)
	a.push(in.Click{Slot: 9})
	a.settle()
	r.do(func() {
		if n := who.screen.Window().Carried.Count; n != 5 {
			t.Fatalf("Alice holds %d stones with the mouse", n)
		}
		r.entities.Kill(who.body.Entity)
	})
	a.settle()
	if n := r.lying("minecraft:stone"); n != 5 {
		t.Errorf("Alice leaves %d of 5 stones", n)
	}
	a.push(in.Respawn{})
	r.until("her return", func() (alive bool) {
		r.do(func() { alive = who.back() })
		return alive
	})
	r.do(func() {
		if n := who.has("minecraft:stone"); n != 0 {
			t.Errorf("Alice comes back with %d stones", n)
		}
	})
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

// TestPluginsSendTravellersFar has a plugin that changes where a portal leads.
func TestPluginsSendTravellersFar(t *testing.T) {
	r, h := startWithPlugins(t, newDisk(testData()))
	r.join("Alice")
	hear(h, func(e *event.EntityPortal) { e.To.X, e.To.Z = 3000, 3000 })
	cow := r.put("minecraft:cow", geom.Vec3{X: 5.5, Y: 4, Z: 5.5})
	r.do(func() {
		l := r.main().level
		now := r.entities.Teleport(cow, entities.Place{Level: l, Pos: geom.Vec3{X: 8.5, Y: 4, Z: 8.5}}, entities.ThroughNether)
		if now == nil || now.Body.Pos.X != 3000 {
			t.Errorf("the cow comes out as %+v", now)
		} else if l.Blocks.Column(entity.ChunkAt(now.Body.Pos)) == nil {
			t.Error("the cow is outside of the loaded chunks")
		}
	})
}

func TestHomesSurviveTrouble(t *testing.T) {
	r := start(t, newDisk(testData()), nil)
	a := r.join("Alice")
	who := a.person()
	r.do(func() {
		for _, dim := range []key.Key{"test:closed", theNether} { // one does not exist, the other one has no generator
			who.body.Home = &entities.Home{Spot: entities.Spot{Dim: dim, Pos: geom.BlockPos{X: 1000, Y: 5, Z: 1000}}}
			if _, ok := r.home(who.body, true); ok || dim == "test:closed" && who.body.Home == nil {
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
		r.do(func() {
			if len(r.portals.searches) != 0 {
				t.Errorf("still searching: %v", r.portals.searches)
			}
		})
	})
}

// TestForgottenPortals uses a portal whose other side was torn down after its chunk had been left.
func TestForgottenPortals(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		r.join("Alice")
		r.gate(4, 5, 4)
		nether := r.landNamed(theNether).level
		// Somebody has once come through a portal far from where a new one belongs.
		r.do(func() {
			r.portals.known = map[int16][]geom.BlockPos{nether.Index: {{X: 60, Y: 5, Z: 60}}}
			r.opt.World = func(name key.Key) World {
				return World{Simulation: 2, PortalSearch: 128, Reach: func(registry.ID) int32 { return 5 }}
			}
		})
		var found *geom.BlockPos
		var failure error
		done := false
		r.do(func() {
			way := wayTo(nether, geom.Vec3{X: 4.5, Y: 5, Z: 4.5}, 128)
			r.seekPortal(way, func(at *geom.BlockPos, err error) {
				found, failure, done = at, err, true
				if _, ok := r.blocks.MakePortal(nether, block.At(way.To.Pos), block.AxisX); !ok {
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

// TestNobodyFallsWhileTheEndLoads waits in an end portal, below which there may be lava.
func TestNobodyFallsWhileTheEndLoads(t *testing.T) {
	r := start(t, newDisk(testData()), nil)
	a := r.join("Alice")
	who, from := a.person(), a.at()
	from.Y += 3
	r.must(fmt.Sprintf("tp Alice %v %v %v", from.X, from.Y, from.Z))
	a.confirm()
	r.do(func() { r.portals.by = map[entity.ID]*passage{who.body.ID: {away: true, hold: &from}} })
	for range 5 {
		a.push(in.Move{Pos: geom.Vec3{X: from.X, Y: from.Y - 0.7, Z: from.Z}, HasPos: true}, in.TickEnd{})
		a.confirm()
	}
	if at := a.at(); at.Y < from.Y-mostSunk {
		t.Errorf("Alice falls from %v to %v", from, at)
	}
	r.do(func() { r.portals.by[who.body.ID].away = false })
	a.push(in.Move{Pos: geom.Vec3{X: from.X, Y: from.Y - 0.7, Z: from.Z}, HasPos: true}, in.TickEnd{})
	a.settle()
	if at := a.at(); at.Y > from.Y-mostSunk {
		t.Errorf("Alice hangs in the air at %v", at)
	}
}

// TestPortalsStayBelowTheRoof looks for a place close to the roof of the nether.
func TestPortalsStayBelowTheRoof(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		nether := r.landNamed(theNether).level
		r.do(func() { r.chunks.Ticket(nether, geom.ChunkPos{}, 2, 0) })
		loaded := func() (all bool) {
			r.do(func() {
				all = true
				for x := int32(-2); x <= 2; x++ {
					for z := int32(-2); z <= 2; z++ {
						all = all && nether.Blocks.Column(geom.ChunkPos{X: x, Z: z}) != nil
					}
				}
			})
			return all
		}
		r.until("the nether", loaded)
		r.do(func() {
			bedrock := stateOf(r.data, "minecraft:bedrock")
			for x := int32(-16); x < 32; x++ {
				for z := int32(-16); z < 32; z++ {
					nether.Blocks.Set(geom.BlockPos{X: x, Y: 127, Z: z}, bedrock)
				}
			}
			if at, ok := r.blocks.MakePortal(nether, geom.BlockPos{X: 4, Y: 120, Z: 4}, block.AxisX); !ok || at.Y > 122 {
				t.Errorf("a portal at %v, %v", at, ok)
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
