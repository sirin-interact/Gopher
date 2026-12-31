package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// doorman does something when others go.
type doorman struct {
	Quiet
	goes func(e *entity.Entity, why Exit)
}

func (x *doorman) Going(e *entity.Entity, _ *tick.Level, why Exit) { x.goes(e, why) }

// census counts everybody with a UUID in saved data, riders included.
func (b *lab) censusOf(c *nbt.Compound, seen map[entity.UUID]int) {
	id, _ := loadUUID(c)
	seen[id]++
	for rider := range compounds(first(c.List(passengers))) {
		b.censusOf(rider, seen)
	}
}

// TestNobodyThrowsWhatItsFileHas has a plugin that lets somebody who leaves throw something. Its file was written before.
func TestNobodyThrowsWhatItsFileHas(t *testing.T) {
	x := &doorman{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	asked := 0
	x.goes = func(e *entity.Entity, _ Exit) {
		if asked++; e == p.Entity {
			equal(t, "throws", b.Throw(p, b.stack("stone", 3)), false)
		}
	}
	equal(t, "before it leaves", b.Throw(p, b.stack("stone", 1)), true)
	b.Leave(p)
	equal(t, "asked", asked, 1)
	equal(t, "items in the world", len(b.of("item")), 1)
}

// TestNobodyIsTwiceWhenAChunkGoes has a plugin that does something to all others while it hears that one of them goes with its chunk, or with
// the player who rides it.
func TestNobodyIsTwiceWhenAChunkGoes(t *testing.T) {
	far := geom.Vec3{X: 40.5, Y: 64, Z: 0.5}
	x := &doorman{}
	stores := &testStores{}
	b := newMeadow(t, func(e *Env) { e.Listener, e.Stores = x, stores })
	stores.b = b
	dim := &world.Dimension{Key: "minecraft:the_nether", Type: b.data.ID("minecraft:dimension_type", "minecraft:the_nether"), MinY: -64, Sections: 24}
	other := &tick.Level{Index: 1, Dim: dim, Blocks: entitytest.NewBlocks(b.data, 8)}
	b.AddLevel(other)
	to := func(l *tick.Level, at geom.Vec3) func(e, o *entity.Entity) {
		return func(_, o *entity.Entity) { b.Teleport(o, Place{Level: l, Pos: at}, "PLUGIN") }
	}
	ways := map[string]func(e, o *entity.Entity){
		"sends to another world": to(other, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}),
		"sends to another chunk": to(b.level, far),
		"sends around":           to(b.level, geom.Vec3{X: 2.5, Y: 64, Z: 2.5}),
		"kills":                  func(_, o *entity.Entity) { b.Kill(o) },
		"takes away":             func(_, o *entity.Entity) { b.Vanish(o) },
		"dismounts":              func(_, o *entity.Entity) { b.Dismount(o) },
		"lets ride":              func(e, o *entity.Entity) { b.Ride(o, e) },
		"rides":                  func(e, o *entity.Entity) { b.Ride(e, o) },
		"empties": func(_, o *entity.Entity) {
			if v := b.Cargo(o); v != nil && v.Get(0).Count > 0 {
				st := v.Get(0)
				v.Set(0, b.stack("stone", 0))
				b.DropItem(other, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Vec3{}, st, 0)
			}
		},
	}
	for name, way := range ways {
		for _, rides := range []bool{false, true} {
			for at := 0; ; at++ {
				x.goes = func(*entity.Entity, Exit) {}
				cart := b.launch("chest_minecart", 0.5, 64, 0.5)
				b.Cargo(cart).Set(0, b.stack("egg", 7))
				pig, _ := b.put("pig", 0.5, 64, 0.5)
				chicken, _ := b.put("chicken", 0.5, 64, 0.5)
				cow, _ := b.put("cow", 4.5, 64, 4.5)
				equal(t, "rides", b.Seat(pig, cart) && b.Seat(chicken, pig), true)
				all := []*entity.Entity{cart, pig, chicken, cow}
				ids := map[entity.UUID]*entity.Entity{}
				for _, e := range all {
					ids[e.UUID] = e
				}
				p, _ := b.join("Anna", 0.5, 64, 1.5)
				if rides {
					equal(t, "Anna rides", b.Seat(p.Entity, pig), true)
				}
				n := 0
				x.goes = func(e *entity.Entity, why Exit) {
					if ids[e.UUID] == nil || why != PutAway {
						return
					}
					if n++; n-1 == at {
						for _, o := range all {
							if o != e {
								way(e, o)
							}
						}
					}
				}
				seen := map[entity.UUID]int{}
				var files []*nbt.Compound
				if rides {
					file := b.SavePlayer(p)
					b.TakeVehicle(p, file)
					if c, ok := file.Compound(rootVehicle); ok {
						files = append(files, first(c.Compound("Entity")))
					}
				} else {
					files = b.UnloadChunk(b.level, geom.ChunkPos{})
					for _, e := range b.level.Ents.InChunk(geom.ChunkPos{}) {
						if !isPlayer(e) {
							t.Errorf("%s at %d: %d stays in a chunk that is gone", name, at, e.Type)
						}
					}
				}
				eggs := int32(0)
				count := func(c *nbt.Compound) {
					for x := range compounds(first(c.List("Items"))) {
						eggs += number(x, "count", 0)
					}
				}
				for _, c := range files {
					b.censusOf(c, seen)
					count(c)
				}
				for _, r := range b.rooms {
					for e := range r.ents.All() {
						if isPlayer(e) {
							continue
						}
						if seen[e.UUID]++; e.UUID == cart.UUID {
							count(b.Save(e))
						}
						if it, ok := e.Logic.(*Item); ok && b.data.Items[it.Stack.Item].Key == "minecraft:egg" {
							eggs += it.Stack.Count
						}
					}
				}
				for id, e := range ids {
					if got := seen[id]; got > 1 || got < 1 && name != "kills" && name != "takes away" {
						t.Errorf("Anna rides %t, a plugin %s when the being %d goes: there are %d of %s", rides, name, at, got, b.Types.Info(e.Type).Key)
					}
				}
				if eggs != 7 && !(name == "takes away" || name == "kills") || eggs > 7 {
					t.Errorf("Anna rides %t, a plugin %s when the being %d goes: there are %d eggs", rides, name, at, eggs)
				}
				b.Leave(p)
				for _, r := range b.rooms {
					var left []*entity.Entity
					for e := range r.ents.All() {
						left = append(left, e)
					}
					x.goes = func(*entity.Entity, Exit) {}
					for _, e := range left {
						b.Drop(e, entity.Discarded)
					}
				}
				if n <= at || t.Failed() {
					break
				}
			}
		}
	}
}

// TestFilesThatDoNotWantEverybody has more animals in a chunk than its file takes. The chunk is not saved again and again for them.
func TestFilesThatDoNotWantEverybody(t *testing.T) {
	b := newMeadow(t, nil)
	b.rooms[0].saved = map[registry.ID]int32{b.Types.ID("minecraft:cow"): 1}
	first, _ := b.put("cow", 0.5, 64, 0.5)
	second, _ := b.put("cow", 20.5, 64, 0.5)
	here, there := geom.ChunkPos{}, geom.ChunkPos{X: 1}
	save := func(at geom.ChunkPos, saved int) (stale []geom.ChunkPos) {
		t.Helper()
		equal(t, "cows in the file", len(b.SaveChunk(b.level, at)), saved)
		b.Stale(func(_ int16, p geom.ChunkPos) { stale = append(stale, p) }, nil)
		return stale
	}
	equal(t, "chunks that follow at first", len(save(here, 1))+len(save(there, 1)), 0)
	b.Move(second, Place{Level: b.level, Pos: geom.Vec3{X: 2.5, Y: 64, Z: 0.5}})
	equal(t, "chunks that follow when the file is full", len(save(here, 1)), 0)
	b.Kill(first)
	b.Drop(first, entity.Discarded)
	if got := save(here, 1); len(got) != 1 || got[0] != there {
		t.Errorf("%v follow, not the chunk where the cow was", got)
	}
	equal(t, "chunks that follow later", len(save(there, 0)), 0)
	b.Move(second, Place{Level: b.level, Pos: geom.Vec3{X: 20.5, Y: 64, Z: 0.5}})
	for range 2 {
		if got := save(here, 0); len(got) != 1 || got[0] != there {
			t.Errorf("%v follow, not the chunk where the cow is", got)
		}
	}
	SetFleeting(second, true)
	equal(t, "chunks that follow somebody who does not last", len(save(there, 0)), 0)
	SetFleeting(second, false)
	equal(t, "chunks that follow somebody whom no file had", len(save(there, 1)), 0)
}

// TestFilesThatStayFull sends an animal into a chunk whose file is full for as long as anybody looks.
func TestFilesThatStayFull(t *testing.T) {
	b := newMeadow(t, nil)
	b.rooms[0].saved = map[registry.ID]int32{b.Types.ID("minecraft:cow"): 1}
	b.put("cow", 0.5, 64, 0.5)
	second, _ := b.put("cow", 20.5, 64, 0.5)
	here, there := geom.ChunkPos{}, geom.ChunkPos{X: 1}
	b.SaveChunk(b.level, there)
	b.Move(second, Place{Level: b.level, Pos: geom.Vec3{X: 2.5, Y: 64, Z: 0.5}})
	b.SaveChunk(b.level, there)
	for i, want := range []int{1, 1, 0, 0} {
		n := 0
		b.Stale(func(_ int16, p geom.ChunkPos) {
			if n++; p != here {
				t.Errorf("%v follows", p)
			}
		}, nil)
		if n != want {
			t.Errorf("look %d: %d chunks follow, want %d", i, n, want)
		}
		if i == 1 {
			equal(t, "cows in the full file", len(b.SaveChunk(b.level, here)), 1)
		}
	}
}

// TestWhoLeavesGivesNothingAway has a plugin that lets a player throw an item and use one while it hears that this player leaves. Both are in
// its file already.
func TestWhoLeavesGivesNothingAway(t *testing.T) {
	x := &doorman{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	cow, _ := b.put("cow", 1.5, 64, 0.5)
	wheat, told := b.stack("wheat", 2), 0
	p.Inventory.Set(p.Held, wheat)
	x.goes = func(e *entity.Entity, _ Exit) {
		if e == p.Entity {
			told++
			equal(t, "throws an item", b.Throw(p, wheat), false)
			equal(t, "feeds a cow", b.Interact(p, cow, Touch{}), false)
		}
	}
	b.SavePlayer(p)
	b.Leave(p)
	equal(t, "times told", told, 1)
	equal(t, "items on the ground", len(b.of("item")), 0)
	equal(t, "wheat of the player", p.Inventory.Get(p.Held).Count, wheat.Count)
}
